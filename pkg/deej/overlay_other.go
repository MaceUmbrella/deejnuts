//go:build !windows

package deej

import "go.uber.org/zap"

// the on-screen volume overlay is windows-only for now
type volumeOverlay struct{}

func newVolumeOverlay(logger *zap.SugaredLogger) *volumeOverlay { return &volumeOverlay{} }

// Show does nothing on linux
func (o *volumeOverlay) Show(idx int, title string, value float32, style overlayStyle) {}

// ShowPinned does nothing on linux (the lock is only logged)
func (o *volumeOverlay) ShowPinned(idx int, title string, text string, style overlayStyle) {}

// Remove does nothing on linux
func (o *volumeOverlay) Remove(idx int) {}

// ShowMode does nothing on linux
func (o *volumeOverlay) ShowMode(idx int, title, modeName string, step, steps int, style overlayStyle) {
}
