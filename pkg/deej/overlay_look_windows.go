package deej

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
