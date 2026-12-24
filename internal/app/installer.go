package app

import (
	"path/filepath"
	"strings"
)

const installerPrefix = "feedwatch-setup"

// InstallerRunning reports whether an NSIS installer or uninstaller for this
// app is currently running. The installer sends WM_CLOSE (CloseEvent.Quitting
// is false) before replacing files; in that case the app must quit instead of
// hiding to the tray so the installer does not wait for its timeout and kill
// the process.
func InstallerRunning() bool { return installerRunning() }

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
