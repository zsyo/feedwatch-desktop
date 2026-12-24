//go:build !windows

package app

func installerRunning() bool { return false }
