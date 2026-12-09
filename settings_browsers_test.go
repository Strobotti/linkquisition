package linkquisition_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/strobotti/linkquisition"
)

func TestSettings_NormalizeBrowsers(t *testing.T) {
	for _, tt := range [...]struct {
		name             string
		inputBrowsers    []BrowserSettings
		expectedBrowsers []BrowserSettings
	}{
		{
			name: "no hidden browsers causes no changes",
			inputBrowsers: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
			expectedBrowsers: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
		},
		{
			name: "one hidden browser is moved to the end",
			inputBrowsers: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  true,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
			expectedBrowsers: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  true,
					Source:  SourceAuto,
				},
			},
		},
		{
			name: "only hidden browsers causes no changes",
			inputBrowsers: []BrowserSettings{
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  true,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  true,
					Source:  SourceAuto,
				},
			},
			expectedBrowsers: []BrowserSettings{
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  true,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  true,
					Source:  SourceAuto,
				},
			},
		},
	} {
		t.Run(
			tt.name, func(t *testing.T) {
				settings := &Settings{
					Browsers: tt.inputBrowsers,
				}

				normalizedSettings := settings.NormalizeBrowsers()

				assert.Equal(t, tt.expectedBrowsers, normalizedSettings.Browsers)
			},
		)
	}
}

func TestSettings_UpdateWithBrowsers(t *testing.T) {
	for _, tt := range [...]struct {
		name                    string
		inputSettings           *Settings
		inputBrowsers           []Browser
		expectedBrowserSettings []BrowserSettings
	}{
		{
			name: "no changes",
			inputSettings: &Settings{
				Browsers: []BrowserSettings{
					{
						Name:    "Firefox",
						Command: "firefox",
						Hidden:  false,
						Source:  SourceAuto,
					},
					{
						Name:    "Chromium",
						Command: "chromium",
						Hidden:  false,
						Source:  SourceAuto,
					},
				},
			},
			inputBrowsers: []Browser{
				{
					Name:    "Firefox",
					Command: "firefox",
				},
				{
					Name:    "Chromium",
					Command: "chromium",
				},
			},
			expectedBrowserSettings: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
		},
		{
			name: "one browser added appends to the end",
			inputSettings: &Settings{
				Browsers: []BrowserSettings{
					{
						Name:    "Firefox",
						Command: "firefox",
						Hidden:  false,
						Source:  SourceAuto,
					},
					{
						Name:    "Chromium",
						Command: "chromium",
						Hidden:  false,
						Source:  SourceAuto,
					},
				},
			},
			inputBrowsers: []Browser{
				{
					Name:    "Firefox",
					Command: "firefox",
				},
				{
					Name:    "Chromium",
					Command: "chromium",
				},
				{
					Name:    "Brave",
					Command: "brave",
				},
			},
			expectedBrowserSettings: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
		},
		{
			name: "a browser which was auto-added is removed when it's no longer present",
			inputSettings: &Settings{
				Browsers: []BrowserSettings{
					{
						Name:    "Firefox",
						Command: "firefox",
						Hidden:  false,
						Source:  SourceAuto,
					},
					{
						Name:    "Chromium",
						Command: "chromium",
						Hidden:  false,
						Source:  SourceAuto,
					},
					{
						Name:    "Brave",
						Command: "brave",
						Hidden:  false,
						Source:  SourceAuto,
					},
				},
			},
			inputBrowsers: []Browser{
				{
					Name:    "Brave",
					Command: "brave",
				},
				{
					Name:    "Firefox",
					Command: "firefox",
				},
			},
			expectedBrowserSettings: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Brave",
					Command: "brave",
					Hidden:  false,
					Source:  SourceAuto,
				},
			},
		},
		{
			name: "a hidden browser still present on the system stays hidden",
			inputSettings: &Settings{
				Browsers: []BrowserSettings{
					{
						Name:    "Firefox",
						Command: "firefox",
						Hidden:  false,
						Source:  SourceAuto,
					},
					{
						Name:    "Chromium",
						Command: "chromium",
						Hidden:  true,
						Source:  SourceAuto,
					},
				},
			},
			inputBrowsers: []Browser{
				{
					Name:    "Firefox",
					Command: "firefox",
				},
				{
					Name:    "Chromium",
					Command: "chromium",
				},
			},
			expectedBrowserSettings: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Hidden:  false,
					Source:  SourceAuto,
				},
				{
					Name:    "Chromium",
					Command: "chromium",
					Hidden:  true,
					Source:  SourceAuto,
				},
			},
		},
	} {
		t.Run(
			tt.name, func(t *testing.T) {
				settings := tt.inputSettings.UpdateWithBrowsers(tt.inputBrowsers)

				assert.Equal(t, tt.expectedBrowserSettings, settings.Browsers)
			},
		)
	}
}

func TestSettings_UpdateWithBrowsers_AddsDetectedProfiles(t *testing.T) {
	settings := (&Settings{}).UpdateWithBrowsers([]Browser{
		{Name: "Google Chrome — Personal", Command: "chrome", ProfileName: "Personal", ProfilePath: "Default", ProfileType: "chromium", ProfileIsDefault: true},
		{Name: "Google Chrome — Work", Command: "chrome", ProfileName: "Work", ProfilePath: "Profile 1", ProfileType: "chromium"},
	})

	require.Len(t, settings.Browsers, 2)
	require.Equal(t, "Google Chrome — Personal", settings.Browsers[0].Name)
	require.Equal(t, "Default", settings.Browsers[0].ProfilePath)
	require.True(t, settings.Browsers[0].ProfileIsDefault)
	require.Equal(t, "Profile 1", settings.Browsers[1].ProfilePath)
}

func TestSettings_UpdateWithBrowsers_PreservesCustomBrowserName(t *testing.T) {
	settings := &Settings{Browsers: []BrowserSettings{{
		Name: "Personal Chrome", Command: "chrome", Source: SourceAuto,
		ProfileName: "Personal", ProfilePath: "Default", ProfileType: "chromium",
	}}}

	settings.UpdateWithBrowsers([]Browser{{
		Name: "Google Chrome — Personal", Command: "chrome",
		ProfileName: "Personal", ProfilePath: "Default", ProfileType: "chromium", ProfileIsDefault: true,
	}})

	require.Len(t, settings.Browsers, 1)
	assert.Equal(t, "Personal Chrome", settings.Browsers[0].Name)
}

func TestSettings_UpdateWithBrowsers_MigratesLegacyBrowserToDefaultProfile(t *testing.T) {
	settings := &Settings{Browsers: []BrowserSettings{{
		Name: "Google Chrome", Command: "chrome", Source: SourceAuto,
		Matches: []BrowserMatch{{Type: BrowserMatchTypeDomain, Value: "example.com"}},
	}}}

	settings.UpdateWithBrowsers([]Browser{
		{Name: "Google Chrome", Command: "chrome"},
		{Name: "Google Chrome — Personal", Command: "chrome", ProfileName: "Personal", ProfilePath: "Default", ProfileType: "chromium", ProfileIsDefault: true},
		{Name: "Google Chrome — Work", Command: "chrome", ProfileName: "Work", ProfilePath: "Profile 1", ProfileType: "chromium"},
	})

	require.Len(t, settings.Browsers, 2)
	require.Equal(t, "Default", settings.Browsers[0].ProfilePath)
	require.Equal(t, "example.com", settings.Browsers[0].Matches[0].Value)
	require.Equal(t, "Profile 1", settings.Browsers[1].ProfilePath)
}

func TestSettings_UpdateWithBrowsers_DropsRemovedProfileOnly(t *testing.T) {
	settings := (&Settings{Browsers: []BrowserSettings{
		{Name: "Chrome — Default", Command: "chrome", ProfilePath: "Default", Source: SourceAuto},
		{Name: "Chrome — Work", Command: "chrome", ProfilePath: "Profile 1", Source: SourceAuto},
	}}).UpdateWithBrowsers([]Browser{{Name: "Chrome — Default", Command: "chrome", ProfilePath: "Default"}})

	require.Len(t, settings.Browsers, 1)
	assert.Equal(t, "Default", settings.Browsers[0].ProfilePath)
}

func TestSettings_UpdateWithBrowsers_PreservesNonBrowserFields(t *testing.T) {
	settings := &Settings{
		LogLevel: "debug",
		Browsers: []BrowserSettings{
			{Name: "Firefox", Command: "firefox", Source: SourceAuto},
		},
		Plugins: []PluginSettings{
			{Path: "/usr/lib/linkquisition/plugins/unwrap.so"},
		},
		Ui: UiSettings{HideKeyboardGuideLabel: true},
	}

	result := settings.UpdateWithBrowsers([]Browser{
		{Name: "Firefox", Command: "firefox"},
		{Name: "Chrome", Command: "chrome"},
	})

	assert.Equal(t, "debug", result.LogLevel)
	assert.Equal(t, 1, len(result.Plugins))
	assert.Equal(t, "/usr/lib/linkquisition/plugins/unwrap.so", result.Plugins[0].Path)
	assert.True(t, result.Ui.HideKeyboardGuideLabel)
}

func TestSettings_UpdateWithBrowsers_RefreshesIconPaths(t *testing.T) {
	settings := &Settings{
		Browsers: []BrowserSettings{
			{Name: "Firefox", Command: "firefox", Source: SourceAuto, IconPath: ""},
			{Name: "Custom", Command: "custom", Source: SourceManual, IconPath: ""},
		},
	}

	result := settings.UpdateWithBrowsers([]Browser{
		{Name: "Firefox", Command: "firefox", IconPath: "/usr/share/icons/firefox.png"},
		{Name: "Custom", Command: "custom", IconPath: "/usr/share/icons/custom.png"},
	})

	// Auto browser should get its icon path updated
	assert.Equal(t, "/usr/share/icons/firefox.png", result.Browsers[0].IconPath)
	// Manual browser with empty icon path should also get populated
	assert.Equal(t, "/usr/share/icons/custom.png", result.Browsers[1].IconPath)
}

func TestSettings_UpdateWithBrowsers_PreservesManualIconPath(t *testing.T) {
	settings := &Settings{
		Browsers: []BrowserSettings{
			{Name: "Custom", Command: "custom", Source: SourceManual, IconPath: "/my/custom/icon.png"},
		},
	}

	result := settings.UpdateWithBrowsers([]Browser{
		{Name: "Custom", Command: "custom", IconPath: "/usr/share/icons/auto.png"},
	})

	// Manual browser with existing icon path should keep it
	assert.Equal(t, "/my/custom/icon.png", result.Browsers[0].IconPath)
}

func TestSettings_UpdateWithBrowsers_NewBrowserGetsIconPath(t *testing.T) {
	settings := &Settings{
		Browsers: []BrowserSettings{},
	}

	result := settings.UpdateWithBrowsers([]Browser{
		{Name: "Firefox", Command: "firefox", IconPath: "/usr/share/icons/firefox.png"},
	})

	require.Len(t, result.Browsers, 1)
	assert.Equal(t, "Firefox", result.Browsers[0].Name)
	assert.Equal(t, "/usr/share/icons/firefox.png", result.Browsers[0].IconPath)
	assert.Equal(t, SourceAuto, result.Browsers[0].Source)
}

func TestSettings_GetSelectableBrowsers(t *testing.T) {
	for _, tt := range [...]struct {
		name     string
		settings Settings
		expected []Browser
	}{
		{
			name: "returns only visible browsers",
			settings: Settings{
				Browsers: []BrowserSettings{
					{Name: "Firefox", Command: "firefox", IconPath: "/usr/share/icons/firefox.png", Hidden: false},
					{Name: "Chromium", Command: "chromium", Hidden: true},
					{Name: "Brave", Command: "brave", IconPath: "/usr/share/icons/brave.png", Hidden: false},
				},
			},
			expected: []Browser{
				{Name: "Firefox", Command: "firefox", IconPath: "/usr/share/icons/firefox.png"},
				{Name: "Brave", Command: "brave", IconPath: "/usr/share/icons/brave.png"},
			},
		},
		{
			name: "returns empty slice when all are hidden",
			settings: Settings{
				Browsers: []BrowserSettings{
					{Name: "Firefox", Command: "firefox", Hidden: true},
					{Name: "Chromium", Command: "chromium", Hidden: true},
				},
			},
			expected: nil,
		},
		{
			name: "returns all when none are hidden",
			settings: Settings{
				Browsers: []BrowserSettings{
					{Name: "Firefox", Command: "firefox", Hidden: false},
					{Name: "Chromium", Command: "chromium", Hidden: false},
				},
			},
			expected: []Browser{
				{Name: "Firefox", Command: "firefox"},
				{Name: "Chromium", Command: "chromium"},
			},
		},
		{
			name:     "returns nil when there are no browsers",
			settings: Settings{Browsers: nil},
			expected: nil,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.settings.GetSelectableBrowsers()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSettings_GetMatchingBrowser(t *testing.T) {
	settings := &Settings{
		Browsers: []BrowserSettings{
			{
				Name:        "Firefox",
				Command:     "firefox",
				IconPath:    "/usr/share/icons/firefox.png",
				PrivateMode: true,
				Matches: []BrowserMatch{
					{Type: BrowserMatchTypeSite, Value: "www.facebook.com"},
				},
			},
			{
				Name:    "Edge",
				Command: "edge",
				Matches: []BrowserMatch{
					{Type: BrowserMatchTypeDomain, Value: "office.com"},
				},
			},
		},
	}

	t.Run("returns matching browser for site rule", func(t *testing.T) {
		browser, err := settings.GetMatchingBrowser("https://www.facebook.com/feed")
		assert.NoError(t, err)
		assert.Equal(t, "Firefox", browser.Name)
		assert.Equal(t, "firefox", browser.Command)
		assert.Equal(t, "/usr/share/icons/firefox.png", browser.IconPath)
		assert.True(t, browser.PrivateMode)
	})

	t.Run("returns matching browser for domain rule", func(t *testing.T) {
		browser, err := settings.GetMatchingBrowser("https://outlook.office.com/mail")
		assert.NoError(t, err)
		assert.Equal(t, "Edge", browser.Name)
		assert.Equal(t, "edge", browser.Command)
	})

	t.Run("returns ErrNoMatchFound when no browser matches", func(t *testing.T) {
		browser, err := settings.GetMatchingBrowser("https://github.com/something")
		assert.ErrorIs(t, err, ErrNoMatchFound)
		assert.Nil(t, browser)
	})

	t.Run("returns first match when multiple browsers could match", func(t *testing.T) {
		s := &Settings{
			Browsers: []BrowserSettings{
				{
					Name:    "First",
					Command: "first",
					Matches: []BrowserMatch{{Type: BrowserMatchTypeDomain, Value: "example.com"}},
				},
				{
					Name:    "Second",
					Command: "second",
					Matches: []BrowserMatch{{Type: BrowserMatchTypeDomain, Value: "example.com"}},
				},
			},
		}
		browser, err := s.GetMatchingBrowser("https://www.example.com/page")
		assert.NoError(t, err)
		assert.Equal(t, "First", browser.Name)
	})
}

func TestSettings_GetBrowsersByName(t *testing.T) {
	settings := &Settings{
		Browsers: []BrowserSettings{
			{
				Name:        "Firefox",
				Command:     "firefox %u",
				IconPath:    "/usr/share/icons/firefox.png",
				PrivateMode: true,
			},
			{Name: "Okular", Command: "okular %u", Hidden: true},
			{Name: "Gwenview", Command: "gwenview %u", Hidden: true},
			{Name: "Okular", Command: "okular-duplicate %u"},
		},
	}

	t.Run("finds a browser by its exact name with all fields", func(t *testing.T) {
		found, missing := settings.GetBrowsersByName([]string{"Firefox"})
		require.Len(t, found, 1)
		assert.Empty(t, missing)
		assert.Equal(t, "Firefox", found[0].Name)
		assert.Equal(t, "firefox %u", found[0].Command)
		assert.Equal(t, "/usr/share/icons/firefox.png", found[0].IconPath)
		assert.True(t, found[0].PrivateMode)
	})

	t.Run("matches names case-insensitively and trims whitespace", func(t *testing.T) {
		found, missing := settings.GetBrowsersByName([]string{"  okular "})
		require.Len(t, found, 1)
		assert.Empty(t, missing)
		assert.Equal(t, "Okular", found[0].Name)
	})

	t.Run("includes hidden browsers", func(t *testing.T) {
		found, _ := settings.GetBrowsersByName([]string{"Gwenview"})
		require.Len(t, found, 1)
		assert.Equal(t, "gwenview %u", found[0].Command)
	})

	t.Run("returns the first configured entry when names are duplicated", func(t *testing.T) {
		found, _ := settings.GetBrowsersByName([]string{"Okular"})
		require.Len(t, found, 1)
		assert.Equal(t, "okular %u", found[0].Command)
	})

	t.Run("keeps the requested order and drops repeated names", func(t *testing.T) {
		found, missing := settings.GetBrowsersByName([]string{"Gwenview", "Firefox", "gwenview"})
		assert.Empty(t, missing)
		require.Len(t, found, 2)
		assert.Equal(t, "Gwenview", found[0].Name)
		assert.Equal(t, "Firefox", found[1].Name)
	})

	t.Run("reports unknown names and skips empty ones", func(t *testing.T) {
		found, missing := settings.GetBrowsersByName([]string{"", "Okular", "mpv", "  "})
		require.Len(t, found, 1)
		assert.Equal(t, "Okular", found[0].Name)
		assert.Equal(t, []string{"mpv"}, missing)
	})

	t.Run("treats a nil settings as having no browsers", func(t *testing.T) {
		var nilSettings *Settings
		found, missing := nilSettings.GetBrowsersByName([]string{"Okular"})
		assert.Empty(t, found)
		assert.Equal(t, []string{"Okular"}, missing)
	})

	t.Run("returns nothing for no names", func(t *testing.T) {
		found, missing := settings.GetBrowsersByName(nil)
		assert.Empty(t, found)
		assert.Empty(t, missing)
	})
}

func TestSettings_AddRuleToBrowser(t *testing.T) {
	t.Run("adds a rule to the matching browser", func(t *testing.T) {
		settings := &Settings{
			Browsers: []BrowserSettings{
				{Name: "Firefox", Command: "firefox"},
				{Name: "Edge", Command: "edge"},
			},
		}

		browser := &Browser{Name: "Firefox", Command: "firefox", PrivateMode: true}
		settings.AddRuleToBrowser(browser, BrowserMatchTypeSite, "www.example.com")

		assert.Len(t, settings.Browsers[0].Matches, 1)
		assert.Equal(t, BrowserMatchTypeSite, settings.Browsers[0].Matches[0].Type)
		assert.Equal(t, "www.example.com", settings.Browsers[0].Matches[0].Value)
		assert.True(t, settings.Browsers[0].PrivateMode)
		// Other browser should be untouched
		assert.Empty(t, settings.Browsers[1].Matches)
	})

	t.Run("does nothing when browser command does not match", func(t *testing.T) {
		settings := &Settings{
			Browsers: []BrowserSettings{
				{Name: "Firefox", Command: "firefox"},
			},
		}

		browser := &Browser{Name: "Nonexistent", Command: "nonexistent"}
		settings.AddRuleToBrowser(browser, BrowserMatchTypeDomain, "example.com")

		assert.Empty(t, settings.Browsers[0].Matches)
	})

	t.Run("appends to existing matches", func(t *testing.T) {
		settings := &Settings{
			Browsers: []BrowserSettings{
				{
					Name:    "Firefox",
					Command: "firefox",
					Matches: []BrowserMatch{
						{Type: BrowserMatchTypeSite, Value: "existing.com"},
					},
				},
			},
		}

		browser := &Browser{Name: "Firefox", Command: "firefox"}
		settings.AddRuleToBrowser(browser, BrowserMatchTypeDomain, "new.com")

		assert.Len(t, settings.Browsers[0].Matches, 2)
		assert.Equal(t, "existing.com", settings.Browsers[0].Matches[0].Value)
		assert.Equal(t, "new.com", settings.Browsers[0].Matches[1].Value)
	})
}
