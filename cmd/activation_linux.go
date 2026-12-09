//go:build linux && (wayland || !x11)

package main

import (
	"log/slog"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/strobotti/linkquisition"
	"github.com/strobotti/linkquisition/internal/wlactivation"
)

// activationTokenSourceSetter is implemented by browser services that can hand a fresh
// activation token to the browser they launch.
type activationTokenSourceSetter interface {
	SetActivationTokenSource(source func() string)
}

// enableWaylandActivation lets a browser launched from w (after a click or key press in
// it) raise its window. Wayland compositors such as KWin only allow that with an
// activation token tied to the user's latest input; the token Linkquisition was started
// with is no longer accepted once the user has interacted with w.
//
// Call it on the main goroutine after w.Show() and before the app runs. The tracker is
// released when w closes, which fyne does for every window before it terminates GLFW.
// It reports whether launched browsers get tokens; if so, quit with
// quitAfterBrowserLaunch(..., true) so the browser can use its token.
func enableWaylandActivation(w fyne.Window, service linkquisition.BrowserService, logger *slog.Logger) bool {
	setter, ok := service.(activationTokenSourceSetter)
	if !ok {
		return false
	}
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return false
	}

	surface := waylandSurface(native)
	if surface == 0 {
		logger.Debug("not on Wayland; activation tokens are not requested")
		return false
	}

	tracker, err := wlactivation.NewTracker(unsafe.Pointer(glfw.GetWaylandDisplay()))
	if err != nil {
		logger.Debug("Wayland activation is unavailable", "error", err)
		return false
	}

	setter.SetActivationTokenSource(func() string {
		token, err := tracker.Token(surface, "")
		if err != nil {
			logger.Warn("failed to get a Wayland activation token", "error", err)
			return ""
		}
		logger.Debug("got a Wayland activation token for the browser")

		return token
	})
	w.SetOnClosed(func() {
		setter.SetActivationTokenSource(nil)
		tracker.Close()
	})

	logger.Debug("Wayland activation tokens enabled")

	return true
}

// waylandSurface returns the window's wl_surface, or 0 when the window is not a
// Wayland window (or not created yet). Call it on the main goroutine.
func waylandSurface(native driver.NativeWindow) uintptr {
	var surface uintptr
	native.RunNative(func(context any) {
		if wayland, ok := context.(driver.WaylandWindowContext); ok {
			surface = wayland.WaylandSurface
		}
	})

	return surface
}
