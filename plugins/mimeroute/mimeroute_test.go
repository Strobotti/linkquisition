package main_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/strobotti/linkquisition"
	"github.com/strobotti/linkquisition/mock"
	. "github.com/strobotti/linkquisition/plugins/mimeroute"
)

func newProvider() linkquisition.PluginServiceProvider {
	mockIoWriter := mock.Writer{
		WriteFunc: func(p []byte) (n int, err error) {
			return len(p), nil
		},
	}
	logger := slog.New(slog.NewTextHandler(mockIoWriter, nil))
	settings := &linkquisition.Settings{
		Browsers: []linkquisition.BrowserSettings{
			{Name: "Okular", Command: "okular %u", Hidden: true},
			{Name: "mpv", Command: "mpv %u", Hidden: true},
			{Name: "Gwenview", Command: "gwenview %u", Hidden: true},
			{Name: "PhotoPrism", Command: "photoprism-open %u", Hidden: true},
		},
	}

	return linkquisition.NewPluginServiceProvider(logger, settings, "")
}

func defaultRoutes() []interface{} {
	return []interface{}{
		map[string]interface{}{"mimeType": "application/pdf", "browsers": "Okular"},
		map[string]interface{}{"mimeType": "video/*", "browsers": "mpv"},
		map[string]interface{}{"mimeType": "image/*", "browsers": "Gwenview, PhotoPrism"},
	}
}

// newPlugin returns a fresh copy of the exported plugin value.
func newPlugin() linkquisition.Plugin {
	p := Plugin

	return &p
}

func setupPlugin(t *testing.T, config map[string]interface{}) linkquisition.Plugin {
	t.Helper()

	p := newPlugin()
	require.NoError(t, p.Setup(newProvider(), config))

	return p
}

// fixedTypeServer answers every HEAD and GET with 200 OK and the given headers.
func fixedTypeServer(t *testing.T, headers map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func assertContinue(t *testing.T, result linkquisition.PluginResult, address string) {
	t.Helper()

	assert.Equal(t, linkquisition.ActionContinue, result.Action)
	assert.True(t, result.ContinueChain)
	assert.Equal(t, address, result.URL)
	assert.Empty(t, result.Browsers)
}

func TestMimeRoute_Metadata(t *testing.T) {
	meta := newPlugin().Metadata()

	assert.Equal(t, "MIME Route", meta.Name)
	require.Len(t, meta.Settings, 2)
	assert.Equal(t, "routes", meta.Settings[0].Key)
	assert.Equal(t, linkquisition.SettingTypeKeyValueList, meta.Settings[0].Type)
	assert.Equal(t, "mimeType", meta.Settings[0].KeyField)
	assert.Equal(t, "browsers", meta.Settings[0].ValueField)
	assert.Equal(t, "requestTimeout", meta.Settings[1].Key)
	assert.Equal(t, "2s", meta.Settings[1].Default)
}

func TestMimeRoute_Setup_MalformedTimeout(t *testing.T) {
	err := newPlugin().Setup(newProvider(), map[string]interface{}{"requestTimeout": "soon"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "requestTimeout is malformed")
}

func TestMimeRoute_RoutesByContentType(t *testing.T) {
	for _, tt := range []struct {
		name        string
		contentType string
		browsers    []string
	}{
		{"exact type", "application/pdf", []string{"Okular"}},
		{"type with parameters", "application/pdf; charset=binary", []string{"Okular"}},
		{"type in upper case", "Application/PDF", []string{"Okular"}},
		{"invalid parameter still yields the type", "application/pdf; =broken", []string{"Okular"}},
		{"wildcard subtype", "video/mp4", []string{"mpv"}},
		{"several browsers", "image/jpeg", []string{"Gwenview", "PhotoPrism"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := fixedTypeServer(t, map[string]string{"Content-Type": tt.contentType})
			p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

			result := p.ProcessURL(context.Background(), srv.URL+"/file")

			assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
			assert.Equal(t, srv.URL+"/file", result.URL)
			assert.Equal(t, tt.browsers, result.Browsers)
		})
	}
}

func TestMimeRoute_FirstMatchingRouteWins(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "application/pdf"})
	p := setupPlugin(t, map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "*/*", "browsers": "mpv"},
		map[string]interface{}{"mimeType": "application/pdf", "browsers": "Okular"},
	}})

	result := p.ProcessURL(context.Background(), srv.URL)

	assert.Equal(t, []string{"mpv"}, result.Browsers)
}

func TestMimeRoute_NoMatchingRouteContinues(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "text/html; charset=utf-8"})
	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

	assertContinue(t, p.ProcessURL(context.Background(), srv.URL), srv.URL)
}

func TestMimeRoute_OctetStreamUsesContentDispositionFilename(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{
		"Content-Type":        "application/octet-stream",
		"Content-Disposition": `attachment; filename="Report 2026.PDF"`,
	})
	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

	result := p.ProcessURL(context.Background(), srv.URL+"/download?id=123")

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Okular"}, result.Browsers)
}

func TestMimeRoute_FallsBackToRangeGetWhenHeadIsNotSupported(t *testing.T) {
	for _, status := range []int{http.StatusMethodNotAllowed, http.StatusNotImplemented} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var mu sync.Mutex
			var gotRange string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodHead {
					w.WriteHeader(status)
					return
				}
				mu.Lock()
				gotRange = r.Header.Get("Range")
				mu.Unlock()
				w.Header().Set("Content-Type", "video/webm")
				w.WriteHeader(http.StatusPartialContent)
			}))
			defer srv.Close()

			p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})
			result := p.ProcessURL(context.Background(), srv.URL)

			assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
			assert.Equal(t, []string{"mpv"}, result.Browsers)
			mu.Lock()
			assert.Equal(t, "bytes=0-0", gotRange)
			mu.Unlock()
		})
	}
}

func TestMimeRoute_ErrorStatusesNeverTriggerGet(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var mu sync.Mutex
			gets := 0

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					mu.Lock()
					gets++
					mu.Unlock()
				}
				w.Header().Set("Content-Type", "application/pdf")
				w.WriteHeader(status)
			}))
			defer srv.Close()

			p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

			assertContinue(t, p.ProcessURL(context.Background(), srv.URL), srv.URL)
			mu.Lock()
			assert.Zero(t, gets, "a GET must not be sent when HEAD fails with %d", status)
			mu.Unlock()
		})
	}
}

func TestMimeRoute_FailedRangeGetContinues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	p := setupPlugin(t, map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "text/html", "browsers": "Okular"},
	}})

	assertContinue(t, p.ProcessURL(context.Background(), srv.URL), srv.URL)
}

func TestMimeRoute_FollowsRedirectsButKeepsReceivedURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/short", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/files/report.pdf", http.StatusFound)
	})
	mux.HandleFunc("/files/report.pdf", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})
	result := p.ProcessURL(context.Background(), srv.URL+"/short")

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Okular"}, result.Browsers)
	assert.Equal(t, srv.URL+"/short", result.URL)
}

func TestMimeRoute_TimeoutContinues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes(), "requestTimeout": "50ms"})

	assertContinue(t, p.ProcessURL(context.Background(), srv.URL), srv.URL)
}

func TestMimeRoute_SkipsNonHTTPURLsWithoutRequests(t *testing.T) {
	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

	for _, address := range []string{"mailto:someone@example.com", "file:///tmp/report.pdf", "not a url"} {
		assertContinue(t, p.ProcessURL(context.Background(), address), address)
	}
}

func TestMimeRoute_NoRoutesSkipsRequests(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/pdf")
	}))
	defer srv.Close()

	p := setupPlugin(t, map[string]interface{}{})

	assertContinue(t, p.ProcessURL(context.Background(), srv.URL), srv.URL)
	mu.Lock()
	assert.Zero(t, requests)
	mu.Unlock()
}

func TestMimeRoute_InvalidRoutesAreSkipped(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "application/pdf"})
	p := setupPlugin(t, map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "", "browsers": "mpv"},
		map[string]interface{}{"mimeType": "application/pdf", "browsers": " , "},
		map[string]interface{}{"mimeType": "application/[pdf", "browsers": "mpv"},
		map[string]interface{}{"mimeType": " APPLICATION/PDF ", "browsers": "Okular, , mpv"},
	}})

	result := p.ProcessURL(context.Background(), srv.URL)

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Okular", "mpv"}, result.Browsers)
}

func TestMimeRoute_SuccessSendsOnlyOneHeadWithUserAgent(t *testing.T) {
	var mu sync.Mutex
	var methods, agents []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		agents = append(agents, r.UserAgent())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/pdf")
	}))
	defer srv.Close()

	p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})
	result := p.ProcessURL(context.Background(), srv.URL)

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{http.MethodHead}, methods)
	assert.Equal(t, []string{"linkquisition"}, agents)
}

func TestMimeRoute_BrowsersAsJSONList(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "image/png"})
	p := setupPlugin(t, map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "image/*", "browsers": []interface{}{"Gwenview", " PhotoPrism ", ""}},
	}})

	result := p.ProcessURL(context.Background(), srv.URL)

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Gwenview", "PhotoPrism"}, result.Browsers)
}

func TestMimeRoute_MalformedRoutesAreSkippedNotFatal(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "application/pdf"})
	p := setupPlugin(t, map[string]interface{}{"routes": []interface{}{
		"not a route",
		map[string]interface{}{"mimeType": 42, "browsers": "mpv"},
		map[string]interface{}{"mimeType": "application/pdf", "browsers": 7},
		map[string]interface{}{"mimeType": "application/pdf", "browsers": []interface{}{"Okular", 3}},
		map[string]interface{}{"mimeType": "application/pdf", "browsers": "Okular"},
	}})

	result := p.ProcessURL(context.Background(), srv.URL)

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Okular"}, result.Browsers)
}

func TestMimeRoute_Setup_NonPositiveTimeout(t *testing.T) {
	for _, timeout := range []string{"0s", "-1s"} {
		err := newPlugin().Setup(newProvider(), map[string]interface{}{"requestTimeout": timeout})

		require.Error(t, err, timeout)
		assert.Contains(t, err.Error(), "requestTimeout must be positive")
	}
}

func TestMimeRoute_GenericBinaryTypesUseContentDispositionFilename(t *testing.T) {
	for _, contentType := range []string{"binary/octet-stream", "application/force-download", "application/x-download", ""} {
		t.Run(contentType, func(t *testing.T) {
			srv := fixedTypeServer(t, map[string]string{
				"Content-Type":        contentType,
				"Content-Disposition": `attachment; filename="scan.pdf"`,
			})
			p := setupPlugin(t, map[string]interface{}{"routes": defaultRoutes()})

			result := p.ProcessURL(context.Background(), srv.URL)

			assert.Equal(t, []string{"Okular"}, result.Browsers)
		})
	}
}

func newProviderWithRules() linkquisition.PluginServiceProvider {
	mockIoWriter := mock.Writer{
		WriteFunc: func(p []byte) (n int, err error) {
			return len(p), nil
		},
	}
	logger := slog.New(slog.NewTextHandler(mockIoWriter, nil))
	settings := &linkquisition.Settings{
		Browsers: []linkquisition.BrowserSettings{
			{Name: "Edge", Command: "edge %u", Matches: []linkquisition.BrowserMatch{
				{Type: linkquisition.BrowserMatchTypeRegex, Value: `^https?://127\.0\.0\.1:\d+/work/`},
			}},
			{Name: "Firefox", Command: "firefox %u"},
			{Name: "Okular", Command: "okular %u", Hidden: true},
		},
	}
	settings.CompileAllRegexMatches()

	return linkquisition.NewPluginServiceProvider(logger, settings, "")
}

func TestMimeRoute_RulesTokenExpandsToRuleMatchedBrowser(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "application/pdf"})
	p := newPlugin()
	require.NoError(t, p.Setup(newProviderWithRules(), map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "application/pdf", "browsers": "Okular, @rules"},
	}}))

	result := p.ProcessURL(context.Background(), srv.URL+"/work/report.pdf")

	assert.Equal(t, linkquisition.ActionOpenWith, result.Action)
	assert.Equal(t, []string{"Okular", "Edge"}, result.Browsers)
}

func TestMimeRoute_RulesTokenExpandsToVisibleBrowsersWithoutRuleMatch(t *testing.T) {
	srv := fixedTypeServer(t, map[string]string{"Content-Type": "application/pdf"})
	p := newPlugin()
	require.NoError(t, p.Setup(newProviderWithRules(), map[string]interface{}{"routes": []interface{}{
		map[string]interface{}{"mimeType": "application/pdf", "browsers": []interface{}{"Okular", "@RULES"}},
	}}))

	result := p.ProcessURL(context.Background(), srv.URL+"/other/report.pdf")

	assert.Equal(t, []string{"Okular", "Edge", "Firefox"}, result.Browsers)
}
