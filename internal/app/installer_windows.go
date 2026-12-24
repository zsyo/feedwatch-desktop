//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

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

func installerProcess() string {
	procs, appDir, err := snapshotProcesses()
	if err != nil {
		return ""
	}
	for _, p := range procs {
		if isInstallerProcess(p.name, installerCandidatePath(p.name, p.pid), appDir) {
			return p.name
		}
	}
	return ""
}

func installerClosingProcess() string {
	procs, appDir, err := snapshotProcesses()
	if err != nil {
		return ""
	}
	installers := make(map[uint32]string)
	for _, p := range procs {
		if isInstallerProcess(p.name, installerCandidatePath(p.name, p.pid), appDir) {
			installers[p.pid] = p.name
		}
	}
	if len(installers) == 0 {
		return ""
	}
	installerPIDs := make(map[uint32]bool, len(installers))
	for pid := range installers {
		installerPIDs[pid] = true
	}
	for _, p := range procs {
		if isInstallerCloser(p.name, p.parentID, installerPIDs) {
			return installers[p.parentID]
		}
	}
	return ""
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
