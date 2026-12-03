//go:build windows

package launcher

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"auto-khong-che/internal/model"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW             = kernel32.NewProc("CreateMutexW")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")

	psapi                    = syscall.NewLazyDLL("psapi.dll")
	procGetProcessMemoryInfo = psapi.NewProc("GetProcessMemoryInfo")
	procEmptyWorkingSet      = psapi.NewProc("EmptyWorkingSet")

	lastOpenWinAt atomic.Int64
	jobOnce       sync.Once
	killJobHandle uintptr
	jobInitErr    error

	launchGate   = func() chan struct{} { ch := make(chan struct{}, 1); ch <- struct{}{}; return ch }()
	lastLaunchAt time.Time
	launchRng    = rand.New(rand.NewSource(time.Now().UnixNano()))
)

const (
	processQueryLimitedInfo           = 0x1000
	processQueryInformation           = 0x0400
	processVMRead                     = 0x0010
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
	errorAlreadyExists                = syscall.Errno(183)
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x00002000
	defaultClientRelPath              = `client\AutoPro250.exe`
	legacyDisabledEndpoint            = "127.0.0.1:20177"
	kcLicensePayload                  = "kc|0|0|kc"
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit, PerJobUserTimeLimit int64
	LimitFlags                                   uint32
	MinimumWorkingSetSize, MaximumWorkingSetSize uintptr
	ActiveProcessLimit                           uint32
	Affinity                                     uintptr
	PriorityClass, SchedulingClass               uint32
}

type ioCounters struct {
	ReadOperationCount, WriteOperationCount, OtherOperationCount uint64
	ReadTransferCount, WriteTransferCount, OtherTransferCount    uint64
}

type jobObjectExtendedLimitInfo struct {
	BasicLimitInformation                    jobObjectBasicLimitInformation
	IoInfo                                   ioCounters
	ProcessMemoryLimit, JobMemoryLimit       uintptr
	PeakProcessMemoryUsed, PeakJobMemoryUsed uintptr
}

type processMemoryCounters struct {
	CB                                                 uint32
	PageFaultCount                                     uint32
	PeakWorkingSetSize, WorkingSetSize                 uintptr
	QuotaPeakPagedPoolUsage, QuotaPagedPoolUsage       uintptr
	QuotaPeakNonPagedPoolUsage, QuotaNonPagedPoolUsage uintptr
	PagefileUsage, PeakPagefileUsage                   uintptr
}

// LaunchSpec tham số mở 1 tab game AutoPro250.exe.
type LaunchSpec struct {
	Context       context.Context
	BaseDir       string
	ClientExePath string
	Account       model.Account
	Server        model.ServerConfig
	HasServer     bool
	IPCPort       int
	WindowWidth   int
	WindowHeight  int
	LaunchGapMs   int
	PrivacyMode   bool
	BindJob       bool
	OnWindowReady func(pid uint32, hwnd uintptr)
}

// LaunchResult thông tin tab game vừa mở.
type LaunchResult struct {
	PID   uint32
	Title string
}

func AcquireSingleInstance(name string) (uintptr, bool, error) {
	if strings.TrimSpace(name) == "" {
		return 0, false, errors.New("tên mutex rỗng")
	}
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	h, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(p)))
	if h == 0 {
		return 0, false, fmt.Errorf("CreateMutexW: %w", lastErr)
	}
	if errno, ok := lastErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return 0, false, nil
	}
	return h, true, nil
}

func ReleaseSingleInstance(h uintptr) {
	if h != 0 {
		_ = syscall.CloseHandle(syscall.Handle(h))
	}
}

func BindProcessToKillOnCloseJob(pid int) error {
	if pid <= 0 {
		return errors.New("pid không hợp lệ")
	}
	jobOnce.Do(func() {
		hJob, _, lastErr := procCreateJobObjectW.Call(0, 0)
		if hJob == 0 {
			jobInitErr = fmt.Errorf("CreateJobObjectW: %w", lastErr)
			return
		}
		var info jobObjectExtendedLimitInfo
		info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
		r, _, setErr := procSetInformationJobObject.Call(
			hJob,
			jobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)),
			unsafe.Sizeof(info),
		)
		if r == 0 {
			_ = syscall.CloseHandle(syscall.Handle(hJob))
			jobInitErr = fmt.Errorf("SetInformationJobObject: %w", setErr)
			return
		}
		killJobHandle = hJob
	})
	if jobInitErr != nil || killJobHandle == 0 {
		return jobInitErr
	}
	hProc, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(hProc)
	if r, _, assignErr := procAssignProcessToJobObject.Call(killJobHandle, uintptr(hProc)); r == 0 {
		return assignErr
	}
	return nil
}

// OpenAppWindow mở QLTK dạng app window ngang rộng (1420x820) không thanh địa chỉ.
func OpenAppWindow(url string) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return errors.New("url không hợp lệ")
	}
	now := time.Now().UnixMilli()
	prev := lastOpenWinAt.Load()
	if now-prev < 800 || !lastOpenWinAt.CompareAndSwap(prev, now) {
		return nil
	}
	pf, pf86, localApp := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(localApp, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}
	for _, exe := range candidates {
		if exe == "" {
			continue
		}
		if info, err := os.Stat(exe); err == nil && !info.IsDir() {
			cmd := exec.Command(exe, "--app="+url, "--window-size=1420,820", "--disable-extensions")
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func WaitLaunchSlot(ctx context.Context, gapMs int) error {
	if gapMs <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-launchGate:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { launchGate <- struct{}{} }()
	if !lastLaunchAt.IsZero() {
		jitter := 0
		if gapMs >= 5 {
			jitter = launchRng.Intn(gapMs/5 + 1)
		}
		if wait := time.Until(lastLaunchAt.Add(time.Duration(gapMs+jitter) * time.Millisecond)); wait > 0 {
			t := time.NewTimer(wait)
			defer t.Stop()
			select {
			case <-t.C:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	lastLaunchAt = time.Now()
	return nil
}

// StartGame mở 1 tab AutoPro250.exe với đầy đủ args[1..12] + --kc-* flags.
func StartGame(spec LaunchSpec) (LaunchResult, error) {
	if spec.Context != nil && spec.Context.Err() != nil {
		return LaunchResult{}, spec.Context.Err()
	}
	if strings.Contains(spec.Account.Username, "|") || strings.Contains(spec.Account.Password, "|") {
		return LaunchResult{}, errors.New("tài khoản và mật khẩu không được chứa ký tự '|'")
	}
	exePath, err := ResolveClientExePath(spec.ClientExePath, spec.BaseDir)
	if err != nil {
		return LaunchResult{}, err
	}
	if err := WaitLaunchSlot(spec.Context, spec.LaunchGapMs); err != nil {
		return LaunchResult{}, err
	}
	args, title, err := BuildUnityArgs(spec)
	if err != nil {
		return LaunchResult{}, err
	}
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		return LaunchResult{}, fmt.Errorf("không mở được AutoPro250.exe: %w", err)
	}
	pid := uint32(cmd.Process.Pid)
	go func() { _ = cmd.Wait() }()
	if spec.BindJob {
		_ = BindProcessToKillOnCloseJob(int(pid))
	}
	go bindLaunchedWindow(pid, title, !spec.Account.WindowVisible, spec.OnWindowReady)
	return LaunchResult{PID: pid, Title: title}, nil
}

// BuildUnityArgs dựng chính xác danh sách tham số mà AutoPro250.exe (KcLaunchOptions + AutoController) đọc.
func BuildUnityArgs(spec LaunchSpec) ([]string, string, error) {
	w := spec.WindowWidth
	h := spec.WindowHeight
	if w < 180 {
		w = 480
	}
	if h < 120 {
		h = 300
	}
	serverIdx1Based := spec.Account.ServerID + 1
	if serverIdx1Based < 1 {
		serverIdx1Based = 1
	}
	accPayload := fmt.Sprintf("%d|%s|%s|%d", spec.Account.ID, spec.Account.Username, spec.Account.Password, serverIdx1Based)
	proxyPayload, err := FormatProxyPayload(spec.Account.UseProxy, spec.Account.Proxy)
	if err != nil {
		return nil, "", err
	}
	title := BuildWindowTitle(spec.Account, spec.Server, spec.PrivacyMode)

	args := []string{
		strconv.Itoa(w),
		strconv.Itoa(h),
		"-1",
		"-2",
		"1",
		"0",
		legacyDisabledEndpoint,
		"0",
		legacyDisabledEndpoint,
		encodeUpperHex(accPayload),
		encodeUpperHex(proxyPayload),
		encodeUpperHex(kcLicensePayload),
		"--kc-ipc", fmt.Sprintf("127.0.0.1:%d", spec.IPCPort),
		"--kc-acc-id", strconv.Itoa(spec.Account.ID),
	}

	serverEndpoint := strings.TrimSpace(spec.Account.CustomServer)
	if serverEndpoint == "" && spec.HasServer && strings.TrimSpace(spec.Server.Host) != "" && spec.Server.Port > 0 {
		serverEndpoint = fmt.Sprintf("%s:%d", strings.TrimSpace(spec.Server.Host), spec.Server.Port)
	}
	if serverEndpoint != "" {
		args = append(args, "--kc-server", serverEndpoint)
	}
	args = append(args, "--kc-title", title)
	return args, title, nil
}

// FormatProxyPayload chuẩn hóa proxy sang định dạng Unity AutoPro250 (http/socks5 3 hoặc 5 phần).
func FormatProxyPayload(useProxy bool, raw string) (string, error) {
	if !useProxy || strings.TrimSpace(raw) == "" {
		return "null", nil
	}
	s := strings.TrimSpace(raw)
	scheme := "http"
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "socks5://") {
		scheme = "socks5"
		s = s[len("socks5://"):]
	} else if strings.HasPrefix(lower, "http://") {
		scheme = "http"
		s = s[len("http://"):]
	} else if strings.HasPrefix(lower, "socks5:") {
		scheme = "socks5"
		s = s[len("socks5:"):]
	} else if strings.HasPrefix(lower, "http:") {
		scheme = "http"
		s = s[len("http:"):]
	}

	// Hỗ trợ user:pass@host:port
	if at := strings.LastIndex(s, "@"); at > 0 {
		auth := s[:at]
		hp := s[at+1:]
		ap := strings.SplitN(auth, ":", 2)
		hpp := strings.SplitN(hp, ":", 2)
		if len(ap) != 2 || len(hpp) != 2 {
			return "", fmt.Errorf("proxy không hợp lệ: %s", raw)
		}
		return fmt.Sprintf("%s:%s:%s:%s:%s", scheme, hpp[0], hpp[1], ap[0], ap[1]), nil
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2:
		return fmt.Sprintf("%s:%s:%s", scheme, parts[0], parts[1]), nil
	case 4:
		return fmt.Sprintf("%s:%s:%s:%s:%s", scheme, parts[0], parts[1], parts[2], parts[3]), nil
	default:
		return "", fmt.Errorf("định dạng proxy phải là host:port hoặc host:port:user:pass (hoặc có prefix http/socks5): %s", raw)
	}
}

func BuildWindowTitle(acc model.Account, srv model.ServerConfig, privacy bool) string {
	name := acc.Username
	if privacy {
		name = fmt.Sprintf("Acc #%d", acc.ID)
	}
	if strings.TrimSpace(srv.Name) != "" {
		return fmt.Sprintf("KC | #%d %s | %s", acc.ID, name, srv.Name)
	}
	return fmt.Sprintf("KC | #%d %s", acc.ID, name)
}

func ResolveClientExePath(raw, baseDir string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		p = defaultClientRelPath
	}
	if filepath.IsAbs(p) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
		return "", fmt.Errorf("không tìm thấy client Unity: %s", p)
	}
	wd, _ := os.Getwd()
	selfExe, _ := os.Executable()
	roots := []string{baseDir, filepath.Dir(selfExe), wd}
	for _, r := range roots {
		if strings.TrimSpace(r) == "" {
			continue
		}
		cand := filepath.Join(r, p)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("không tìm thấy client Unity (%s)", p)
}

func encodeUpperHex(s string) string {
	return strings.ToUpper(hex.EncodeToString([]byte(s)))
}

func IsProcessAlive(pid uint32) bool {
	if pid == 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInfo, false, pid)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259
}

func KillProcess(pid uint32) error {
	if pid == 0 {
		return nil
	}
	h, err := syscall.OpenProcess(processTerminate, false, pid)
	if err != nil {
		if !IsProcessAlive(pid) {
			return nil
		}
		return err
	}
	defer syscall.CloseHandle(h)
	return syscall.TerminateProcess(h, 1)
}

func EmptyWorkingSet(pid uint32) {
	if pid == 0 {
		return
	}
	h, err := syscall.OpenProcess(processQueryInformation|processSetQuota, false, pid)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	_, _, _ = procEmptyWorkingSet.Call(uintptr(h))
}

func GetProcessMemoryMB(pid uint32) int {
	if pid == 0 {
		return 0
	}
	h, err := syscall.OpenProcess(processQueryInformation|processVMRead, false, pid)
	if err != nil {
		h, err = syscall.OpenProcess(processQueryLimitedInfo, false, pid)
		if err != nil {
			return 0
		}
	}
	defer syscall.CloseHandle(h)
	var pmc processMemoryCounters
	pmc.CB = uint32(unsafe.Sizeof(pmc))
	if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.CB)); r == 0 {
		return 0
	}
	return int(pmc.WorkingSetSize / (1024 * 1024))
}
