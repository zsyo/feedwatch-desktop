//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	notifyUser32 = windows.NewLazySystemDLL("user32.dll")
	notifyShell  = windows.NewLazySystemDLL("shell32.dll")

	procGetForegroundWindow          = notifyUser32.NewProc("GetForegroundWindow")
	procGetWindowRect                = notifyUser32.NewProc("GetWindowRect")
	procMonitorFromWindow            = notifyUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW              = notifyUser32.NewProc("GetMonitorInfoW")
	procIsIconic                     = notifyUser32.NewProc("IsIconic")
	procGetClassNameW                = notifyUser32.NewProc("GetClassNameW")
	procSHQueryUserNotificationState = notifyShell.NewProc("SHQueryUserNotificationState")
)

const (
	monitorDefaultToNearest   = 2
	qunsRunningD3DFullScreen  = 3
	qunsPresentationMode      = 4
	fullscreenTolerancePixels = 2
)

type monitorInfo struct {
	cbSize uint32
	rect   windows.Rect
	_      windows.Rect // rcWork, required for the Win32 MONITORINFO layout
	_      uint32       // dwFlags, required for the Win32 MONITORINFO layout
}

type systemProcess struct {
	pid      uint32
	parentID uint32
	name     string
}

func snapshotProcesses() ([]systemProcess, string, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, "", err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, "", err
	}
	exe, err := os.Executable()
	appDir := ""
	if err == nil {
		appDir = filepath.Dir(exe)
	}
	var procs []systemProcess
	for {
		procs = append(procs, systemProcess{
			pid:      entry.ProcessID,
			parentID: entry.ParentProcessID,
			name:     windows.UTF16ToString(entry.ExeFile[:]),
		})
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return procs, appDir, nil
}

func processImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// notifyProcessRunning reports whether any configured process name or full
// path is currently running. Matching is case-insensitive; a bare name
// without an extension also matches the same name with ".exe".
func notifyProcessRunning(entries []string) bool {
	var names, paths []string
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.ContainsAny(entry, `\/:`) {
			paths = append(paths, entry)
			continue
		}
		names = append(names, entry)
		if !strings.HasSuffix(strings.ToLower(entry), ".exe") {
			names = append(names, entry+".exe")
		}
	}
	if len(names) == 0 && len(paths) == 0 {
		return false
	}
	procs, _, err := snapshotProcesses()
	if err != nil {
		return false
	}
	for _, p := range procs {
		if p.pid <= 4 {
			continue
		}
		for _, name := range names {
			if strings.EqualFold(p.name, name) {
				return true
			}
		}
	}
	if len(paths) == 0 {
		return false
	}
	for _, p := range procs {
		if p.pid <= 4 {
			continue
		}
		path := processImagePath(p.pid)
		if path == "" {
			continue
		}
		for _, want := range paths {
			if strings.EqualFold(path, want) {
				return true
			}
		}
	}
	return false
}

// isFullscreenForeground reports whether the foreground window covers its
// monitor completely (an exclusive fullscreen game or a borderless fullscreen
// window), or the shell reports a D3D fullscreen or presentation state.
func isFullscreenForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return false
	}
	if isShellWindow(hwnd) {
		return false
	}
	var state uint32
	if hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); hr == 0 &&
		(state == qunsRunningD3DFullScreen || state == qunsPresentationMode) {
		return true
	}
	var rect windows.Rect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return false
	}
	monitor, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if monitor == 0 {
		return false
	}
	info := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return false
	}
	mon := info.rect
	const tol = fullscreenTolerancePixels
	return rect.Left <= mon.Left+tol && rect.Top <= mon.Top+tol &&
		rect.Right >= mon.Right-tol && rect.Bottom >= mon.Bottom-tol
}

// isShellWindow reports whether hwnd belongs to the desktop or taskbar shell,
// which also covers the monitor but is not a fullscreen application.
func isShellWindow(hwnd uintptr) bool {
	var buf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	switch strings.ToLower(windows.UTF16ToString(buf[:n])) {
	case "progman", "workerw", "shell_traywnd", "shell_secondarytraywnd", "taskui", "foregroundstaging":
		return true
	default:
		return false
	}
}
