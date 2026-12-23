//go:build darwin

package darwin

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"howett.net/plist"

	"github.com/strobotti/linkquisition"
	"github.com/strobotti/linkquisition/internal/browserprofiles"
)

func TestPrivateArgumentForKnownBrowserFamilies(t *testing.T) {
	for _, test := range []struct {
		browser string
		want    string
		ok      bool
	}{
		{browser: "Google Chrome", want: "--incognito", ok: true},
		{browser: "Firefox", want: "-private-window", ok: true},
		{browser: "Safari", ok: false},
	} {
		t.Run(test.browser, func(t *testing.T) {
			got, ok := browserprofiles.PrivateArgument(test.browser)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestGetExecutableNameFromApp(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "Example.app")
	require.NoError(t, os.MkdirAll(filepath.Join(appPath, "Contents"), 0700))
	writePlist(t, filepath.Join(appPath, "Contents", "Info.plist"), map[string]interface{}{
		"CFBundleExecutable": "ExampleBrowser",
	})

	name, err := getExecutableNameFromApp(appPath)

	require.NoError(t, err)
	assert.Equal(t, "ExampleBrowser", name)
}

func TestParseBrowserPlist_HTTPHandler(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier":  "com.example.browser",
		"CFBundleDisplayName": "Example Browser",
		"CFBundleName":        "ExampleBrowser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"https", "http"},
			},
		},
	}

	writePlist(t, plistPath, data)

	bundleID, name, isHTTPHandler := parseBrowserPlist(plistPath, "Example.app")

	assert.True(t, isHTTPHandler)
	assert.Equal(t, "com.example.browser", bundleID)
	assert.Equal(t, "Example Browser", name)
}

func TestParseBrowserPlist_FallsBackToBundleName(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.browser",
		"CFBundleName":       "MyBrowser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"HTTP"},
			},
		},
	}

	writePlist(t, plistPath, data)

	bundleID, name, isHTTPHandler := parseBrowserPlist(plistPath, "Something.app")

	assert.True(t, isHTTPHandler)
	assert.Equal(t, "com.example.browser", bundleID)
	assert.Equal(t, "MyBrowser", name)
}

func TestParseBrowserPlist_FallsBackToAppDirName(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.browser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"https"},
			},
		},
	}

	writePlist(t, plistPath, data)

	_, name, isHTTPHandler := parseBrowserPlist(plistPath, "FancyBrowser.app")

	assert.True(t, isHTTPHandler)
	assert.Equal(t, "FancyBrowser", name)
}

func TestParseBrowserPlist_NotHTTPHandler(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.editor",
		"CFBundleName":       "TextEditor",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"myapp", "custom-scheme"},
			},
		},
	}

	writePlist(t, plistPath, data)

	_, _, isHTTPHandler := parseBrowserPlist(plistPath, "TextEditor.app")

	assert.False(t, isHTTPHandler)
}

func TestParseBrowserPlist_NoURLTypes(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.app",
		"CFBundleName":       "SomeApp",
	}

	writePlist(t, plistPath, data)

	_, _, isHTTPHandler := parseBrowserPlist(plistPath, "SomeApp.app")

	assert.False(t, isHTTPHandler)
}

func TestParseBrowserPlist_MissingFile(t *testing.T) {
	_, _, isHTTPHandler := parseBrowserPlist("/nonexistent/path/Info.plist", "Missing.app")

	assert.False(t, isHTTPHandler)
}

func TestParseBrowserPlist_InvalidPlist(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	err := os.WriteFile(plistPath, []byte("not a valid plist"), 0600)
	require.NoError(t, err)

	_, _, isHTTPHandler := parseBrowserPlist(plistPath, "Bad.app")

	assert.False(t, isHTTPHandler)
}

func TestGetIconPathFromApp_ValidIcon(t *testing.T) {
	appPath := t.TempDir()

	// Create the expected directory structure
	resourcesDir := filepath.Join(appPath, "Contents", "Resources")
	require.NoError(t, os.MkdirAll(resourcesDir, 0755))

	// Create an Info.plist with CFBundleIconFile
	plistPath := filepath.Join(appPath, "Contents", "Info.plist")
	data := map[string]interface{}{
		"CFBundleIconFile": "AppIcon",
	}
	writePlist(t, plistPath, data)

	result := getIconPathFromApp(appPath)

	assert.Equal(t, filepath.Join(appPath, "Contents", "Resources", "AppIcon.icns"), result)
}

func TestGetIconPathFromApp_IconWithExtension(t *testing.T) {
	appPath := t.TempDir()

	require.NoError(t, os.MkdirAll(filepath.Join(appPath, "Contents", "Resources"), 0755))

	plistPath := filepath.Join(appPath, "Contents", "Info.plist")
	data := map[string]interface{}{
		"CFBundleIconFile": "AppIcon.icns",
	}
	writePlist(t, plistPath, data)

	result := getIconPathFromApp(appPath)

	assert.Equal(t, filepath.Join(appPath, "Contents", "Resources", "AppIcon.icns"), result)
}

func TestGetIconPathFromApp_NoIconField(t *testing.T) {
	appPath := t.TempDir()

	require.NoError(t, os.MkdirAll(filepath.Join(appPath, "Contents"), 0755))

	plistPath := filepath.Join(appPath, "Contents", "Info.plist")
	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.noicon",
	}
	writePlist(t, plistPath, data)

	result := getIconPathFromApp(appPath)

	assert.Empty(t, result)
}

func TestGetIconPathFromApp_MissingPlist(t *testing.T) {
	appPath := t.TempDir()

	result := getIconPathFromApp(appPath)

	assert.Empty(t, result)
}

func TestBundleIDToName_KnownBrowsers(t *testing.T) {
	tests := []struct {
		bundleID string
		expected string
	}{
		{"com.apple.Safari", "Safari"},
		{"com.google.Chrome", "Google Chrome"},
		{"org.mozilla.firefox", "Firefox"},
		{"com.microsoft.edgemac", "Microsoft Edge"},
		{"com.brave.Browser", "Brave Browser"},
		{"com.operasoftware.Opera", "Opera"},
		{"com.vivaldi.Vivaldi", "Vivaldi"},
		{"company.thebrowser.Browser", "Arc"},
	}

	for _, tt := range tests {
		t.Run(tt.bundleID, func(t *testing.T) {
			name := bundleIDToName(tt.bundleID)
			assert.Equal(t, tt.expected, name)
		})
	}
}

func TestBundleIDToName_UnknownFallsBackToLastPart(t *testing.T) {
	// For an unknown bundle ID where mdfind won't find anything,
	// it should fall back to the last part of the bundle ID
	name := bundleIDToName("com.unknown.SuperBrowser")

	assert.Equal(t, "SuperBrowser", name)
}

func TestGetHTTPHandlers_ScansAppDirectories(t *testing.T) {
	// Create a fake app directory structure
	appDir := t.TempDir()
	appPath := filepath.Join(appDir, "TestBrowser.app", "Contents")
	require.NoError(t, os.MkdirAll(appPath, 0755))

	plistPath := filepath.Join(appPath, "Info.plist")
	data := map[string]interface{}{
		"CFBundleIdentifier":  "com.test.browser",
		"CFBundleDisplayName": "Test Browser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"https", "http"},
			},
		},
	}
	writePlist(t, plistPath, data)

	// Also create a non-browser app
	nonBrowserPath := filepath.Join(appDir, "TextEditor.app", "Contents")
	require.NoError(t, os.MkdirAll(nonBrowserPath, 0755))

	nonBrowserPlist := filepath.Join(nonBrowserPath, "Info.plist")
	nonBrowserData := map[string]interface{}{
		"CFBundleIdentifier": "com.test.editor",
		"CFBundleName":       "Text Editor",
	}
	writePlist(t, nonBrowserPlist, nonBrowserData)

	entries := scanHTTPHandlers([]string{filepath.Join(appDir, "missing"), appDir})

	require.Len(t, entries, 1)
	assert.Equal(t, "com.test.browser", entries[0].BundleID)
	assert.Equal(t, "Test Browser", entries[0].Name)
	assert.Equal(t, filepath.Join(appDir, "TestBrowser.app"), entries[0].Path)
}

func TestGetAvailableBrowsers_NoDuplicates(t *testing.T) {
	svc := &BrowserService{}
	browsers, err := svc.GetAvailableBrowsers()
	require.NoError(t, err)

	seen := make(map[string]bool)
	for _, b := range browsers {
		key := b.Command + "\x00" + b.ProfilePath
		if seen[key] {
			t.Errorf("duplicate browser target found: %s (%s)", b.Command, b.Name)
		}
		seen[key] = true
	}
}

func TestGetAvailableBrowsers_ExcludesLinkquisition(t *testing.T) {
	svc := &BrowserService{}
	browsers, err := svc.GetAvailableBrowsers()
	require.NoError(t, err)

	for _, b := range browsers {
		if strings.Contains(strings.ToLower(b.Command), "linkquisition") {
			t.Errorf("linkquisition should be excluded from browser list but found: %s", b.Command)
		}
	}
}

func TestGetAvailableBrowsers_ReturnsNonEmptyList(t *testing.T) {
	// On any macOS system, at least Safari should be available
	svc := &BrowserService{}
	browsers, err := svc.GetAvailableBrowsers()
	require.NoError(t, err)
	assert.NotEmpty(t, browsers, "expected at least one browser on macOS")
}

func TestGetAvailableBrowsers_FindsSafari(t *testing.T) {
	// Safari.app is a system app that os.ReadDir reports as a non-directory
	// (firmlinked). Verify the scanner still detects it.
	if _, err := os.Stat("/Applications/Safari.app/Contents/Info.plist"); err != nil {
		t.Skip("Safari.app not found — skipping")
	}

	svc := &BrowserService{}
	browsers, err := svc.GetAvailableBrowsers()
	require.NoError(t, err)

	found := false
	for _, b := range browsers {
		if b.Command == "com.apple.Safari" {
			found = true
			assert.Equal(t, "Safari", b.Name)
			break
		}
	}
	assert.True(t, found, "Safari should be detected in the browser list")
}

func TestParseBrowserPlist_CaseInsensitiveSchemes(t *testing.T) {
	dir := t.TempDir()
	plistPath := filepath.Join(dir, "Info.plist")

	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.browser",
		"CFBundleName":       "CaseBrowser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"HTTPS", "HTTP"},
			},
		},
	}

	writePlist(t, plistPath, data)

	_, _, isHTTPHandler := parseBrowserPlist(plistPath, "CaseBrowser.app")

	assert.True(t, isHTTPHandler)
}

func TestGetIconPathFromApp_AppendsIcnsSuffix(t *testing.T) {
	appPath := t.TempDir()
	resourcesDir := filepath.Join(appPath, "Contents", "Resources")
	require.NoError(t, os.MkdirAll(resourcesDir, 0755))

	plistDir := filepath.Join(appPath, "Contents")
	plistPath := filepath.Join(plistDir, "Info.plist")

	// Icon field WITHOUT .icns extension — the function should append it
	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.test",
		"CFBundleIconFile":   "AppIcon",
	}
	writePlist(t, plistPath, data)

	result := getIconPathFromApp(appPath)

	expected := filepath.Join(appPath, "Contents", "Resources", "AppIcon.icns")
	assert.Equal(t, expected, result)
}

func TestGetIconPathFromApp_AlreadyHasIcnsSuffix(t *testing.T) {
	appPath := t.TempDir()
	resourcesDir := filepath.Join(appPath, "Contents", "Resources")
	require.NoError(t, os.MkdirAll(resourcesDir, 0755))

	plistDir := filepath.Join(appPath, "Contents")
	plistPath := filepath.Join(plistDir, "Info.plist")

	// Icon field WITH .icns extension — should NOT double-append
	data := map[string]interface{}{
		"CFBundleIdentifier": "com.example.test",
		"CFBundleIconFile":   "AppIcon.icns",
	}
	writePlist(t, plistPath, data)

	result := getIconPathFromApp(appPath)

	expected := filepath.Join(appPath, "Contents", "Resources", "AppIcon.icns")
	assert.Equal(t, expected, result)
}

func TestGetDefaultBrowser_ReturnsNonEmpty(t *testing.T) {
	svc := &BrowserService{}
	browser, err := svc.GetDefaultBrowser()
	require.NoError(t, err)
	assert.NotEmpty(t, browser.Name)
	assert.NotEmpty(t, browser.Command)
}

func TestAreWeTheDefaultBrowser_ReturnsBoolean(t *testing.T) {
	// Test that AreWeTheDefaultBrowser doesn't panic and returns a boolean.
	// The actual result depends on whether Linkquisition is set as default.
	svc := &BrowserService{}
	_ = svc.AreWeTheDefaultBrowser()
}

func TestGetIconForBrowser_Safari(t *testing.T) {
	svc := &BrowserService{}
	browser := linkquisition.Browser{Name: "Safari", Command: "com.apple.Safari"}

	iconData, err := svc.GetIconForBrowser(&browser)
	require.NoError(t, err)
	assert.NotEmpty(t, iconData, "Safari icon should be available on macOS")

	// Verify it's a valid PNG (starts with PNG magic bytes)
	assert.True(t, len(iconData) > 8)
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	assert.Equal(t, pngMagic, iconData[:8], "icon should be valid PNG data")
}

func TestGetIconForBrowser_UnknownBundleID(t *testing.T) {
	svc := &BrowserService{}
	browser := linkquisition.Browser{Name: "Nonexistent", Command: "com.nonexistent.fake.browser"}

	_, err := svc.GetIconForBrowser(&browser)
	assert.Error(t, err)
}

func TestGetIconForBrowser_CustomIconPath(t *testing.T) {
	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 1, 1))))

	iconPath := filepath.Join(t.TempDir(), "profile-icon.png")
	require.NoError(t, os.WriteFile(iconPath, pngData.Bytes(), 0600))

	svc := &BrowserService{}
	browser := linkquisition.Browser{
		Name:     "Chrome Profile",
		Command:  "com.nonexistent.fake.browser",
		IconPath: iconPath,
	}

	iconData, err := svc.GetIconForBrowser(&browser)
	require.NoError(t, err)
	assert.Equal(t, pngData.Bytes(), iconData)
}

func TestGetIconForBrowser_InvalidIconPathFallsBackToAppIcon(t *testing.T) {
	svc := &BrowserService{}
	browser := linkquisition.Browser{
		Name:     "Safari",
		Command:  "com.apple.Safari",
		IconPath: filepath.Join(t.TempDir(), "missing-icon.png"),
	}

	iconData, err := svc.GetIconForBrowser(&browser)
	require.NoError(t, err)
	assert.NotEmpty(t, iconData)
}

func TestGetIconForBrowser_CorruptCustomIconFallsBackToAppIcon(t *testing.T) {
	iconPath := filepath.Join(t.TempDir(), "corrupt.png")
	require.NoError(t, os.WriteFile(iconPath, []byte("not a valid png"), 0600))

	svc := &BrowserService{}
	browser := linkquisition.Browser{
		Name:     "Safari",
		Command:  "com.apple.Safari",
		IconPath: iconPath,
	}

	iconData, err := svc.GetIconForBrowser(&browser)
	require.NoError(t, err)
	require.True(t, len(iconData) > 8)
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	assert.Equal(t, pngMagic, iconData[:8], "fallback icon should be the app bundle PNG")
}

func TestGetIconForBrowser_CustomSVGIcon(t *testing.T) {
	svgData := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"></svg>`)
	iconPath := filepath.Join(t.TempDir(), "custom.svg")
	require.NoError(t, os.WriteFile(iconPath, svgData, 0600))

	svc := &BrowserService{}
	browser := linkquisition.Browser{
		Name:     "Custom SVG",
		Command:  "com.nonexistent.fake.browser",
		IconPath: iconPath,
	}

	iconData, err := svc.GetIconForBrowser(&browser)
	require.NoError(t, err)
	assert.Equal(t, svgData, iconData)
}

func TestGetAppPathForBundleID_Safari(t *testing.T) {
	// Safari should always exist on macOS
	path, err := getAppPathForBundleID("com.apple.Safari")
	require.NoError(t, err)
	assert.Contains(t, path, "Safari")
	assert.True(t, strings.HasSuffix(path, ".app"))
}

func TestGetAppPathForBundleID_Unknown(t *testing.T) {
	_, err := getAppPathForBundleID("com.nonexistent.fake.app.12345")
	assert.Error(t, err)
}

// writePlist is a test helper that writes a plist file at the given path.
func writePlist(t *testing.T, path string, data interface{}) {
	t.Helper()

	dir := filepath.Dir(path)
	require.NoError(t, os.MkdirAll(dir, 0755))

	f, err := os.Create(path)
	require.NoError(t, err)
	defer f.Close()

	encoder := plist.NewEncoder(f)
	require.NoError(t, encoder.Encode(data))
}

// Browser discovery and app lookup must agree even when Spotlight has no index.
func TestGetAppPathForBundleID_WithoutSpotlight(t *testing.T) {
	home := t.TempDir()
	appPath := filepath.Join(home, "Applications", "Renamed Browser.app")
	writePlist(t, filepath.Join(appPath, "Contents", "Info.plist"), map[string]interface{}{
		"CFBundleIdentifier": "com.example.unindexed.browser",
		"CFBundleURLTypes": []interface{}{
			map[string]interface{}{
				"CFBundleURLSchemes": []interface{}{"https"},
			},
		},
	})
	t.Setenv("HOME", home)
	// No external lookup tool is available; local app discovery must be sufficient.
	t.Setenv("PATH", t.TempDir())

	path, err := getAppPathForBundleID("com.example.unindexed.browser")

	require.NoError(t, err)
	assert.Equal(t, appPath, path)
}

func TestGetIconForBrowser_WithoutSpotlight(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	svc := &BrowserService{}
	for _, browser := range []linkquisition.Browser{
		{Name: "Firefox", Command: "org.mozilla.firefox"},
		{Name: "Google Chrome", Command: "com.google.Chrome"},
		{Name: "Safari", Command: "com.apple.Safari"},
	} {
		t.Run(browser.Name, func(t *testing.T) {
			appPath := filepath.Join("/Applications", browser.Name+".app")
			if _, err := os.Stat(appPath); err != nil {
				t.Skip("browser is not installed")
			}

			path, err := getAppPathForBundleID(browser.Command)
			require.NoError(t, err)
			assert.Equal(t, appPath, path)
			icon, err := svc.GetIconForBrowser(&browser)
			require.NoError(t, err)
			assert.NotEmpty(t, icon)
			// Profile launches use the same path to resolve the browser executable.
			executable, err := getExecutableNameFromApp(path)
			require.NoError(t, err)
			_, err = os.Stat(filepath.Join(path, "Contents", "MacOS", executable))
			require.NoError(t, err)
		})
	}
}
