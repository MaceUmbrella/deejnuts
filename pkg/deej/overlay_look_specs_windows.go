package deej

import "github.com/lxn/win"

// overlayLook is the spec of one popup look. all sizes are logical (96 dpi) px. one paint path reads
// it, so a look is data only. the table below is static: nothing is made while the popup paints
type overlayLook struct {
	corner                 int32 // size of the round corners (GDI ellipse size: twice the radius, 0 = square)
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
	segments               int32 // the level bar is this many blocks (0 = one continuous bar)
	segGap                 int32 // space between blocks
	showPct                bool  // the look shows the percent by itself (the percent option can change that)
	pctInline              bool  // percent sits at the right end of the bar, not at the top right
	pctPlain               bool  // number only, no "%"
	pctSize, pctWeight     int32
	showIcon               bool
	iconSize               int32
	iconSpan               bool  // the icon is centered at the left of title and bar, not in the bar line
	tile                   bool  // a big centered icon on top, title under it, the bar at the bottom (a square HUD)
	iconTop, iconBox       int32 // tile: the box of the big icon inside a row
	thumb                  int32 // diameter of the round thumb at the end of the fill (0 = none)

	// where the look appears when the position is "auto", and the distance from the screen edges
	// (0 = the default of 32 px at the sides and top, 56 px at the bottom)
	natural                       string
	insetX, insetTop, insetBottom int32

	// themed looks take the colors of the chosen theme (light, dark, midnight) and the accent color.
	// other looks have one palette for light (0) and one for dark (1)
	themed bool
	pal    [2]lookPalette
}

// lookPalette: a fill of lookAccent means the accent color of the user
type lookPalette struct{ background, text, track, fill uintptr }

const lookAccent = ^uintptr(0)

const fontIcon = -1 // font weight value that stands for the icon font in o.font

// fixedPal is one palette for both themes (looks that are always dark)
func fixedPal(p lookPalette) [2]lookPalette { return [2]lookPalette{p, p} }

var overlayLooks = map[string]*overlayLook{
	overlayLookDeej: {
		corner: 14, alpha: 238, minW: 300, padX: 18, padY: 8, rowH: 60,
		titleTop: 8, titleH: 28, titleSize: 14, titleWeight: win.FW_SEMIBOLD,
		barTop: 44, barH: 8, colBarW: 10,
		showPct: true, pctSize: 20, pctWeight: win.FW_BOLD,
		natural: "bottom-center", themed: true,
	},
	// Windows 11 flyout: compact, slim accent track, round thumb, plain number at the right
	overlayLookWindows11: {
		corner: 16, alpha: 240, minW: 320, padX: 16, padY: 6, rowH: 56,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 36, barH: 4, roundBar: true, colBarW: 6,
		showPct: true, pctInline: true, pctPlain: true, pctSize: 14, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 16, thumb: 16,
		natural: "bottom-center", insetBottom: 20,
		pal: [2]lookPalette{
			{rgb(0xf3, 0xf3, 0xf3), rgb(0x1b, 0x1b, 0x1b), rgb(0x8a, 0x8a, 0x8a), lookAccent},
			{rgb(0x2c, 0x2c, 0x2c), rgb(0xff, 0xff, 0xff), rgb(0x9d, 0x9d, 0x9d), lookAccent},
		},
	},
	// Windows 10 OSD: square dark box at the top left, flat white bar, large light number
	overlayLookWindows10: {
		corner: 0, alpha: 236, minW: 300, padX: 16, padY: 8, rowH: 60,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 38, barH: 4, colBarW: 4,
		showPct: true, pctInline: true, pctPlain: true, pctSize: 20, pctWeight: win.FW_LIGHT,
		showIcon: true, iconSize: 20,
		natural: "top-left", insetX: 24, insetTop: 24,
		pal: fixedPal(lookPalette{rgb(0x1f, 0x1f, 0x1f), rgb(0xff, 0xff, 0xff), rgb(0x6e, 0x6e, 0x6e), rgb(0xff, 0xff, 0xff)}),
	},
	// macOS (Sequoia, Tahoe): glass capsule at the top right, thin round bar, no number
	overlayLookMacOS: {
		corner: 60, alpha: 232, minW: 260, padX: 22, padY: 9, rowH: 46,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_SEMIBOLD,
		barTop: 32, barH: 6, roundBar: true, colBarW: 8,
		pctInline: true, pctPlain: true, pctSize: 13, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 16,
		natural: "top-right", insetX: 14, insetTop: 40,
		pal: [2]lookPalette{
			{rgb(0xec, 0xec, 0xec), rgb(0x1d, 0x1d, 0x1f), rgb(0xff, 0xff, 0xff), rgb(0x5a, 0x5a, 0x5e)},
			{rgb(0x2a, 0x2a, 0x2a), rgb(0xf2, 0xf2, 0xf2), rgb(0x4a, 0x4a, 0x4c), rgb(0xe8, 0xe8, 0xe8)},
		},
	},
	// classic macOS HUD: dark square, big speaker, 16 blocks, lower center of the screen
	overlayLookMacClassic: {
		corner: 36, alpha: 218, minW: 200, padX: 22, padY: 25, rowH: 150,
		titleTop: 96, titleH: 20, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 130, barH: 10, colBarW: 8, segments: 16, segGap: 2,
		pctSize: 14, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 88, tile: true, iconTop: 4, iconBox: 88,
		natural: "bottom-center", insetBottom: 110,
		pal: fixedPal(lookPalette{rgb(0x2c, 0x2c, 0x2c), rgb(0xf0, 0xf0, 0xf0), rgb(0x55, 0x55, 0x55), rgb(0xf5, 0xf5, 0xf5)}),
	},
	// GNOME Shell OSD: dark pill at the bottom center, icon at the left, thin white level bar
	overlayLookGnome: {
		corner: 64, alpha: 228, minW: 280, padX: 22, padY: 6, rowH: 52,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 34, barH: 6, roundBar: true, colBarW: 6,
		pctInline: true, pctSize: 13, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 30, iconSpan: true,
		natural: "bottom-center", insetBottom: 72,
		pal: fixedPal(lookPalette{rgb(0x20, 0x20, 0x20), rgb(0xff, 0xff, 0xff), rgb(0x4d, 0x4d, 0x4d), rgb(0xff, 0xff, 0xff)}),
	},
	// KDE Plasma 6 OSD: Breeze box, icon, accent bar and a percent at the right
	overlayLookKDE: {
		corner: 16, alpha: 244, minW: 300, padX: 16, padY: 8, rowH: 52,
		titleTop: 4, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 32, barH: 6, roundBar: true, colBarW: 6,
		showPct: true, pctInline: true, pctSize: 13, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 28, iconSpan: true,
		natural: "bottom-center", insetBottom: 96,
		pal: [2]lookPalette{
			{rgb(0xef, 0xf0, 0xf1), rgb(0x23, 0x26, 0x27), rgb(0xc6, 0xca, 0xcd), lookAccent},
			{rgb(0x23, 0x26, 0x29), rgb(0xef, 0xf0, 0xf1), rgb(0x4d, 0x50, 0x54), lookAccent},
		},
	},
	// Cinnamon OSD: dark rounded box, big icon at the left, bar in the accent color
	overlayLookCinnamon: {
		corner: 24, alpha: 226, minW: 290, padX: 18, padY: 10, rowH: 56,
		titleTop: 6, titleH: 18, titleSize: 12, titleWeight: win.FW_NORMAL,
		barTop: 34, barH: 8, roundBar: true, colBarW: 8,
		pctInline: true, pctPlain: true, pctSize: 13, pctWeight: win.FW_NORMAL,
		showIcon: true, iconSize: 38, iconSpan: true,
		natural: "bottom-center", insetBottom: 64,
		pal: fixedPal(lookPalette{rgb(0x26, 0x26, 0x26), rgb(0xf2, 0xf2, 0xf2), rgb(0x4a, 0x4a, 0x4a), lookAccent}),
	},
	// Steam Gaming Mode: dark blue-gray panel, Steam blue bar
	overlayLookSteam: {
		corner: 24, alpha: 236, minW: 300, padX: 18, padY: 8, rowH: 52,
		titleTop: 4, titleH: 18, titleSize: 12, titleWeight: win.FW_SEMIBOLD,
		barTop: 32, barH: 6, roundBar: true, colBarW: 6,
		pctInline: true, pctPlain: true, pctSize: 13, pctWeight: win.FW_SEMIBOLD,
		showIcon: true, iconSize: 18,
		natural: "bottom-center", insetBottom: 56,
		pal: fixedPal(lookPalette{rgb(0x1a, 0x1d, 0x24), rgb(0xff, 0xff, 0xff), rgb(0x3d, 0x44, 0x50), rgb(0x1a, 0x9f, 0xff)}),
	},
}

// lookSpec returns the spec of a look: "auto" gives the look of the system, an unknown name the deej look
func lookSpec(name string) *overlayLook {
	if l, ok := overlayLooks[resolveLook(name)]; ok {
		return l
	}
	return overlayLooks[overlayLookDeej]
}

// pctShown tells if the popup draws the percent: the percent option can force it on or off
func (l *overlayLook) pctShown(percent string) bool {
	switch percent {
	case overlayPercentOn:
		return true
	case overlayPercentOff:
		return false
	}
	return l.showPct
}

// position is the place to use: the look's own place for "auto"
func (l *overlayLook) position(chosen string) string {
	if chosen == overlayPositionAuto || chosen == "" {
		return l.natural
	}
	return chosen
}
