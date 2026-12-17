package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewRotatesPreviousLog(t *testing.T) {
	dir := t.TempDir()
	latest := filepath.Join(dir, LatestFile)
	if err := os.WriteFile(latest, []byte("previous run\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	l, err := New(dir, true, "info")
	if err != nil {
		t.Fatal(err)
	}
	l.Slog().Info("new run")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	current, err := os.ReadFile(latest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(current), "new run") || strings.Contains(string(current), "previous run") {
		t.Fatalf("unexpected live log: %q", current)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var archives []string
	for _, entry := range entries {
		if entry.Name() != LatestFile {
			archives = append(archives, entry.Name())
		}
	}
	if len(archives) != 1 {
		t.Fatalf("want one archive, got %v", archives)
	}
	if _, ok := archiveTime(archives[0]); !ok {
		t.Fatalf("archive %q does not use the timestamp format", archives[0])
	}
	archived, err := os.ReadFile(filepath.Join(dir, archives[0]))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(archived), "previous run") {
		t.Fatalf("archive does not contain old log: %q", archived)
	}
}

func TestCleanupKeepsOnlyRecentArchives(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-8*24*time.Hour).Format(archiveLayout) + ".log"
	recent := time.Now().Add(-24*time.Hour).Format(archiveLayout) + ".log"
	for name, content := range map[string]string{
		old:          "old",
		recent:       "recent",
		"crash.log":  "crash",
		"custom.log": "custom",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	l, err := New(dir, true, "info")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
		t.Fatalf("old archive was not removed: %v", err)
	}
	for _, name := range []string{recent, "crash.log", "custom.log", LatestFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s should be kept: %v", name, err)
		}
	}
}

func TestReconfigureAppliesEnabledAndLevel(t *testing.T) {
	dir := t.TempDir()
	l, err := New(dir, false, "info")
	if err != nil {
		t.Fatal(err)
	}
	l.Slog().Info("ignored by switch")
	l.Slog().Error("also ignored by switch")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, LatestFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("disabled logger wrote %q", data)
	}

	l, err = New(dir, true, "error")
	if err != nil {
		t.Fatal(err)
	}
	l.Slog().Info("hidden by level")
	l.Slog().Error("visible at error")
	l.Reconfigure(true, "info")
	l.Slog().Info("visible after level change")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(dir, LatestFile))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "hidden by level") {
		t.Fatalf("low-level record leaked: %q", text)
	}
	for _, want := range []string{"visible at error", "visible after level change"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
}

func TestRecordsAreJSONLines(t *testing.T) {
	dir := t.TempDir()
	l, err := New(dir, true, "info")
	if err != nil {
		t.Fatal(err)
	}
	l.Slog().Info("json record", "feed", "demo")
	l.Slog().Warn("warn record")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, LatestFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want two log lines, got %d: %q", len(lines), data)
	}
	for i, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("line %d is not JSON: %q: %v", i+1, line, err)
		}
		for _, key := range []string{"time", "level", "msg"} {
			if _, ok := record[key]; !ok {
				t.Fatalf("line %d is missing %q: %q", i+1, key, line)
			}
		}
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first["msg"] != "json record" || first["feed"] != "demo" {
		t.Fatalf("unexpected first record: %v", first)
	}
}
