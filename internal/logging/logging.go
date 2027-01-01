// Package logging owns the application's file log: a live latest.log plus
// timestamped archives rotated at startup and daily midnight.
package logging

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// LatestFile is the name of the live log file.
	LatestFile    = "latest.log"
	archiveLayout = "2006-01-02_15-04-05"
	retention     = 7 * 24 * time.Hour
)

// Logger writes slog records to the live log file and rotates it on a daily
// timer. It is safe for concurrent use by watcher goroutines and the UI.
type Logger struct {
	mu       sync.Mutex
	dir      string
	file     *os.File
	enabled  bool
	level    slog.LevelVar
	slog     *slog.Logger
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

// New prepares the log directory, rotates any previous latest.log, creates a
// fresh one and starts the midnight rotation timer.
func New(dir string, enabled bool, level string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("logging: create directory: %w", err)
	}
	l := &Logger{
		dir:     dir,
		enabled: enabled,
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	l.level.Set(ParseLevel(level))
	l.slog = slog.New(slog.NewJSONHandler(l, &slog.HandlerOptions{Level: &l.level}))
	if err := l.rotate(); err != nil {
		return nil, err
	}
	l.Cleanup()
	go l.run()
	return l, nil
}

// Slog returns the shared structured logger used by the application.
func (l *Logger) Slog() *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l.slog
}

// LatestPath returns the full path of the live log file.
func (l *Logger) LatestPath() string {
	if l == nil {
		return ""
	}
	return filepath.Join(l.dir, LatestFile)
}

// Reconfigure applies the persisted log switch and level at runtime.
func (l *Logger) Reconfigure(enabled bool, level string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.enabled = enabled
	l.level.Set(ParseLevel(level))
	l.mu.Unlock()
}

// Write implements io.Writer for slog's text handler.
func (l *Logger) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.enabled || l.file == nil {
		return len(p), nil
	}
	return l.file.Write(p)
}

// Close stops the rotation timer and closes the live log file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.stopOnce.Do(func() { close(l.stop) })
	<-l.done
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

// Cleanup removes archived logs older than seven days. latest.log and mygo's
// crash.log are never removed.
func (l *Logger) Cleanup() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked()
}

func (l *Logger) cleanupLocked() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-retention)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == LatestFile || name == "crash.log" || !strings.HasSuffix(name, ".log") {
			continue
		}
		created, ok := archiveTime(name)
		if !ok {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			created = info.ModTime()
		}
		if created.Before(cutoff) {
			_ = os.Remove(filepath.Join(l.dir, name))
		}
	}
}

func (l *Logger) rotate() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rotateLocked()
}

func (l *Logger) rotateLocked() error {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	latest := filepath.Join(l.dir, LatestFile)
	if info, err := os.Stat(latest); err == nil && !info.IsDir() {
		if err := os.Rename(latest, l.archivePath()); err != nil {
			return fmt.Errorf("logging: rotate %s: %w", latest, err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("logging: stat %s: %w", latest, err)
	}
	file, err := os.OpenFile(latest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("logging: create %s: %w", latest, err)
	}
	l.file = file
	return nil
}

func (l *Logger) archivePath() string {
	base := time.Now().Format(archiveLayout)
	path := filepath.Join(l.dir, base+".log")
	for n := 2; ; n++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path
		}
		path = filepath.Join(l.dir, fmt.Sprintf("%s-%d.log", base, n))
	}
}

func (l *Logger) run() {
	defer close(l.done)
	for {
		timer := time.NewTimer(timeUntilMidnight())
		select {
		case <-l.stop:
			timer.Stop()
			return
		case <-timer.C:
			if err := l.rotate(); err != nil {
				fmt.Fprintln(os.Stderr, "feedwatch: log rotation:", err)
			}
			l.Cleanup()
		}
	}
}

func timeUntilMidnight() time.Duration {
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)
	return time.Until(next)
}

func archiveTime(name string) (time.Time, bool) {
	base := strings.TrimSuffix(name, ".log")
	if len(base) < len(archiveLayout) {
		return time.Time{}, false
	}
	stamp := base[:len(archiveLayout)]
	// Rotation adds -2, -3, ... to the timestamp when two archives land in
	// the same second. Accept only those names, never unrelated log files.
	if rest := base[len(archiveLayout):]; rest != "" {
		if !strings.HasPrefix(rest, "-") || len(rest) == 1 {
			return time.Time{}, false
		}
		for _, c := range rest[1:] {
			if c < '0' || c > '9' {
				return time.Time{}, false
			}
		}
	}
	t, err := time.ParseInLocation(archiveLayout, stamp, time.Local)
	return t, err == nil
}

// ParseLevel maps a persisted level name to slog's level. Unknown values fall
// back to info, matching ApplyDefaults for hand-edited configurations.
func ParseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
