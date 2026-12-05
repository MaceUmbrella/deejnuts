package deej

import (
	"fmt"
	"strings"
)

// startVolumeOverlay shows the on-screen overlay whenever a slider moves (volume_overlay)
func (d *Deej) startVolumeOverlay() {
	overlay := newVolumeOverlay(d.logger)
	events := d.serial.SubscribeToSliderMoveEvents()

	go func() {
		for event := range events {
			// the burst of readings right after a (re)connect isn't the user moving a slider
			if !d.config.Automations.VolumeOverlay || d.serial.Settling() {
				continue
			}
			overlay.Show(d.sliderTitle(event.SliderID), event.PercentValue)
		}
	}()
}

// sliderTitle describes a slider for the overlay, e.g. "Slider 2 · Music" or "Slider 1 · Spotify"
func (d *Deej) sliderTitle(idx int) string {
	targets, _ := d.config.SliderMapping.get(idx)

	names := []string{}
	for _, t := range targets {
		names = append(names, friendlyTargetName(t))
	}

	title := fmt.Sprintf("Slider %d", idx+1)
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
