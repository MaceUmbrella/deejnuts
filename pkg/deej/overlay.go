package deej

import (
	"fmt"
	"strings"
)

// overlayStyle is where the volume popup goes and how it looks
type overlayStyle struct {
	Position string
	Theme    string
	Accent   [3]byte

	Direction string  // overlayDirectionHorizontal (rows) or overlayDirectionVertical (columns)
	Spacing   int     // extra logical px between rows or columns
	Monitor   string  // device name of the screen to use ("" = the screen with the active window)
	Look      string  // a look name or "auto" (the look of the system)
	Percent   string  // overlayPercentAuto (as the look does it), overlayPercentOn or overlayPercentOff
	Size      int     // percent of the normal size (0 = normal)
	Opacity   int     // percent of the look's own opacity (0 = 100)
	Seconds   float64 // how long it stays after the last move (0 = the default)
}

// startVolumeOverlay shows the on-screen overlay whenever a slider moves (volume_overlay)
func (d *Deej) startVolumeOverlay() {
	overlay := newVolumeOverlay(d.logger)
	d.overlay = overlay
	events := d.serial.SubscribeToSliderMoveEvents()

	// hearing protection prompts (pickup.go) show as pinned rows, also when volume_overlay is off
	if d.sessions != nil {
		d.sessions.setLockPrompt(
			func(slider int, title string, text string) {
				overlay.ShowPinned(slider, title, text, d.overlayStyle(d.config.Automations.OverlayPosition))
			},
			func(slider int) { overlay.Remove(slider) },
		)
	}

	go func() {
		defer recoverCrash()
		for event := range events {
			// the burst of readings right after a (re)connect isn't the user moving a slider
			if !d.config.Automations.VolumeOverlay || d.serial.Settling() || d.Paused() {
				continue
			}
			if d.popupHidden(event.SliderID) {
				continue
			}
			style := d.overlayStyle(d.config.Automations.OverlayPosition)
			all := d.config.Automations.OverlayShow == overlayShowAll
			if all {
				// every slider shows, the moved one with the event value (below)
				d.showVolumeRows(style, event.SliderID)
				d.showModeRow(style)
			}
			if d.modes.isModeSlider(event.SliderID) {
				// the mode selector shows the mode and its steps, not a volume bar
				if !all {
					d.showModeRow(style)
				}
				continue
			}
			overlay.Show(event.SliderID, d.popupTitle(event.SliderID), event.PercentValue, style)
		}
	}()
}

// showVolumeRows shows a volume row for each slider that has something on it, except the mode
// selector, hidden sliders and the slider "skip" (-1 = none)
func (d *Deej) showVolumeRows(style overlayStyle, skip int) {
	if d.overlay == nil || d.serial == nil {
		return
	}
	for idx, v := range d.serial.CurrentValues() {
		// a slider with nothing on it has no row
		if idx == skip || v < 0 || d.modes.isModeSlider(idx) || d.popupHidden(idx) || len(d.sliderTargets(idx)) == 0 {
			continue
		}
		d.overlay.Show(idx, d.popupTitle(idx), v, style)
	}
}

// modeRowText is the mode name in the popup: "(locked)" is added when the user locked the mode
func modeRowText(name string, locked bool) string {
	if locked {
		return name + " (locked)"
	}
	return name
}

// modeRowTitle is the title of the mode row: the short name of the mode slider, else "Mode"
func modeRowTitle(opt SliderOption) string {
	return choosePopupTitle(opt, "Mode")
}

// showModeRow shows the mode row (the active mode and its steps) when there is a mode selector
// that is not hidden in the popup. it returns true when it showed the row
func (d *Deej) showModeRow(style overlayStyle) bool {
	if d.overlay == nil || d.modes == nil || d.config == nil || d.config.SliderMapping == nil {
		return false
	}
	idx := d.modes.modeSliderIndex()
	if idx < 0 || d.popupHidden(idx) {
		return false
	}
	modes := d.modes.configModes()
	name, locked := d.modes.State()
	d.overlay.ShowMode(idx, modeRowTitle(d.config.SliderOptions[idx]), modeRowText(name, locked), d.modes.activeZone(modes), 1+len(modes), style)
	return true
}

// popupHidden tells if a slider is set to never show in the volume popup
func (d *Deej) popupHidden(idx int) bool {
	return d.config.SliderOptions[idx].HideInPopup
}

// popupTitle is the text in the volume popup: the short name if the slider has one
func (d *Deej) popupTitle(idx int) string {
	return choosePopupTitle(d.config.SliderOptions[idx], d.sliderTitle(idx))
}

func choosePopupTitle(opt SliderOption, full string) string {
	if opt.ShortName != "" {
		return opt.ShortName
	}
	return full
}

// sliderTitle describes a slider for the overlay, e.g. "Slider 2 · Music" or "Slider 1 · Spotify"
func (d *Deej) sliderTitle(idx int) string {
	targets := d.sliderTargets(idx)
	if hasModeTarget(targets) {
		return "Mode selector"
	}

	names := []string{}
	for _, t := range targets {
		names = append(names, friendlyTargetName(t))
	}

	title := fmt.Sprintf("Slider %d", idx+1)
	if name := d.modes.nameFor(idx); name != "" {
		return name
	}
	if opt, ok := d.config.SliderOptions[idx]; ok && opt.Name != "" {
		// a custom name stands on its own: "Games", "Music"
		return opt.Name
	}
	switch len(names) {
	case 0:
		return title
	case 1:
		return title + " · " + names[0]
	case 2:
		return title + " · " + names[0] + " + " + names[1]
	default:
		return fmt.Sprintf("%s · %s + %d more", title, names[0], len(names)-1)
	}
}

func friendlyTargetName(target string) string {
	lower := strings.ToLower(target)

	if isMicTarget(lower) {
		return "Microphone: " + strings.TrimSpace(target[len(micTargetPrefix):])
	}

	switch lower {
	case masterSessionName:
		return "Master volume"
	case inputSessionName:
		return "Microphone"
	case systemSessionName:
		return "System sounds"
	case specialTargetTransformPrefix + specialTargetCurrentWindow:
		return "Current app"
	case specialTargetTransformPrefix + specialTargetAllUnmapped:
		return "Everything else"
	}

	if strings.HasPrefix(lower, specialTargetTransformPrefix) {
		if name := strings.TrimPrefix(lower, specialTargetTransformPrefix); isCategory(name) {
			return categoryInfo(name).Label
		}
	}

	name := strings.TrimSuffix(strings.TrimSuffix(target, ".exe"), ".EXE")
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}

func (d *Deej) overlayStyle(position string) overlayStyle {
	r, g, b := d.config.Appearance.accentRGB() // follows Windows when the accent is "system"
	a := d.config.Automations
	return overlayStyle{
		Position: position, Theme: d.config.Appearance.Theme, Accent: [3]byte{r, g, b},
		Direction: overlayDirectionOrDefault(a.OverlayDirection), Spacing: clampOverlaySpacing(a.OverlaySpacing),
		Monitor: strings.TrimSpace(a.OverlayMonitor), Look: overlayLookOrDefault(a.OverlayLook),
		Percent: overlayPercentOrDefault(a.OverlayPercent),
		Size:    clampOverlaySize(a.OverlaySize), Opacity: clampOverlayOpacity(a.OverlayOpacity), Seconds: clampOverlaySeconds(a.OverlaySeconds),
	}
}

// OverlayPreviewOptions are optional draft settings for one preview (empty = saved setting)
type OverlayPreviewOptions struct {
	Position  string
	Show      string
	Direction string
	Spacing   *int
	Look      string   // "" = the saved look
	Percent   string   // "" = the saved setting
	Monitor   *string  // nil = the saved setting, "" = the screen with the active window
	Size      *int     // nil = the saved setting
	Opacity   *int     // nil = the saved setting
	Seconds   *float64 // nil = the saved setting
}

// PreviewOverlay shows the volume popup, for the settings window's preview button. the options
// replace the saved settings for this preview only
func (d *Deej) PreviewOverlay(opts OverlayPreviewOptions) {
	if d.overlay == nil {
		return
	}
	a := d.config.Automations
	style := d.overlayStyle(overlayPositionOrDefault(opts.Position))
	if opts.Direction != "" {
		style.Direction = overlayDirectionOrDefault(opts.Direction)
	}
	if opts.Spacing != nil {
		style.Spacing = clampOverlaySpacing(*opts.Spacing)
	}
	if opts.Look != "" {
		style.Look = overlayLookOrDefault(opts.Look)
	}
	if opts.Percent != "" {
		style.Percent = overlayPercentOrDefault(opts.Percent)
	}
	if opts.Size != nil {
		style.Size = clampOverlaySize(*opts.Size)
	}
	if opts.Opacity != nil {
		style.Opacity = clampOverlayOpacity(*opts.Opacity)
	}
	if opts.Seconds != nil {
		style.Seconds = clampOverlaySeconds(*opts.Seconds)
	}
	if opts.Monitor != nil {
		style.Monitor = strings.TrimSpace(*opts.Monitor)
	}
	show := a.OverlayShow
	if opts.Show != "" {
		show = overlayShowOrDefault(opts.Show)
	}

	if show == overlayShowAll {
		samples := []float32{0.65, 0.4, 0.85}
		shown := 0
		for idx := 0; idx < len(samples)+3 && shown < len(samples); idx++ {
			if _, ok := d.config.SliderMapping.get(idx); !ok || d.modes.isModeSlider(idx) || d.popupHidden(idx) {
				continue
			}
			d.overlay.Show(idx, d.popupTitle(idx), samples[shown], style)
			shown++
		}
		if d.showModeRow(style) {
			shown++
		}
		if shown > 0 {
			return
		}
	}
	d.overlay.Show(-1, "Slider 1 · Preview", 0.65, style)
}
