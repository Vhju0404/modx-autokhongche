package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"auto-khong-che/internal/launcher"
	"auto-khong-che/internal/manager"
	"auto-khong-che/internal/store"
)

//go:embed all:frontend
var frontendAssets embed.FS

//go:embed build/windows/icon.ico
var appIconBytes []byte

type cliFlags struct {
	dataDir   string
	httpPort  int
	tcpPort   int
	noBrowser bool
	noTray    bool
	noMutex   bool
	testMode  bool
	minimized bool
}

func parseCLIFlags(args []string) cliFlags {
	var f cliFlags
	fs := flag.NewFlagSet("auto-khong-che", flag.ContinueOnError)
	fs.StringVar(&f.dataDir, "data-dir", "", "Thư mục lưu dữ liệu")
	fs.IntVar(&f.httpPort, "http-port", -1, "Cổng HTTP UI (0 = cổng tự do)")
	fs.IntVar(&f.tcpPort, "tcp-port", -1, "Cổng TCP IPC (0 = cổng tự do)")
	fs.BoolVar(&f.noBrowser, "no-browser", false, "Không tự mở cửa sổ UI")
	fs.BoolVar(&f.noTray, "no-tray", false, "Không bật khay hệ thống")
	fs.BoolVar(&f.noMutex, "no-mutex", false, "Bỏ kiểm tra chạy trùng đơn bản")
	fs.BoolVar(&f.testMode, "test-mode", false, "Chế độ kiểm thử (tắt browser/tray/mutex)")
	fs.BoolVar(&f.minimized, "minimized", false, "Thu gọn xuống khay hệ thống khi mở")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	if f.testMode {
		f.noBrowser = true
		f.noTray = true
		f.noMutex = true
	}
	if f.minimized {
		f.noBrowser = true
	}
	return f
}

func resolveBaseDir() string {
	wd, _ := os.Getwd()
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if existsPath(filepath.Join(exeDir, "client")) || existsPath(filepath.Join(exeDir, "go.mod")) {
			return exeDir
		}
		if wd != "" && (existsPath(filepath.Join(wd, "client")) || existsPath(filepath.Join(wd, "go.mod"))) {
			return wd
		}
		return exeDir
	}
	if wd != "" {
		return wd
	}
	return "."
}

func existsPath(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func readRuntimePort(dataDir string) int {
	b, err := os.ReadFile(filepath.Join(dataDir, "runtime", "ui_port.txt"))
	if err != nil {
		return 20295
	}
	if p, err2 := strconv.Atoi(strings.TrimSpace(string(b))); err2 == nil && p >= 1 && p <= 65535 {
		return p
	}
	return 20295
}

func writeRuntimePort(dataDir string, port int) {
	dir := filepath.Join(dataDir, "runtime")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "ui_port.txt"), []byte(strconv.Itoa(port)), 0o644)
}

func bindHTTP(requested, fallback int) (net.Listener, error) {
	if requested == 0 {
		return net.Listen("tcp", "127.0.0.1:0")
	}
	if requested > 0 {
		return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", requested))
	}
	base := fallback
	if base < 1024 || base > 65535 {
		base = 20295
	}
	for p := base; p <= base+20 && p <= 65535; p++ {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func main() {
	flags := parseCLIFlags(os.Args[1:])
	baseDir := resolveBaseDir()
	dataDir := flags.dataDir
	if strings.TrimSpace(dataDir) == "" {
		dataDir = filepath.Join(baseDir, "data")
	}

	var mutexHandle uintptr
	if !flags.noMutex {
		h, acquired, err := launcher.AcquireSingleInstance("Global\\ModX_HTeam_AutoKhongChe_Single")
		if err == nil && !acquired {
			p := readRuntimePort(dataDir)
			_ = launcher.OpenAppWindow(fmt.Sprintf("http://127.0.0.1:%d", p))
			return
		}
		mutexHandle = h
		defer launcher.ReleaseSingleInstance(mutexHandle)
	}

	st, err := store.New(dataDir)
	if err != nil {
		log.Fatalf("Khởi tạo store thất bại: %v", err)
	}
	cfg := st.GetSettings()

	tcpReq := flags.tcpPort
	if tcpReq < 0 {
		tcpReq = cfg.TCPPort
	}

	app := NewApp(baseDir, st)
	mgr, err := manager.New(baseDir, st, tcpReq, app.TriggerBroadcast)
	if err != nil {
		log.Fatalf("Khởi tạo manager thất bại: %v", err)
	}
	app.BindManager(mgr)

	httpLn, err := bindHTTP(flags.httpPort, cfg.UIPort)
	if err != nil {
		mgr.Close()
		log.Fatalf("Mở HTTP server thất bại: %v", err)
	}
	httpPort := httpLn.Addr().(*net.TCPAddr).Port
	app.SetPorts(httpPort, mgr.TCPPort())
	writeRuntimePort(dataDir, httpPort)

	frontFS, err := fs.Sub(frontendAssets, "frontend")
	if err != nil {
		mgr.Close()
		log.Fatalf("Đọc frontend assets thất bại: %v", err)
	}
	srv := &http.Server{
		Handler:           app.Handler(frontFS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	uiURL := fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	shutdownOnce := make(chan struct{})
	doShutdown := func() {
		select {
		case <-shutdownOnce:
			return
		default:
			close(shutdownOnce)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		app.Close()
		mgr.Close()
		launcher.RequestTrayQuit()
	}
	app.SetShutdownFunc(doShutdown)

	go func() {
		if sErr := srv.Serve(httpLn); sErr != nil && sErr != http.ErrServerClosed {
			log.Printf("HTTP server dừng: %v", sErr)
		}
	}()

	if !flags.noBrowser {
		go func() {
			time.Sleep(150 * time.Millisecond)
			_ = launcher.OpenAppWindow(uiURL)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-sigCh:
			doShutdown()
		case <-shutdownOnce:
		}
	}()

	if !flags.noTray {
		iconPath := filepath.Join(baseDir, "build", "windows", "icon.ico")
		if !existsPath(iconPath) && len(appIconBytes) > 0 {
			tmpIcon := filepath.Join(dataDir, "runtime", "tray.ico")
			_ = os.MkdirAll(filepath.Dir(tmpIcon), 0o755)
			if os.WriteFile(tmpIcon, appIconBytes, 0o644) == nil {
				iconPath = tmpIcon
			}
		}
		launcher.RunTrayLoop(launcher.TrayCallbacks{
			Tooltip:     fmt.Sprintf("MOD X · Auto Khống Chế (:%d)", httpPort),
			OpenUILabel: "Mở QLTK Auto Khống Chế",
			IconPath:    iconPath,
			OnOpenUI:    func() { _ = launcher.OpenAppWindow(uiURL) },
			OnShowAll:   func() { mgr.WindowOp("show", nil, 0, 0) },
			OnHideAll:   func() { mgr.WindowOp("hide", nil, 0, 0) },
			OnExit:      doShutdown,
		})
		doShutdown()
		return
	}

	<-shutdownOnce
}
