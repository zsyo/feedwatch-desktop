//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func installerProcess() string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return ""
	}
	exe, err := os.Executable()
	appDir := ""
	if err == nil {
		appDir = filepath.Dir(exe)
	}
	for {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if isInstallerProcess(name, installerCandidatePath(name, entry.ProcessID), appDir) {
			return name
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			return ""
		}
	}
}

func installerCandidatePath(name string, pid uint32) string {
	lower := strings.ToLower(name)
	if !strings.HasPrefix(lower, "unins") || !strings.HasSuffix(lower, ".exe") {
		return ""
	}
	return processImagePath(pid)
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
