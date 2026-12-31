//go:build !windows

package app

func notifyProcessRunning(entries []string) bool { return false }

func isFullscreenForeground() bool { return false }
