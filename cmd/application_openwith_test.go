//go:build !windows

package main

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/strobotti/linkquisition"
)

func newOpenWithTestApp(t *testing.T, settings *linkquisition.Settings) (*Application, *trackingBrowserService) {
	t.Helper()

	settingsService := newTestSettingsService(t)
	if settings != nil {
		if err := settingsService.WriteSettings(settings); err != nil {
			t.Fatalf("failed to write test settings: %v", err)
		}
	}

	browserService := &trackingBrowserService{}

	return &Application{
		Logger:          slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		SettingsService: settingsService,
		BrowserService:  browserService,
	}, browserService
}

func openWithTestSettings() *linkquisition.Settings {
	return &linkquisition.Settings{
		Browsers: []linkquisition.BrowserSettings{
			{
				Name:    "Firefox",
				Command: "firefox %u",
				Matches: []linkquisition.BrowserMatch{
					{Type: linkquisition.BrowserMatchTypeDomain, Value: "example.com"},
				},
			},
			{Name: "Okular", Command: "okular %u", Hidden: true},
			{Name: "Gwenview", Command: "gwenview %u", Hidden: true},
			{Name: "PhotoPrism", Command: "photoprism-open %u"},
		},
	}
}

func TestProcessPlugins_SinglePlugin_OpenWith(t *testing.T) {
	app := &Application{
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		plugins: []linkquisition.Plugin{
			&testPlugin{
				name: "mimeroute",
				result: linkquisition.PluginResult{
					URL:      "https://example.com/report",
					Action:   linkquisition.ActionOpenWith,
					Browsers: []string{"Okular"},
				},
			},
		},
	}

	result := app.processPlugins(context.Background(), "https://example.com/report")

	if result.Action != linkquisition.ActionOpenWith {
		t.Errorf("expected ActionOpenWith, got %v", result.Action)
	}
	if result.URL != "https://example.com/report" {
		t.Errorf("expected plugin URL, got %q", result.URL)
	}
	if len(result.Browsers) != 1 || result.Browsers[0] != "Okular" {
		t.Errorf("expected browsers [Okular], got %v", result.Browsers)
	}
}

func TestProcessPlugins_OpenWithEndsChainEvenWithContinueChain(t *testing.T) {
	plugins := []linkquisition.Plugin{
		&testPlugin{
			name: "mimeroute",
			result: linkquisition.PluginResult{
				Action:        linkquisition.ActionOpenWith,
				Browsers:      []string{"Okular"},
				ContinueChain: true,
			},
		},
		&testPlugin{
			name: "should-not-run",
			result: linkquisition.PluginResult{
				URL:    "https://example.com/modified-by-second",
				Action: linkquisition.ActionContinue,
			},
		},
	}
	app := &Application{
		Logger:  slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		plugins: plugins,
	}

	result := app.processPlugins(context.Background(), "https://example.com/report")
	traced := tracePlugins(context.Background(), plugins, "https://example.com/report")

	if result.Action != linkquisition.ActionOpenWith || result.URL != "https://example.com/report" {
		t.Errorf("processPlugins: expected OpenWith with original URL, got %v %q", result.Action, result.URL)
	}
	if traced.action != result.Action || traced.url != result.URL {
		t.Errorf("tracePlugins disagrees with processPlugins: %v %q vs %v %q",
			traced.action, traced.url, result.Action, result.URL)
	}
	if len(traced.browsers) != 1 || traced.browsers[0] != "Okular" {
		t.Errorf("tracePlugins: expected browsers [Okular], got %v", traced.browsers)
	}
}

func TestResolvePluginBrowsers(t *testing.T) {
	app, _ := newOpenWithTestApp(t, openWithTestSettings())

	found := app.resolvePluginBrowsers([]string{"gwenview", "mpv", "PhotoPrism"})

	if len(found) != 2 {
		t.Fatalf("expected 2 browsers, got %d: %v", len(found), found)
	}
	if found[0].Name != "Gwenview" || found[1].Name != "PhotoPrism" {
		t.Errorf("expected [Gwenview PhotoPrism] in requested order, got [%s %s]", found[0].Name, found[1].Name)
	}
}

func TestResolvePluginBrowsers_NotConfigured(t *testing.T) {
	app, _ := newOpenWithTestApp(t, nil)

	if found := app.resolvePluginBrowsers([]string{"Okular"}); len(found) != 0 {
		t.Errorf("expected no browsers without configuration, got %v", found)
	}
}

func TestOpenWithPluginBrowsers_SingleBrowserOpensDirectly(t *testing.T) {
	app, browserService := newOpenWithTestApp(t, openWithTestSettings())

	if err := app.openWithPluginBrowsers(context.Background(), "https://example.com/report", []string{"okular"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if browserService.openWithBrowserCalls != 1 {
		t.Fatalf("expected one OpenUrlWithBrowser call, got %d", browserService.openWithBrowserCalls)
	}
	if browserService.lastBrowserUsed != "Okular" {
		t.Errorf("expected hidden Okular entry to be used, got %q", browserService.lastBrowserUsed)
	}
}

func TestOpenWithPluginBrowsers_UnknownBrowserFallsBackToRules(t *testing.T) {
	app, browserService := newOpenWithTestApp(t, openWithTestSettings())

	if err := app.openWithPluginBrowsers(context.Background(), "https://example.com/report", []string{"mpv"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if browserService.lastBrowserUsed != "Firefox" {
		t.Errorf("expected fallback to the browser matched by rules (Firefox), got %q", browserService.lastBrowserUsed)
	}
}

func TestOpenWithPluginBrowsers_LaunchFailureFallsBackToRules(t *testing.T) {
	app, browserService := newOpenWithTestApp(t, openWithTestSettings())
	browserService.failingBrowsers = map[string]bool{"Okular": true}

	if err := app.openWithPluginBrowsers(context.Background(), "https://example.com/report", []string{"Okular"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Join(browserService.browsersUsed, ",") != "Okular,Firefox" {
		t.Errorf("expected Okular to be tried, then the rule-matched Firefox, got %v", browserService.browsersUsed)
	}
}

func TestOpenWithFirstPluginBrowser(t *testing.T) {
	t.Run("opens the first configured browser", func(t *testing.T) {
		app, browserService := newOpenWithTestApp(t, openWithTestSettings())

		if !app.openWithFirstPluginBrowser("https://example.com/photo", []string{"mpv", "Gwenview", "PhotoPrism"}) {
			t.Fatal("expected the URL to be opened")
		}
		if strings.Join(browserService.browsersUsed, ",") != "Gwenview" {
			t.Errorf("expected only Gwenview to be used, got %v", browserService.browsersUsed)
		}
	})

	t.Run("reports false when no browser is configured", func(t *testing.T) {
		app, browserService := newOpenWithTestApp(t, openWithTestSettings())

		if app.openWithFirstPluginBrowser("https://example.com/video", []string{"mpv"}) {
			t.Error("expected false for unknown browsers")
		}
		if browserService.openWithBrowserCalls != 0 {
			t.Errorf("expected no launch, got %d", browserService.openWithBrowserCalls)
		}
	})

	t.Run("reports false when the launch fails", func(t *testing.T) {
		app, browserService := newOpenWithTestApp(t, openWithTestSettings())
		browserService.failingBrowsers = map[string]bool{"Okular": true}

		if app.openWithFirstPluginBrowser("https://example.com/report", []string{"Okular"}) {
			t.Error("expected false when the launch fails")
		}
	})
}

func TestBrowserPicker_WithoutRememberChoice(t *testing.T) {
	picker := NewBrowserPicker(nil, nil, nil, nil, nil, nil)
	if picker.hideRememberChoice {
		t.Fatal("remember choice must be shown by default")
	}

	if got := picker.WithoutRememberChoice(); got != picker || !picker.hideRememberChoice {
		t.Error("WithoutRememberChoice must hide the option and return the same picker")
	}
}
