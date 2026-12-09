//go:build !linux || (x11 && !wayland)

package main

import (
	"log/slog"

	"fyne.io/fyne/v2"

	"github.com/strobotti/linkquisition"
)

// enableWaylandActivation does nothing without Wayland support.
func enableWaylandActivation(_ fyne.Window, _ linkquisition.BrowserService, _ *slog.Logger) bool {
	return false
}
