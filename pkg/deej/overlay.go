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
			overlay.Show(event.SliderID, d.sliderTitle(event.SliderID), event.PercentValue, d.overlayStyle(d.config.Automations.OverlayPosition))
		}
	}()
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
	return overlayStyle{Position: position, Theme: d.config.Appearance.Theme, Accent: [3]byte{r, g, b}}
}

// PreviewOverlay shows the volume popup at a position, for the settings window's position picker
func (d *Deej) PreviewOverlay(position string) {
	if d.overlay == nil {
		return
	}
	d.overlay.Show(-1, "Slider 1 · Preview", 0.65, d.overlayStyle(overlayPositionOrDefault(position)))
}
