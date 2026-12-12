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

	Direction string // overlayDirectionHorizontal (rows) or overlayDirectionVertical (columns)
	Spacing   int    // extra logical px between rows or columns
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
			// the mode selector shows "Mode: name" when the mode changes, not a volume bar
			if d.modes.isModeSlider(event.SliderID) {
				continue
			}
			if d.popupHidden(event.SliderID) {
				continue
			}
			style := d.overlayStyle(d.config.Automations.OverlayPosition)
			if d.config.Automations.OverlayShow == overlayShowAll {
				// every slider shows with its level. the moved slider uses the event value
				values := d.serial.CurrentValues()
				for idx, v := range values {
					// a slider with nothing on it has no row
					if idx == event.SliderID || v < 0 || d.modes.isModeSlider(idx) || d.popupHidden(idx) || len(d.sliderTargets(idx)) == 0 {
						continue
					}
					overlay.Show(idx, d.popupTitle(idx), v, style)
				}
			}
			overlay.Show(event.SliderID, d.popupTitle(event.SliderID), event.PercentValue, style)
		}
	}()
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
	r, g, b := d.config.Appearance.accentRGB()
	a := d.config.Automations
	return overlayStyle{
		Position: position, Theme: d.config.Appearance.Theme, Accent: [3]byte{r, g, b},
		Direction: overlayDirectionOrDefault(a.OverlayDirection), Spacing: clampOverlaySpacing(a.OverlaySpacing),
	}
}

// OverlayPreviewOptions are optional draft settings for one preview (empty = saved setting)
type OverlayPreviewOptions struct {
	Position  string
	Show      string
	Direction string
	Spacing   *int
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
		if shown > 0 {
			return
		}
	}
	d.overlay.Show(-1, "Slider 1 · Preview", 0.65, style)
}
