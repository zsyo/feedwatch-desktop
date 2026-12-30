package ui

import "github.com/egoist/mygo/ui"

// svg builds a 24x24 line icon that inherits the surrounding text color.
func svg(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`,
	))
}

var (
	// Window controls.
	svgWinMinimize = svg(`<path d="M5 12h14"/>`)
	svgWinMaximize = svg(`<rect x="5" y="5" width="14" height="14" rx="2"/>`)
	svgWinRestore  = svg(`<rect x="4" y="8" width="12" height="12" rx="2"/><path d="M8 8V5.5A1.5 1.5 0 0 1 9.5 4h9A1.5 1.5 0 0 1 20 5.5v9a1.5 1.5 0 0 1-1.5 1.5H16"/>`)
	svgWinClose    = svg(`<path d="M6 6l12 12M18 6 6 18"/>`)

	// Brand and navigation.
	svgBrand     = svg(`<path d="M4 11a9 9 0 0 1 9 9"/><path d="M4 5a15 15 0 0 1 15 15"/><circle cx="5.5" cy="18.5" r="1.5" fill="currentColor" stroke="none"/>`)
	svgSubs      = svg(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M9 9v11"/>`)
	svgCatalog   = svg(`<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2 5-5 2 2-5 5-2Z"/>`)
	svgSettings  = svg(`<path d="M4 7h9m4 0h3M4 17h3m4 0h9"/><circle cx="14.5" cy="7" r="2.5"/><circle cx="9.5" cy="17" r="2.5"/>`)
	svgBell      = svg(`<path d="M18 8a6 6 0 0 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M10 20a2 2 0 0 0 4 0"/>`)

	// Actions and status.
	svgRefresh   = svg(`<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>`)
	svgPlus      = svg(`<path d="M12 5v14M5 12h14"/>`)
	svgSearch    = svg(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	svgSort      = svg(`<path d="M7 4v16m0 0-3-3m3 3 3-3M17 20V4m0 0-3 3m3-3 3 3"/>`)
	svgEdit      = svg(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4 11.5-11.5Z"/>`)
	svgTrash     = svg(`<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>`)
	svgRss       = svg(`<path d="M4 11a9 9 0 0 1 9 9"/><path d="M4 5a15 15 0 0 1 15 15"/><circle cx="5.5" cy="18.5" r="1.5" fill="currentColor" stroke="none"/>`)
	svgGithub    = svg(`<path d="M9 19c-4 1.2-4-2-6-2.5m12 5v-3.4a3 3 0 0 0-.8-2.3c2.7-.3 5.5-1.3 5.5-5.9A4.7 4.7 0 0 0 18.5 5a4.4 4.4 0 0 0-.1-3.2s-1.3-.4-4.2 1.6a14.5 14.5 0 0 0-7.4 0C4 .4 2.7.8 2.7.8A4.4 4.4 0 0 0 2.6 5a4.7 4.7 0 0 0-1.2 3.4c0 4.6 2.8 5.6 5.5 5.9A3 3 0 0 0 6 18.5V22"/>`)
	svgExternal  = svg(`<path d="M14 4h6v6M20 4l-9 9"/><path d="M19 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5"/>`)
	svgCheck     = svg(`<path d="m5 13 4 4L19 7"/>`)
	svgInfo      = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>`)
	svgFilter    = svg(`<path d="M4 6h16M7 12h10M10 18h4"/>`)
	svgClock     = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>`)
)
