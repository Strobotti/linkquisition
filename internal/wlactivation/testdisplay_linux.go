//go:build linux && cgo

package wlactivation

/*
#cgo pkg-config: wayland-client
#include <wayland-client.h>
*/
import "C"

import "unsafe"

// connectTestDisplay opens a separate connection to the session's compositor for the
// tests (cgo cannot be used in _test.go files). It returns nil without a compositor.
func connectTestDisplay() (display unsafe.Pointer, disconnect func()) {
	connection := C.wl_display_connect(nil)
	if connection == nil {
		return nil, func() {}
	}

	return unsafe.Pointer(connection), func() { C.wl_display_disconnect(connection) }
}
