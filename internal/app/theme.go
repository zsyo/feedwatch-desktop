package app

import (
	"github.com/egoist/mygo"

	"feedwatch/internal/config"
)

// ApplyTheme maps the app's three-way theme setting to mygo's theme source.
// "auto" follows the operating system; light and dark force an appearance.
func ApplyTheme(t config.Theme) {
	switch t {
	case config.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	case config.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
