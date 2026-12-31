package app

import (
	"errors"

	"feedwatch/internal/localepack"
	"feedwatch/resources/data/locales"
)

// SetLocalePack installs the external language pack used by ReloadLocales.
func (a *App) SetLocalePack(pack *localepack.Pack) {
	a.mu.Lock()
	a.locales = pack
	a.mu.Unlock()
}

// LocalesDir returns the directory external language files are read from.
func (a *App) LocalesDir() string {
	a.mu.RLock()
	pack := a.locales
	a.mu.RUnlock()
	if pack == nil {
		return ""
	}
	return pack.Dir()
}

// ReloadLocales rescans the external language directory, logs the files it
// skipped, and makes the app fall back to the source language when the
// language it chose is no longer available. It returns the languages
// available after the scan.
func (a *App) ReloadLocales() ([]string, error) {
	a.mu.RLock()
	pack := a.locales
	a.mu.RUnlock()
	if pack == nil {
		return nil, errors.New(locales.AppErrLocalePackMissing())
	}
	langs, errs := pack.Reload()
	for _, err := range errs {
		a.log.Warn("external language file skipped", "err", err)
	}
	localepack.EnsureLocale()
	return langs, nil
}
