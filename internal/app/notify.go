package app

import (
	"strings"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/notifier"
)

const notifyDetectTTL = 2 * time.Second

// notifyModeForFeed resolves the delivery mode for one feed. A pending global
// silence pauses everything; otherwise the subscription's own override (when
// set) replaces the global mode, and the stricter fullscreen or
// running-process rules apply on top.
func (a *App) notifyModeForFeed(feed string) notifier.DeliveryMode {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	globalMode := config.NotifyModeNormal
	if m, err := config.NormalizeNotifyMode(cfg.Notify.Mode); err == nil && m != "" {
		globalMode = m
	}
	mode := globalMode
	if globalMode != config.NotifyModeSilent {
		for _, r := range cfg.Repos {
			if r.Name != feed {
				continue
			}
			if m, err := config.NormalizeNotifyMode(r.NotifyMode); err == nil && m != "" {
				mode = m
			}
			break
		}
	}
	mode = stricterNotifyMode(mode, a.notifyRestriction(cfg.Notify))
	switch mode {
	case config.NotifyModeSound:
		return notifier.DeliverySoundOnly
	case config.NotifyModeSilent:
		return notifier.DeliverySilent
	default:
		return notifier.DeliveryNormal
	}
}

// notifyRestriction returns the strictest mode required by the fullscreen and
// running-process rules, or normal when neither rule applies.
func (a *App) notifyRestriction(cfg config.NotifyConfig) string {
	fullscreenMode, _ := config.NormalizeNotifyMode(cfg.FullscreenMode)
	processMode, _ := config.NormalizeNotifyMode(cfg.ProcessMode)
	if fullscreenMode == "" && processMode == "" {
		return config.NotifyModeNormal
	}
	running, fullscreen := a.detectNotifyContext(cfg.Processes)
	mode := config.NotifyModeNormal
	if processMode != "" && running {
		mode = stricterNotifyMode(mode, processMode)
	}
	if fullscreenMode != "" && fullscreen {
		mode = stricterNotifyMode(mode, fullscreenMode)
	}
	return mode
}

// detectNotifyContext reports whether a listed process is running and whether
// a fullscreen window is in the foreground. The result is cached briefly so a
// notification round does not scan processes for every item.
func (a *App) detectNotifyContext(processes []string) (bool, bool) {
	a.notifyDetectMu.Lock()
	defer a.notifyDetectMu.Unlock()
	if !a.notifyDetectAt.IsZero() && time.Since(a.notifyDetectAt) < notifyDetectTTL {
		return a.notifyProcessRunning, a.notifyFullscreen
	}
	running := notifyProcessRunning(processes)
	fullscreen := isFullscreenForeground()
	a.notifyDetectAt = time.Now()
	a.notifyProcessRunning = running
	a.notifyFullscreen = fullscreen
	return running, fullscreen
}

// stricterNotifyMode returns the more restrictive of two delivery modes:
// silent beats sound, sound beats normal.
func stricterNotifyMode(a, b string) string {
	rank := func(mode string) int {
		switch mode {
		case config.NotifyModeSilent:
			return 2
		case config.NotifyModeSound:
			return 1
		default:
			return 0
		}
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// saveNotify applies update to a copy of the notify config, validates and
// persists it, then swaps the live config only after the save succeeds.
func (a *App) saveNotify(update func(*config.NotifyConfig)) error {
	a.mu.Lock()
	next := a.cfg
	a.mu.Unlock()
	update(&next.Notify)
	if err := next.Validate(); err != nil {
		return err
	}
	if err := a.st.SaveConfig(next); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = next
	a.mu.Unlock()
	return nil
}

// SetNotifyMode implements ui.Controller. The global mode defaults to normal
// when raw is empty or "off".
func (a *App) SetNotifyMode(raw string) error {
	mode, err := config.NormalizeNotifyMode(raw)
	if err != nil {
		return err
	}
	if mode == "" {
		mode = config.NotifyModeNormal
	}
	return a.saveNotify(func(n *config.NotifyConfig) { n.Mode = mode })
}

// SetNotifyFullscreenMode implements ui.Controller. Empty or "off" disables
// the fullscreen rule.
func (a *App) SetNotifyFullscreenMode(raw string) error {
	mode, err := config.NormalizeNotifyMode(raw)
	if err != nil {
		return err
	}
	return a.saveNotify(func(n *config.NotifyConfig) { n.FullscreenMode = mode })
}

// SetNotifyProcessMode implements ui.Controller. Empty or "off" disables the
// process rule.
func (a *App) SetNotifyProcessMode(raw string) error {
	mode, err := config.NormalizeNotifyMode(raw)
	if err != nil {
		return err
	}
	return a.saveNotify(func(n *config.NotifyConfig) { n.ProcessMode = mode })
}

// SetNotifyProcesses implements ui.Controller. It replaces the list of
// processes watched by the process rule.
func (a *App) SetNotifyProcesses(processes []string) error {
	clean := make([]string, 0, len(processes))
	for _, p := range processes {
		if entry := strings.TrimSpace(p); entry != "" {
			clean = append(clean, entry)
		}
	}
	return a.saveNotify(func(n *config.NotifyConfig) { n.Processes = clean })
}
