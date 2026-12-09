//go:build linux && cgo

package wlactivation

/*
#cgo pkg-config: wayland-client
#include <stdlib.h>
#include "tracker.h"
*/
import "C"

import (
	"errors"
	"sync"
	"time"
	"unsafe"
)

// dispatchInterval bounds how long input events may pile up on the tracker's private
// queue: the compositor sends pointer motion there too, and nothing else drains it.
const dispatchInterval = 250 * time.Millisecond

// Tracker follows the serials of the user's input events and turns them into
// activation tokens. Create it as soon as the window is shown, so it sees the
// input event that leads to a token request.
type Tracker struct {
	mu      sync.Mutex
	tracker *C.struct_lq_tracker
	stop    chan struct{}
}

// NewTracker binds the seat and the xdg_activation_v1 global on the given wl_display,
// which must stay connected for the lifetime of the Tracker.
func NewTracker(display unsafe.Pointer) (*Tracker, error) {
	if display == nil {
		return nil, errors.New("wlactivation: no Wayland display")
	}

	tracker := C.lq_tracker_new((*C.struct_wl_display)(display))
	if tracker == nil {
		return nil, errors.New("wlactivation: the compositor does not support xdg-activation-v1")
	}

	t := &Tracker{tracker: tracker, stop: make(chan struct{})}
	go t.drain()

	return t, nil
}

func (t *Tracker) drain() {
	ticker := time.NewTicker(dispatchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-t.stop:
			return
		case <-ticker.C:
			t.mu.Lock()
			if t.tracker != nil {
				C.lq_tracker_dispatch(t.tracker)
			}
			t.mu.Unlock()
		}
	}
}

// Token requests an activation token tied to the latest input event and to the given
// wl_surface (pass 0 when there is none). appID, the desktop file ID of the application
// to be activated, is optional.
func (t *Tracker) Token(surface uintptr, appID string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.tracker == nil {
		return "", errors.New("wlactivation: tracker is closed")
	}

	var cAppID *C.char
	if appID != "" {
		cAppID = C.CString(appID)
		defer C.free(unsafe.Pointer(cAppID))
	}

	token := C.lq_tracker_request_token(t.tracker, C.uintptr_t(surface), cAppID)
	if token == nil {
		return "", errors.New("wlactivation: the compositor sent no token")
	}
	defer C.free(unsafe.Pointer(token))

	return C.GoString(token), nil
}

// Close releases the tracker's Wayland objects. Call it while the display is still
// connected; after the display is gone, simply drop the Tracker.
func (t *Tracker) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.tracker == nil {
		return
	}
	close(t.stop)
	C.lq_tracker_destroy(t.tracker)
	t.tracker = nil
}
