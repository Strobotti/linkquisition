package launchenv

import (
	"slices"
	"strings"
)

var launcherPrivateEnv = []string{
	// Cross-platform
	"ELECTRON_RUN_AS_NODE",
	"ELECTRON_FORCE_IS_PACKAGED",
	// Only relevant for linux
	"CHROME_DESKTOP",
	"CHROME_WRAPPER",
	"CHROME_VERSION_EXTRA",
	"GIO_LAUNCHED_DESKTOP_FILE",
}

// Activation tokens are kept: they are issued for the application that is being
// launched, and passing them on lets the browser raise its window (Wayland:
// XDG_ACTIVATION_TOKEN; X11 startup notification: DESKTOP_STARTUP_ID).
const (
	envActivationToken = "XDG_ACTIVATION_TOKEN"
	envStartupID       = "DESKTOP_STARTUP_ID"
)

// WithActivationToken returns a copy of the passed environment in which the
// activation token handed to a launched application is set to token, replacing
// any inherited one. An empty token returns the environment unchanged.
func WithActivationToken(environ []string, token string) []string {
	if token == "" {
		return environ
	}

	result := slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return key == envActivationToken || key == envStartupID
	})

	return append(result, envActivationToken+"="+token, envStartupID+"="+token)
}

// Returns a copy of the passed environment stripping some special values that
// were inherited from linkquisition's own caller.
//
// This is done to prevent an edge case where clicking a link in one electron
// app can cause the one the link should be opened in to retain instance
// specific env variables.
func SanitizeEnviron(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return slices.ContainsFunc(launcherPrivateEnv, func(uppercaseKey string) bool {
			return strings.EqualFold(key, uppercaseKey)
		})
	})
}
