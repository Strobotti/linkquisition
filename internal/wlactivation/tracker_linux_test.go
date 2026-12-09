//go:build linux && cgo

package wlactivation

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTracker_RejectsMissingDisplay(t *testing.T) {
	tracker, err := NewTracker(nil)

	require.Error(t, err)
	require.Nil(t, tracker)
}

// TestTracker_RequestsTokenFromCompositor runs against the session's compositor and is
// skipped without one. Without a surface or input serial the compositor may refuse to
// grant activation, but it must still answer with a token string.
func TestTracker_RequestsTokenFromCompositor(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no Wayland compositor")
	}
	display, disconnect := connectTestDisplay()
	if display == nil {
		t.Skip("cannot connect to the Wayland compositor")
	}
	defer disconnect()

	tracker, err := NewTracker(display)
	if err != nil {
		t.Skipf("compositor without xdg-activation-v1: %v", err)
	}

	token, err := tracker.Token(0, "org.example.Test")
	require.NoError(t, err)
	assert.NotEmpty(t, token)

	tracker.Close()
	tracker.Close() // closing twice is harmless

	_, err = tracker.Token(0, "")
	assert.Error(t, err, "a closed tracker must not request tokens")
}
