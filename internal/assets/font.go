package assets

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// IconFontFamily is the family name Bootstrap Icons registers under.
const IconFontFamily = "bootstrap-icons"

//go:embed fonts/bootstrap-icons.ttf
var iconFont []byte

// IconFont returns the embedded Bootstrap Icons TTF data.
func IconFont() []byte { return iconFont }

// RegisterIconFont makes the embedded icon font available to text as the
// IconFontFamily family. Call once during app startup, before windows open.
func RegisterIconFont() error {
	return ui.RegisterFont(iconFont, IconFontFamily)
}
