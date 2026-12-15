package uiapp

import "github.com/egoist/mygo/ui"

const iconSVGOpen = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">`

var iconBodies = map[string]string{
	"sidebar":      `<rect x="1.75" y="2.25" width="12.5" height="11.5" rx="2.25"/><path d="M5.75 2.25v11.5"/>`,
	"right":        `<path d="M6 3.5L10.5 8 6 12.5"/>`,
	"down":         `<path d="M3.5 6L8 10.5 12.5 6"/>`,
	"chevron-up":   `<path d="M3.5 10L8 5.5 12.5 10"/>`,
	"chevron-down": `<path d="M3.5 6L8 10.5 12.5 6"/>`,
	"folder":       `<path d="M2 4.75A1.5 1.5 0 0 1 3.5 3.25h2.4l1.35 1.6h5.25A1.5 1.5 0 0 1 14 6.35v5.4a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.75z"/>`,
	"doc":          `<path d="M4 2h5.2L12.5 5.3V14H4z"/><path d="M9.2 2v3.3h3.3M6 8h4.5M6 10.8h4.5"/>`,
	"split":        `<rect x="1.75" y="2.25" width="12.5" height="11.5" rx="2.25"/><path d="M8 2.25v11.5"/>`,
	"source":       `<path d="M5.25 3.25L1.75 8l3.5 4.75M10.75 3.25L14.25 8l-3.5 4.75M9.25 2.75L6.75 13.25"/>`,
	"plus":         `<path d="M8 3.25v9.5M3.25 8h9.5"/>`,
	"close":        `<path d="M4 4l8 8M12 4l-8 8"/>`,
	"sun":          `<circle cx="8" cy="8" r="2.75"/><path d="M8 1.75v1.25M8 13v1.25M1.75 8H3M13 8h1.25M3.6 3.6l.9.9M11.5 11.5l.9.9M12.4 3.6l-.9.9M4.5 11.5l-.9.9"/>`,
	"moon":         `<path d="M13 9.5A5.5 5.5 0 0 1 6.5 3 5.5 5.5 0 1 0 13 9.5z"/>`,
	"search":       `<circle cx="7" cy="7" r="4.25"/><path d="M10.2 10.2L14 14"/>`,
	"command":      `<path d="M10 4v8a2 2 0 1 0 2-2H4a2 2 0 1 0 2 2V4a2 2 0 1 0-2 2h8a2 2 0 1 0-2-2"/>`,
	"heading":      `<path d="M4.25 3.25v9.5M11.75 3.25v9.5M4.25 8h7.5M2.75 3.25h3M10.25 3.25h3M2.75 12.75h3M10.25 12.75h3"/>`,
	"sliders":      `<path d="M2 4h2.5M7.5 4h6.5M2 8h7.5M12.5 8h1.5M2 12h1M5 12h9"/><circle cx="6" cy="4" r="1.5"/><circle cx="11" cy="8" r="1.5"/><circle cx="4" cy="12" r="1.5"/>`,
	"check":        `<path d="M3 8.5l3.15 3.15L13 4.8"/>`,
	"trash":        `<path d="M3 4.5h10M6 4.5V3h4v1.5M4.5 4.5l.55 8h5.9l.55-8M6.5 7v3.5M9.5 7v3.5"/>`,
	"copy":         `<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5"/>`,
	"external":     `<path d="M6.75 3H4.25A1.75 1.75 0 0 0 2.5 4.75v7A1.75 1.75 0 0 0 4.25 13.5h7a1.75 1.75 0 0 0 1.75-1.75V9.25M9.5 2.5h4V6.5M13.5 2.5L7.5 8.5"/>`,
	"file-plus":    `<path d="M4 2h5.2L12.5 5.3V14H4z"/><path d="M9.2 2v3.3h3.3M8 8v4M6 10h4"/>`,
	"folder-plus":  `<path d="M2 4.75A1.5 1.5 0 0 1 3.5 3.25h2.4l1.35 1.6h5.25A1.5 1.5 0 0 1 14 6.35v5.4a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.75z"/><path d="M8 7v3.5M6.25 8.75h3.5"/>`,
	"edit":         `<path d="M3 13l.7-3.2L10.8 2.7a1.4 1.4 0 0 1 2 2L5.7 11.8 3 13z"/><path d="M9.8 3.7l2.5 2.5"/>`,
	"keyboard":     `<rect x="1.75" y="3.5" width="12.5" height="9" rx="2"/><path d="M4.2 6.5h.6M7.7 6.5h.6M11.2 6.5h.6M4.2 9.25h.6M11.2 9.25h.6M7 9.25h2"/>`,
	"image":        `<rect x="2" y="2.5" width="12" height="11" rx="2"/><circle cx="5.5" cy="6" r="1.25"/><path d="M2.5 11l3-3 2.2 2.2 1.8-1.8 4 4"/>`,
	"typography":   `<path d="M2.5 3.75h5.75M5.375 3.75v8.5M9.25 7.75c1.6-.45 3.75-.1 3.75 1.35v2.9M13 9.55c-1.2-.4-3.4-.15-3.4 1.2 0 1.35 2.6 1.6 3.4.25"/>`,
	"palette":      `<path d="M8 2.2a5.8 5.8 0 1 0 0 11.6c1 0 1.6-.6 1.6-1.4 0-.6-.3-1-.3-1.5 0-.8.6-1.3 1.5-1.3h1.1c1.1 0 1.9-.8 1.9-2C13.8 4.4 11.3 2.2 8 2.2z"/><circle cx="5.2" cy="6.2" r=".7"/><circle cx="8" cy="4.8" r=".7"/><circle cx="10.9" cy="6.2" r=".7"/><circle cx="5.5" cy="9.3" r=".7"/>`,
}

var (
	iconSidebar      = path(iconBodies["sidebar"])
	iconRight        = path(iconBodies["right"])
	iconDown         = path(iconBodies["down"])
	iconChevronUp    = path(iconBodies["chevron-up"])
	iconChevronDown  = path(iconBodies["chevron-down"])
	iconChevronRight = iconRight
	iconFolder       = path(iconBodies["folder"])
	iconDoc          = path(iconBodies["doc"])
	iconSplit        = path(iconBodies["split"])
	iconSource       = path(iconBodies["source"])
	iconPlus         = path(iconBodies["plus"])
	iconClose        = path(iconBodies["close"])
	iconSun          = path(iconBodies["sun"])
	iconMoon         = path(iconBodies["moon"])
	iconSearch       = path(iconBodies["search"])
	iconCommand      = path(iconBodies["command"])
	iconHeading      = path(iconBodies["heading"])
	iconSliders      = path(iconBodies["sliders"])
	iconCheck        = path(iconBodies["check"])
	iconTrash        = path(iconBodies["trash"])
	iconCopy         = path(iconBodies["copy"])
	iconExternal     = path(iconBodies["external"])
	iconFilePlus     = path(iconBodies["file-plus"])
	iconFolderPlus   = path(iconBodies["folder-plus"])
	iconEdit         = path(iconBodies["edit"])
	iconKeyboard     = path(iconBodies["keyboard"])
	iconImage        = path(iconBodies["image"])
	iconTypography   = path(iconBodies["typography"])
	iconPalette      = path(iconBodies["palette"])
)

func iconMarkup(name string) string {
	return iconSVGOpen + iconBodies[name] + `</svg>`
}

func path(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(iconSVGOpen + body + `</svg>`))
}
