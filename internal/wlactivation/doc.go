// Package wlactivation requests xdg-activation-v1 tokens from the Wayland compositor,
// so that an application launched on the user's behalf may raise its window.
//
// It is only functional on Linux with cgo; elsewhere NewTracker reports ErrUnsupported.
package wlactivation

import "errors"

// ErrUnsupported is returned by NewTracker where Wayland activation is unavailable.
var ErrUnsupported = errors.New("wlactivation: not supported on this platform")
