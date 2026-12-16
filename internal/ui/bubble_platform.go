package ui

import (
	"os"
	"runtime"
	"strings"
)

// bubbleAnchor describes where notification decks attach on screen.
type bubbleAnchor int

const (
	// bubbleBottomRight attaches to the bottom-right corner and expands upward.
	bubbleBottomRight bubbleAnchor = iota
	// bubbleTopRight attaches to the top-right corner and expands downward.
	bubbleTopRight
	// bubbleTopCenter attaches to the top-center and expands downward.
	bubbleTopCenter
)

func (a bubbleAnchor) expandsDown() bool {
	return a == bubbleTopRight || a == bubbleTopCenter
}

// bubbleAnchorForPlatform picks the notification anchor from the platform and,
// on Linux, the desktop environment.
func bubbleAnchorForPlatform() bubbleAnchor {
	switch runtime.GOOS {
	case "windows":
		return bubbleBottomRight
	case "darwin":
		return bubbleTopRight
	case "linux":
		switch linuxDesktop() {
		case "gnome":
			return bubbleTopCenter
		case "kde":
			return bubbleBottomRight
		default:
			return bubbleTopRight
		}
	default:
		return bubbleTopRight
	}
}

// linuxDesktop identifies the active desktop environment from the standard
// XDG/session environment variables.
func linuxDesktop() string {
	desktop := strings.ToLower(strings.Join([]string{
		os.Getenv("XDG_CURRENT_DESKTOP"),
		os.Getenv("XDG_SESSION_DESKTOP"),
		os.Getenv("DESKTOP_SESSION"),
	}, ":"))
	if strings.Contains(desktop, "kde") || strings.Contains(desktop, "plasma") {
		return "kde"
	}
	if strings.Contains(desktop, "gnome") {
		return "gnome"
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("KDE_FULL_SESSION"))); v == "true" || v == "1" {
		return "kde"
	}
	if strings.TrimSpace(os.Getenv("GNOME_DESKTOP_SESSION_ID")) != "" {
		return "gnome"
	}
	return ""
}
