package localepack_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"feedwatch/internal/localepack"
	"feedwatch/resources/data/locales"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPickLocale(t *testing.T) {
	tests := []struct {
		name      string
		chosen    string
		available []string
		want      string
	}{
		{"follows system", "", []string{"zh-Hans"}, ""},
		{"keeps available language", "de", []string{"zh-Hans", "de"}, "de"},
		{"keeps source language", "zh-Hans", []string{"zh-Hans"}, "zh-Hans"},
		{"falls back to source", "de", []string{"zh-Hans"}, "zh-Hans"},
		{"falls back even with another external language", "de", []string{"zh-Hans", "ja"}, "zh-Hans"},
		{"keeps pseudo locale", "en-XA", []string{"zh-Hans"}, "en-XA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := localepack.PickLocale(tt.chosen, tt.available); got != tt.want {
				t.Fatalf("PickLocale(%q, %v) = %q, want %q", tt.chosen, tt.available, got, tt.want)
			}
		})
	}
}

func TestReloadLoadsValidAndSkipsInvalid(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "de.json", `{"mygo.appName":"FeedWatch DE"}`)
	write(t, dir, "zh-Hans.json", `{"mygo.appDescription":"外部中文"}`)
	write(t, dir, "zh_hans.json", `{"mygo.appName":"bad name"}`)
	write(t, dir, "fr.json", `not json`)
	write(t, dir, "es.json", `["not", "an", "object"]`)
	write(t, dir, "notes.txt", "ignored")
	sourceDescription := locales.Catalog.Format("zh-Hans", "mygo.appDescription", nil)

	pack := localepack.New(dir)
	t.Cleanup(func() { _ = locales.Catalog.Remove("de") })
	langs, errs := pack.Reload()

	if !slices.Contains(langs, "zh-Hans") || !slices.Contains(langs, "de") {
		t.Fatalf("languages after reload = %v, want zh-Hans and de", langs)
	}
	for _, tag := range []string{"zh_hans", "fr", "es", "notes"} {
		if slices.Contains(langs, tag) {
			t.Fatalf("invalid file %s.json was loaded as a language: %v", tag, langs)
		}
	}
	if len(errs) != 3 {
		t.Fatalf("skipped files = %v, want 3", errs)
	}
	if got := locales.Catalog.Format("de", "mygo.appName", nil); got != "FeedWatch DE" {
		t.Fatalf("German appName = %q, want the external value", got)
	}
	if got := locales.Catalog.Format("zh-Hans", "mygo.appDescription", nil); got != sourceDescription {
		t.Fatalf("source appDescription = %q, want the built-in value %q", got, sourceDescription)
	}
}

func TestReloadReplacesAndRemoves(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "de.json", `{"mygo.appName":"Deutsch 1"}`)
	sourceName := locales.Catalog.Format("zh-Hans", "mygo.appName", nil)

	pack := localepack.New(dir)
	t.Cleanup(func() { _ = locales.Catalog.Remove("de") })
	if _, errs := pack.Reload(); len(errs) != 0 {
		t.Fatalf("reload errors = %v", errs)
	}
	if got := locales.Catalog.Format("de", "mygo.appName", nil); got != "Deutsch 1" {
		t.Fatalf("German appName = %q, want Deutsch 1", got)
	}

	write(t, dir, "de.json", `{"mygo.appName":"Deutsch 2"}`)
	if _, errs := pack.Reload(); len(errs) != 0 {
		t.Fatalf("reload errors = %v", errs)
	}
	if got := locales.Catalog.Format("de", "mygo.appName", nil); got != "Deutsch 2" {
		t.Fatalf("German appName after update = %q, want Deutsch 2", got)
	}

	if err := os.Remove(filepath.Join(dir, "de.json")); err != nil {
		t.Fatal(err)
	}
	langs, errs := pack.Reload()
	if len(errs) != 0 {
		t.Fatalf("reload errors after delete = %v", errs)
	}
	if slices.Contains(langs, "de") {
		t.Fatalf("removed language still listed: %v", langs)
	}
	if got := locales.Catalog.Format("de", "mygo.appName", nil); got != sourceName {
		t.Fatalf("removed language lookup = %q, want source %q", got, sourceName)
	}
}

func TestReloadRemovesLanguageWhenFileBecomesInvalid(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "de.json", `{"mygo.appName":"Deutsch"}`)
	sourceName := locales.Catalog.Format("zh-Hans", "mygo.appName", nil)

	pack := localepack.New(dir)
	t.Cleanup(func() { _ = locales.Catalog.Remove("de") })
	if _, errs := pack.Reload(); len(errs) != 0 {
		t.Fatalf("reload errors = %v", errs)
	}
	write(t, dir, "de.json", `not json`)
	langs, errs := pack.Reload()
	if len(errs) != 1 {
		t.Fatalf("reload errors = %v, want 1 for the broken file", errs)
	}
	if slices.Contains(langs, "de") {
		t.Fatalf("broken language still listed: %v", langs)
	}
	if got := locales.Catalog.Format("de", "mygo.appName", nil); got != sourceName {
		t.Fatalf("broken language lookup = %q, want source %q", got, sourceName)
	}
}

func TestEnsureTemplate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data", "locales")
	tmpl := t.TempDir()
	write(t, tmpl, "zh-Hans.json", `{"mygo.appName":"模板"}`)

	pack := localepack.New(dir)
	if err := pack.EnsureTemplate(tmpl); err != nil {
		t.Fatalf("EnsureTemplate: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "zh-Hans.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"mygo.appName":"模板"}` {
		t.Fatalf("copied template = %q", data)
	}

	if err := os.WriteFile(filepath.Join(dir, "zh-Hans.json"), []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := pack.EnsureTemplate(tmpl); err != nil {
		t.Fatalf("EnsureTemplate over existing file: %v", err)
	}
	data, err = os.ReadFile(filepath.Join(dir, "zh-Hans.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "edited" {
		t.Fatalf("existing template was overwritten: %q", data)
	}
}

func TestEnsureTemplateWithoutTemplate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locales")
	pack := localepack.New(dir)
	if err := pack.EnsureTemplate(t.TempDir()); err != nil {
		t.Fatalf("EnsureTemplate without template source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "zh-Hans.json")); !os.IsNotExist(err) {
		t.Fatalf("template should not exist: %v", err)
	}
	if err := pack.EnsureTemplate(dir); err != nil {
		t.Fatalf("EnsureTemplate from and to the same directory: %v", err)
	}
}
