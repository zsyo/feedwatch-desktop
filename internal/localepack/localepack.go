// Package localepack loads external language files from the app's data
// directory at run time: each <BCP 47>.json file adds a language, while the
// built-in source language stays the fallback.
package localepack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"feedwatch/resources/data/locales"
)

// Source is the app's built-in source language, which every message falls
// back to and external files never replace.
const Source = "zh-Hans"

// Pack loads the language files of a directory into the app's catalog.
type Pack struct {
	mu      sync.Mutex
	dir     string
	builtin map[string]bool
	applied []string
}

// New returns a Pack that reads language files from dir. Languages in the
// catalog at this moment are built in and are never replaced by external
// files.
func New(dir string) *Pack {
	builtin := map[string]bool{}
	for _, tag := range locales.Catalog.Languages() {
		builtin[tag] = true
	}
	return &Pack{dir: dir, builtin: builtin}
}

// Dir returns the directory the pack reads.
func (p *Pack) Dir() string { return p.dir }

// Reload scans the pack directory, registers every valid external language
// file, replaces languages whose files changed, and removes languages whose
// files were deleted or became invalid. It returns the catalog's languages
// after the reload and the files it skipped. Reload is safe to call again.
func (p *Pack) Reload() ([]string, []error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	files, errs := p.scan()
	valid := slices.Sorted(maps.Keys(files))

	var removed []string
	for _, tag := range p.applied {
		if _, ok := files[tag]; !ok {
			removed = append(removed, tag)
		}
	}
	if len(removed) > 0 {
		if err := locales.Catalog.Remove(removed...); err != nil {
			errs = append(errs, fmt.Errorf("localepack: remove external languages: %w", err))
		}
	}
	p.applied = slices.DeleteFunc(p.applied, func(tag string) bool {
		return !slices.Contains(valid, tag)
	})
	if len(files) > 0 {
		mem := make(memFS, len(files))
		for tag, data := range files {
			mem[tag+".json"] = data
		}
		if err := locales.Catalog.Set(mem); err != nil {
			errs = append(errs, fmt.Errorf("localepack: load external languages: %w", err))
		} else {
			p.applied = valid
		}
	}
	return locales.Catalog.Languages(), errs
}

// scan reads the valid language files of the pack directory, by tag, and
// reports the files it skipped.
func (p *Pack) scan() (map[string][]byte, []error) {
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{fmt.Errorf("localepack: read locales directory: %w", err)}
	}
	files := map[string][]byte{}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		tag := strings.TrimSuffix(name, ".json")
		if i18n.Normalize(tag) != tag || i18n.IsPseudo(tag) {
			errs = append(errs, fmt.Errorf("%s: not a canonical BCP 47 language tag, as de.json or zh-Hant.json", name))
			continue
		}
		if p.builtin[tag] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.dir, name))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: read language file: %w", name, err))
			continue
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
			errs = append(errs, fmt.Errorf("%s: not a JSON object", name))
			continue
		}
		files[tag] = data
	}
	return files, errs
}

// EnsureTemplate copies the source language template from templateDir into
// the pack directory when it has none, so the user can copy and translate
// it. It never overwrites an existing file.
func (p *Pack) EnsureTemplate(templateDir string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return fmt.Errorf("localepack: create locales directory: %w", err)
	}
	dst := filepath.Join(p.dir, Source+".json")
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("localepack: stat template: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(templateDir, Source+".json"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("localepack: read template: %w", err)
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return fmt.Errorf("localepack: write template: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("localepack: write template: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("localepack: write template: %w", err)
	}
	return nil
}

// PickLocale reports the locale to keep when the app chose chosen and the
// available languages are listed. An empty chosen follows the system and
// stays; a chosen or pseudo locale that is still available stays; a chosen
// language that is no longer available falls back to the source language.
func PickLocale(chosen string, available []string) string {
	if chosen == "" || i18n.IsPseudo(chosen) || slices.Contains(available, chosen) {
		return chosen
	}
	return Source
}

// EnsureLocale makes the running app fall back to the source language when
// the language it chose is no longer available.
func EnsureLocale() {
	if !mygo.App.IsReady() {
		return
	}
	chosen := mygo.App.ChosenLocale()
	if want := PickLocale(chosen, mygo.App.Languages()); want != chosen {
		mygo.App.SetLocale(want)
	}
}

// memFS serves the scanned language files to the catalog as an fs.FS, so
// that one bad file name does not stop the others from loading.
type memFS map[string][]byte

func (m memFS) Open(name string) (fs.File, error) {
	data, ok := m[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &memFile{name: name, Reader: bytes.NewReader(data)}, nil
}

func (m memFS) ReadFile(name string) ([]byte, error) {
	data, ok := m[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return data, nil
}

func (m memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." && name != "" {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	entries := make([]fs.DirEntry, 0, len(m))
	for _, name := range slices.Sorted(maps.Keys(m)) {
		entries = append(entries, memDirEntry{name: name, size: int64(len(m[name]))})
	}
	return entries, nil
}

type memFile struct {
	name string
	*bytes.Reader
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	return memInfo{name: f.name, size: int64(f.Size())}, nil
}

func (f *memFile) Close() error { return nil }

type memDirEntry struct {
	name string
	size int64
}

func (d memDirEntry) Name() string               { return d.name }
func (d memDirEntry) IsDir() bool                { return false }
func (d memDirEntry) Type() fs.FileMode          { return 0 }
func (d memDirEntry) Info() (fs.FileInfo, error) { return memInfo{name: d.name, size: d.size}, nil }

type memInfo struct {
	name string
	size int64
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return i.size }
func (i memInfo) Mode() fs.FileMode  { return 0o644 }
func (i memInfo) ModTime() time.Time { return time.Time{} }
func (i memInfo) IsDir() bool        { return false }
func (i memInfo) Sys() any           { return nil }
