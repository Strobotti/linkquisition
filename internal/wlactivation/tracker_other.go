//go:build !linux || !cgo

package wlactivation

import "unsafe"

// Tracker is unavailable on this platform.
type Tracker struct{}

// NewTracker always fails on this platform.
func NewTracker(_ unsafe.Pointer) (*Tracker, error) {
	return nil, ErrUnsupported
}

// Token always fails on this platform.
func (t *Tracker) Token(_ uintptr, _ string) (string, error) {
	return "", ErrUnsupported
}

// Close does nothing on this platform.
func (t *Tracker) Close() {}
