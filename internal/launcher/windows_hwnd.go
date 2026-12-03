//go:build windows

package launcher

import (
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                    = syscall.NewLazyDLL("user32.dll")
	procEnumWindows           = user32.NewProc("EnumWindows")
	procGetWindowThreadProcID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindow              = user32.NewProc("IsWindow")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procIsIconic              = user32.NewProc("IsIconic")
	procGetWindowTextW        = user32.NewProc("GetWindowTextW")
	procGetClassNameW         = user32.NewProc("GetClassNameW")
	procSetWindowTextW        = user32.NewProc("SetWindowTextW")
	procMoveWindow            = user32.NewProc("MoveWindow")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procAttachThreadInput     = user32.NewProc("AttachThreadInput")
	procShowWindow            = user32.NewProc("ShowWindow")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procGetCurrentThreadId    = kernel32.NewProc("GetCurrentThreadId")
)

const (
	swHide           = 0
	swShowNoActivate = 4
	swShow           = 5
	swRestore        = 9
	spiGetWorkArea   = 0x0030
	wmClose          = 0x0010
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	hwndTopMost      = ^uintptr(0)
	hwndNoTopMost    = ^uintptr(1)
)

type rect struct {
	Left, Top, Right, Bottom int32
}

var (
	enumWinMu            sync.Mutex
	findWinTargetPID     uint32
	findWinIncludeHidden bool
	findWinUnity         uintptr
	findWinFallback      uintptr
	findWinCallback      = syscall.NewCallback(enumFindMainWindowProc)
)

func enumFindMainWindowProc(hwnd uintptr, _ uintptr) uintptr {
	if !findWinIncludeHidden {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
	}
	var wpid uint32
	_, _, _ = procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
	if wpid != findWinTargetPID {
		return 1
	}
	var clsBuf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
	cls := ""
	if n > 0 {
		cls = syscall.UTF16ToString(clsBuf[:n])
	}
	if cls == "UnityWndClass" {
		findWinUnity = hwnd
		return 0
	}
	low := strings.ToLower(cls)
	if strings.Contains(low, "uac") || strings.Contains(low, "ime") || strings.Contains(low, "tooltip") {
		return 1
	}
	if findWinFallback == 0 {
		var r rect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok != 0 {
			if (r.Right-r.Left) >= 100 && (r.Bottom-r.Top) >= 80 {
				findWinFallback = hwnd
			}
		}
	}
	return 1
}

func findWindowByPIDWithOpts(pid uint32, includeHidden bool) uintptr {
	if pid == 0 {
		return 0
	}
	enumWinMu.Lock()
	defer enumWinMu.Unlock()
	findWinTargetPID = pid
	findWinIncludeHidden = includeHidden
	findWinUnity = 0
	findWinFallback = 0
	_, _, _ = procEnumWindows.Call(findWinCallback, 0)
	if findWinUnity != 0 {
		return findWinUnity
	}
	return findWinFallback
}

func FindAnyMainWindowByPID(pid uint32) uintptr {
	if h := findWindowByPIDWithOpts(pid, false); h != 0 {
		return h
	}
	return findWindowByPIDWithOpts(pid, true)
}

func IsWindowValid(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func IsWindowVisible(hwnd uintptr) bool {
	if !IsWindowValid(hwnd) {
		return false
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	return vis != 0
}

func SetWindowTitle(hwnd uintptr, title string) {
	if !IsWindowValid(hwnd) {
		return
	}
	p, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func HideWindow(hwnd uintptr) bool {
	if !IsWindowValid(hwnd) {
		return false
	}
	_, _, _ = procShowWindow.Call(hwnd, swHide)
	return !IsWindowVisible(hwnd)
}

func ShowAndRaiseWindow(hwnd uintptr) bool {
	if !IsWindowValid(hwnd) {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else if !IsWindowVisible(hwnd) {
		_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)
	}
	flags := uintptr(swpNoMove | swpNoSize | swpNoActivate | swpShowWindow)
	_, _, _ = procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, flags)
	_, _, _ = procSetWindowPos.Call(hwnd, hwndNoTopMost, 0, 0, 0, 0, flags)
	return IsWindowVisible(hwnd)
}

func FocusWindow(hwnd uintptr) bool {
	if !IsWindowValid(hwnd) {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else if !IsWindowVisible(hwnd) {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
	}
	ShowAndRaiseWindow(hwnd)

	fg, _, _ := procGetForegroundWindow.Call()
	if fg != 0 && fg != hwnd {
		var fgPid uint32
		fgTid, _, _ := procGetWindowThreadProcID.Call(fg, uintptr(unsafe.Pointer(&fgPid)))
		curTid, _, _ := procGetCurrentThreadId.Call()
		if fgTid != 0 && curTid != 0 && fgTid != curTid {
			_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 1)
			_, _, _ = procSetForegroundWindow.Call(hwnd)
			_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 0)
			return IsWindowVisible(hwnd)
		}
	}
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	return IsWindowVisible(hwnd)
}

func ResizeWindow(hwnd uintptr, w, h int) bool {
	if !IsWindowValid(hwnd) || w < 180 || h < 120 {
		return false
	}
	var r rect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	res, _, _ := procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top), uintptr(w), uintptr(h), 1)
	return res != 0
}

func ArrangeGrid(hwnds []uintptr, w, h int) int {
	valid := make([]uintptr, 0, len(hwnds))
	for _, hwnd := range hwnds {
		if !IsWindowValid(hwnd) || !IsWindowVisible(hwnd) {
			continue
		}
		if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
			continue
		}
		valid = append(valid, hwnd)
	}
	if len(valid) == 0 {
		return 0
	}
	var wa rect
	_, _, _ = procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	areaW := int(wa.Right - wa.Left)
	if areaW <= 0 {
		areaW = 1920
	}
	areaH := int(wa.Bottom - wa.Top)
	if areaH <= 0 {
		areaH = 1032
	}
	if w <= 0 {
		w = 480
	}
	if h <= 0 {
		h = 300
	}
	if w > areaW {
		w = areaW
	}
	if h > areaH {
		h = areaH
	}
	cols := areaW / w
	if cols < 1 {
		cols = 1
	}
	arranged := 0
	for i, hwnd := range valid {
		col := i % cols
		row := i / cols
		x := int(wa.Left) + col*w
		y := int(wa.Top) + row*h
		if y+h > int(wa.Bottom) {
			y = int(wa.Top)
		}
		if r, _, _ := procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1); r != 0 {
			arranged++
		}
	}
	return arranged
}

func bindLaunchedWindow(pid uint32, title string, hideOnReady bool, onReady func(uint32, uintptr)) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !IsProcessAlive(pid) {
			return
		}
		if hwnd := FindAnyMainWindowByPID(pid); hwnd != 0 {
			SetWindowTitle(hwnd, title)
			if hideOnReady {
				HideWindow(hwnd)
			}
			if onReady != nil {
				onReady(pid, hwnd)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
