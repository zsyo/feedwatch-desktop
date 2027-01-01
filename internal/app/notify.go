package app

import (
	"strings"
	"time"

	"feedwatch/internal/config"
	"feedwatch/internal/notifier"
)

const notifyDetectTTL = 2 * time.Second

// notifyModeForFeed resolves the delivery mode for one feed. The global card
// and sound switches decide the base mode (both off pauses notifications);
// otherwise the subscription's own override (when set) replaces it, and the
// stricter fullscreen or running-process rules apply on top.
func (a *App) notifyModeForFeed(feed string) notifier.DeliveryMode {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	globalMode := config.NotifyModeNormal
	if !cfg.Notify.CardEnabled {
		if cfg.Notify.SoundEnabled {
			globalMode = config.NotifyModeSound
		} else {
			globalMode = config.NotifyModeSilent
		}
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
	if !hasNotifyProcesses(cfg.Processes) {
		processMode = ""
	}
	if fullscreenMode == "" && processMode == "" {
		return config.NotifyModeNormal
	}
	running, fullscreen := a.detectNotifyContext(cfg.Processes, processMode != "", fullscreenMode != "")
	mode := config.NotifyModeNormal
	if processMode != "" && running {
		mode = stricterNotifyMode(mode, processMode)
	}
	if fullscreenMode != "" && fullscreen {
		mode = stricterNotifyMode(mode, fullscreenMode)
	}
	return mode
}

// hasNotifyProcesses reports whether the process rule has at least one
// non-blank entry to match. An empty list disables the rule entirely.
func hasNotifyProcesses(entries []string) bool {
	for _, raw := range entries {
		if strings.TrimSpace(raw) != "" {
			return true
		}
	}
	return false
}

// detectNotifyContext reports whether a listed process is running and whether
// a fullscreen window is in the foreground. Only the enabled rules are probed
// and each result is cached briefly so a notification round does not scan for
// every item.
func (a *App) detectNotifyContext(processes []string, checkProcess, checkFullscreen bool) (bool, bool) {
	a.notifyDetectMu.Lock()
	defer a.notifyDetectMu.Unlock()
	now := time.Now()
	var running, fullscreen bool
	if checkProcess {
		if a.notifyProcessAt.IsZero() || now.Sub(a.notifyProcessAt) >= notifyDetectTTL {
			a.notifyProcessRunning = notifyProcessRunning(processes)
			a.notifyProcessAt = now
		}
		running = a.notifyProcessRunning
	}
	if checkFullscreen {
		if a.notifyFullscreenAt.IsZero() || now.Sub(a.notifyFullscreenAt) >= notifyDetectTTL {
			a.notifyFullscreen = isFullscreenForeground()
			a.notifyFullscreenAt = now
		}
		fullscreen = a.notifyFullscreen
	}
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
	a.notifyNotifyChange()
	return nil
}

// dispatchNotify presents a rendered notification through the channel chosen
// in the live config. Switching channels takes effect on the next batch.
func (a *App) dispatchNotify(msg notifier.Message) {
	a.mu.RLock()
	channel := a.cfg.Notify.Channel
	show := a.show
	nativeShow := a.nativeShow
	a.mu.RUnlock()
	if channel == config.NotifyChannelNative {
		if nativeShow != nil {
			nativeShow(msg)
		}
		return
	}
	if show != nil {
		show(msg)
	}
}

// SetNotifyChannel implements ui.Controller. The channel is read on every
// notification, so switching takes effect without restarting the watcher.
func (a *App) SetNotifyChannel(raw string) error {
	channel, err := config.NormalizeNotifyChannel(raw)
	if err != nil {
		return err
	}
	return a.saveNotify(func(n *config.NotifyConfig) { n.Channel = channel })
}

// SetNotifyCardEnabled implements ui.Controller. Turning off both the card
// and the sound pauses notifications.
func (a *App) SetNotifyCardEnabled(enabled bool) error {
	return a.saveNotify(func(n *config.NotifyConfig) { n.CardEnabled = enabled })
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
