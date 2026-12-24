package app

import (
	"path/filepath"
	"strings"
)

const (
	installerPrefix = "feedwatch-setup"
	closerProcess   = "powershell.exe"
)

// InstallerProcess returns the name of a running installer or uninstaller for
// this app, or "" when none is running.
func InstallerProcess() string { return installerProcess() }

// InstallerClosingProcess returns the name of the installer whose close-app
// helper is running, or "" when no installer is closing the app. A WM_CLOSE
// from the installer and a user clicking the window close button are the same
// Windows message, so the app distinguishes them by the PowerShell helper that
// mygo's NSIS installer spawns while waiting for the app to exit.
func InstallerClosingProcess() string { return installerClosingProcess() }

// isInstallerProcess checks whether a process is this app's installer or an
// uninstaller located in the app directory.
func isInstallerProcess(name, path, appDir string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, installerPrefix) && strings.HasSuffix(lower, ".exe") {
		return true
	}
	if !strings.HasPrefix(lower, "unins") || !strings.HasSuffix(lower, ".exe") || appDir == "" || path == "" {
		return false
	}
	return strings.EqualFold(filepath.Dir(path), appDir)
}

// isInstallerCloser checks whether a process is the close-app helper started
// directly by one of the installer processes.
func isInstallerCloser(name string, parentPID uint32, installerPIDs map[uint32]bool) bool {
	return strings.EqualFold(name, closerProcess) && installerPIDs[parentPID]
}
