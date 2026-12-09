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

// DESKTOP_STARTUP_ID and XDG_ACTIVATION_TOKEN are deliberately kept: the token is
// issued for the application being launched, and passing it on lets the browser
// raise its window instead of only flashing in the taskbar.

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
