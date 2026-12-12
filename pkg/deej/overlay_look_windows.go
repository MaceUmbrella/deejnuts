package deej

import "github.com/lxn/win"

// overlayLook is the spec of one popup look. all sizes are logical (96 dpi) px. one paint path reads
// it, so a look is data only. the table below is static: nothing is made while the popup paints
type overlayLook struct {
	corner                 int32 // size of the round corners (GDI ellipse size: twice the radius)
	alpha                  byte  // window opacity
	minW                   int32 // least width in rows mode
	padX                   int32 // space left and right of the content
	padY                   int32 // space above the first row (and under the last)
	rowH                   int32 // height of one row
	titleTop, titleH       int32 // title box inside a row
	titleSize, titleWeight int32
	barTop, barH           int32 // level bar inside a row
	roundBar               bool  // bars have round ends
	colBarW                int32 // width of the level bar in columns mode
	showPct                bool
	pctInline              bool // percent sits at the right end of the bar, not at the top right
	pctSize, pctWeight     int32
	showIcon               bool
	iconSize               int32
	thumb                  int32 // diameter of the round thumb at the end of the fill (0 = none)

	// themed looks take the colors of the chosen theme (light, dark, midnight) and the accent color.
	// other looks have one palette for light (0) and one for dark (1)
	themed bool
	pal    [2]lookPalette
}

// lookPalette: a fill of lookAccent means the accent color of the user
type lookPalette struct{ background, text, track, fill uintptr }

const lookAccent = ^uintptr(0)

const fontIcon = -1 // font weight value that stands for the icon font in o.font

var overlayLooks = map[string]*overlayLook{
	overlayLookDeej: {
		corner: 14, alpha: 238, minW: 300, padX: 18, padY: 8, rowH: 60,
		titleTop: 8, titleH: 28, titleSize: 14, titleWeight: win.FW_SEMIBOLD,
		barTop: 44, barH: 8, colBarW: 10,
		showPct: true, pctSize: 20, pctWeight: win.FW_BOLD,
		themed: true,
	},
	// like the macOS volume HUD: light frosted card, thick round bar, no percent
	overlayLookMac: {
		corner: 36, alpha: 235, minW: 280, padX: 20, padY: 8, rowH: 56,
		titleTop: 8, titleH: 20, titleSize: 13, titleWeight: win.FW_SEMIBOLD,
		barTop: 37, barH: 6, roundBar: true, colBarW: 8,
		showIcon: true, iconSize: 14,
		pal: [2]lookPalette{
			{rgb(0xec, 0xec, 0xec), rgb(0x1d, 0x1d, 0x1f), rgb(0xff, 0xff, 0xff), rgb(0x5a, 0x5a, 0x5e)},
			{rgb(0x2a, 0x2a, 0x2a), rgb(0xf2, 0xf2, 0xf2), rgb(0x4a, 0x4a, 0x4c), rgb(0xe8, 0xe8, 0xe8)},
		},
	},
	// like the Windows 11 volume flyout: compact, slim track in the accent color, round thumb
	overlayLookWindows: {
		corner: 16, alpha: 240, minW: 300, padX: 16, padY: 6, rowH: 56,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 36, barH: 4, roundBar: true, colBarW: 6,
		showPct: true, pctInline: true, pctSize: 14, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 16, thumb: 16,
		pal: [2]lookPalette{
			{rgb(0xf3, 0xf3, 0xf3), rgb(0x1b, 0x1b, 0x1b), rgb(0x8a, 0x8a, 0x8a), lookAccent},
			{rgb(0x2c, 0x2c, 0x2c), rgb(0xff, 0xff, 0xff), rgb(0x9d, 0x9d, 0x9d), lookAccent},
		},
	},
	// like the GNOME Shell OSD: dark translucent card, thin light bar, no percent
	overlayLookLinux: {
		corner: 24, alpha: 220, minW: 260, padX: 18, padY: 6, rowH: 52,
		titleTop: 4, titleH: 20, titleSize: 13, titleWeight: win.FW_NORMAL,
		barTop: 34, barH: 4, roundBar: true, colBarW: 6,
		showIcon: true, iconSize: 14,
		pal: [2]lookPalette{
			{rgb(0x1e, 0x1e, 0x1e), rgb(0xf2, 0xf2, 0xf2), rgb(0x45, 0x45, 0x45), rgb(0xe0, 0xe0, 0xe0)},
			{rgb(0x1e, 0x1e, 0x1e), rgb(0xf2, 0xf2, 0xf2), rgb(0x45, 0x45, 0x45), rgb(0xe0, 0xe0, 0xe0)},
		},
	},
}

// lookSpec returns the spec of a look (the deej look for an unknown name)
func lookSpec(name string) *overlayLook {
	if l, ok := overlayLooks[name]; ok {
		return l
	}
	return overlayLooks[overlayLookDeej]
}

// speakerGlyph picks the icon font glyph for a level: Mute at 0, then one to three bars
func speakerGlyph(v float32) string {
	switch {
	case v <= 0:
		return ""
	case v < 0.34:
		return ""
	case v < 0.67:
		return ""
	}
	return ""
}

// resolveTheme turns "system" into light or dark. midnight counts as dark
func resolveTheme(theme string) string {
	if theme == "system" || theme == "" {
		if windowsUsesLightTheme() {
			return "light"
		}
		return "dark"
	}
	return theme
}

func (s overlayStyle) colors() overlayColors {
	l := lookSpec(s.Look)
	accent := rgb(s.Accent[0], s.Accent[1], s.Accent[2])
	theme := resolveTheme(s.Theme)

	if !l.themed {
		p := l.pal[1]
		if theme == "light" {
			p = l.pal[0]
		}
		if p.fill == lookAccent {
			p.fill = accent
		}
		return overlayColors{background: p.background, text: p.text, track: p.track, fill: p.fill}
	}

	switch theme {
	case "light":
		return overlayColors{background: rgb(0xff, 0xff, 0xff), text: rgb(0x1b, 0x1d, 0x22), track: rgb(0xe2, 0xe5, 0xea), fill: accent}
	case "midnight":
		return overlayColors{background: rgb(0x05, 0x06, 0x0a), text: rgb(0xe8, 0xea, 0xef), track: rgb(0x1f, 0x23, 0x2c), fill: accent}
	default:
		return overlayColors{background: rgb(0x1e, 0x21, 0x28), text: rgb(0xe8, 0xea, 0xef), track: rgb(0x3a, 0x3f, 0x4b), fill: accent}
	}
}
