package app

import (
	"path/filepath"
	"strings"
)

const installerPrefix = "feedwatch-setup"

// InstallerProcess returns the name of a running NSIS installer or uninstaller
// for this app, or "" when none is running. The installer asks running
// processes to close before replacing files, but CloseMainWindow() does not
// deliver WM_CLOSE to a window hidden in the tray; detecting the process lets
// the app quit on its own in that case too.
func InstallerProcess() string { return installerProcess() }

// InstallerRunning reports whether an NSIS installer or uninstaller for this
// app is currently running.
func InstallerRunning() bool { return InstallerProcess() != "" }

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
