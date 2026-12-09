package main

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mitchellh/mapstructure"

	"github.com/strobotti/linkquisition"
)

const (
	pluginLogName         = "mimeroute"
	userAgent             = "linkquisition"
	defaultRequestTimeout = 2 * time.Second
	defaultTimeoutSetting = "2s"
	rangeFirstByte        = "bytes=0-0"
	schemeHTTP            = "http"
	schemeHTTPS           = "https"
	routeKeyMimeType      = "mimeType"
	routeKeyBrowsers      = "browsers"

	// rulesToken in a route's browser list stands for the browser chosen by the URL match
	// rules, or for all visible browsers when no rule matches.
	rulesToken = "@rules"
)

// genericMediaTypes say nothing about the content; for these the type is derived from
// the Content-Disposition filename when the server sends one.
var genericMediaTypes = map[string]bool{
	"":                           true,
	"application/octet-stream":   true,
	"binary/octet-stream":        true,
	"application/force-download": true,
	"application/x-download":     true,
	"application/download":       true,
}

// MimeRoutePluginSettings holds the settings of the mimeroute plugin.
//
// Routes is a list of {"mimeType": "<pattern>", "browsers": "<name>, <name>"} objects;
// "browsers" may also be a JSON list of names. Routes are validated one by one, so a
// malformed route is skipped instead of disabling the whole plugin.
type MimeRoutePluginSettings struct {
	Routes         interface{} `json:"routes"`
	RequestTimeout string      `json:"requestTimeout"`
}

type route struct {
	pattern  string
	browsers []string
}

// probeResponse is the part of an HTTP response the plugin needs; the body is never read.
type probeResponse struct {
	status int
	header http.Header
}

var _ linkquisition.Plugin = (*mimeroute)(nil)

// mimeroute asks the server for the content type of a URL and lets the host open the URL
// with the browsers configured for that type.
type mimeroute struct {
	routes          []route
	RequestTimeout  time.Duration
	Client          *http.Client
	serviceProvider linkquisition.PluginServiceProvider
}

func (p *mimeroute) Metadata() linkquisition.PluginMetadata {
	return linkquisition.PluginMetadata{
		Name:        "MIME Route",
		Description: "Opens URLs with the browsers or apps configured for their content type (e.g. PDF in a document viewer)",
		Author:      "Linkquisition contributors",
		Version:     "1.0.0",
		URL:         "https://github.com/Strobotti/linkquisition",
		Settings: []linkquisition.PluginSettingDescriptor{
			{
				Key:             "routes",
				Label:           "Routes",
				Description:     "MIME type patterns (e.g. application/pdf, video/*) and the browser names to open them with",
				Type:            linkquisition.SettingTypeKeyValueList,
				KeyField:        "mimeType",
				KeyFieldLabel:   "MIME type",
				ValueField:      "browsers",
				ValueFieldLabel: "Browser name(s), comma-separated; @rules = browser from match rules",
			},
			{
				Key:         "requestTimeout",
				Label:       "Request Timeout",
				Description: "Maximum time to wait for the server to report the content type (Go duration format, e.g. \"2s\")",
				Type:        linkquisition.SettingTypeDuration,
				Default:     defaultTimeoutSetting,
			},
		},
	}
}

func (p *mimeroute) Setup(serviceProvider linkquisition.PluginServiceProvider, config map[string]interface{}) error {
	p.RequestTimeout = defaultRequestTimeout
	p.routes = nil

	var settings MimeRoutePluginSettings
	if err := mapstructure.Decode(config, &settings); err != nil {
		return fmt.Errorf("error decoding settings: %w", err)
	}

	if settings.RequestTimeout != "" {
		timeout, err := time.ParseDuration(settings.RequestTimeout)
		if err != nil {
			return fmt.Errorf("requestTimeout is malformed: %w", err)
		}
		if timeout <= 0 {
			return fmt.Errorf("requestTimeout must be positive, got %q", settings.RequestTimeout)
		}
		p.RequestTimeout = timeout
	}

	p.serviceProvider = serviceProvider
	p.routes = p.parseRoutes(settings.Routes)

	// The default client follows up to 10 redirects and keeps the HEAD method and the
	// Range header, so the content type is read from the final resource.
	p.Client = &http.Client{}

	return nil
}

// parseRoutes normalises the configured routes, skipping (and logging) invalid ones.
func (p *mimeroute) parseRoutes(raw interface{}) []route {
	logger := p.serviceProvider.GetLogger()

	if raw == nil {
		return nil
	}

	items, ok := raw.([]interface{})
	if !ok {
		logger.Warn("ignoring routes: expected a list", "routes", raw, "plugin", pluginLogName)
		return nil
	}

	routes := make([]route, 0, len(items))
	for _, item := range items {
		r, err := parseRoute(item)
		if err != nil {
			logger.Warn("skipping invalid route", "route", item, "error", err.Error(), "plugin", pluginLogName)
			continue
		}

		if settings := p.serviceProvider.GetSettings(); settings != nil {
			if _, missing := settings.GetBrowsersByName(withoutRulesToken(r.browsers)); len(missing) > 0 {
				logger.Warn("route refers to browsers that are not configured", "mimeType", r.pattern, "browsers", missing,
					"plugin", pluginLogName)
			}
		}

		routes = append(routes, r)
	}

	return routes
}

func parseRoute(item interface{}) (route, error) {
	fields, ok := item.(map[string]interface{})
	if !ok {
		return route{}, errors.New("expected an object with mimeType and browsers")
	}

	mimeType, ok := lookupField(fields, routeKeyMimeType).(string)
	if !ok {
		return route{}, errors.New("mimeType must be a string")
	}

	pattern := strings.ToLower(strings.TrimSpace(mimeType))
	if pattern == "" {
		return route{}, errors.New("mimeType is empty")
	}

	if _, err := path.Match(pattern, ""); err != nil {
		return route{}, fmt.Errorf("invalid mimeType pattern: %w", err)
	}

	browsers, err := parseBrowsers(lookupField(fields, routeKeyBrowsers))
	if err != nil {
		return route{}, err
	}

	return route{pattern: pattern, browsers: browsers}, nil
}

// parseBrowsers accepts a comma-separated string or a list of strings.
func parseBrowsers(value interface{}) ([]string, error) {
	var browsers []string

	switch v := value.(type) {
	case string:
		browsers = splitList(v)
	case []interface{}:
		for _, item := range v {
			name, ok := item.(string)
			if !ok {
				return nil, errors.New("browsers must be a string or a list of strings")
			}
			browsers = append(browsers, splitList(name)...)
		}
	default:
		return nil, errors.New("browsers must be a string or a list of strings")
	}

	if len(browsers) == 0 {
		return nil, errors.New("browsers is empty")
	}

	return browsers, nil
}

// lookupField returns the value of key, matching the key case-insensitively like the
// settings decoding of the other plugins does.
func lookupField(fields map[string]interface{}, key string) interface{} {
	if v, ok := fields[key]; ok {
		return v
	}

	for k, v := range fields {
		if strings.EqualFold(k, key) {
			return v
		}
	}

	return nil
}

func (p *mimeroute) ProcessURL(ctx context.Context, address string) linkquisition.PluginResult {
	unchanged := linkquisition.PluginResult{URL: address, Action: linkquisition.ActionContinue, ContinueChain: true}

	if len(p.routes) == 0 {
		return unchanged
	}

	target, err := url.Parse(address)
	if err != nil || (target.Scheme != schemeHTTP && target.Scheme != schemeHTTPS) {
		return unchanged
	}

	ctx, cancel := context.WithTimeout(ctx, p.RequestTimeout)
	defer cancel()

	logger := p.serviceProvider.GetLogger()

	mediaType, err := p.probeMediaType(ctx, address)
	if err != nil {
		// The host only: full URLs may carry tokens and the log is persistent.
		logger.Warn("error requesting the content type", "host", target.Host, "error", err.Error(), "plugin", pluginLogName)
		logger.Debug(fmt.Sprintf("error requesting the content type of %s", address), "plugin", pluginLogName)
		return unchanged
	}

	if mediaType == "" {
		logger.Debug(fmt.Sprintf("no usable content type for %s", address), "plugin", pluginLogName)
		return unchanged
	}

	for _, r := range p.routes {
		if matched, _ := path.Match(r.pattern, mediaType); matched {
			logger.Debug(
				fmt.Sprintf("content type %#q of %#q matches %#q", mediaType, address, r.pattern),
				"browsers", r.browsers, "plugin", pluginLogName,
			)

			return linkquisition.PluginResult{
				URL:      address,
				Action:   linkquisition.ActionOpenWith,
				Browsers: p.expandBrowsers(r.browsers, address),
			}
		}
	}

	logger.Debug(fmt.Sprintf("no route for content type %#q of %#q", mediaType, address), "plugin", pluginLogName)

	return unchanged
}

// expandBrowsers replaces the rules token with the browser selected by the URL match
// rules, or with all visible browsers when no rule matches.
func (p *mimeroute) expandBrowsers(browsers []string, address string) []string {
	expanded := make([]string, 0, len(browsers))

	for _, name := range browsers {
		if !strings.EqualFold(name, rulesToken) {
			expanded = append(expanded, name)
			continue
		}

		settings := p.serviceProvider.GetSettings()
		if settings == nil {
			continue
		}

		if browser, err := settings.GetMatchingBrowser(address); err == nil {
			expanded = append(expanded, browser.Name)
			continue
		}

		for _, browser := range settings.GetSelectableBrowsers() {
			expanded = append(expanded, browser.Name)
		}
	}

	return expanded
}

func withoutRulesToken(browsers []string) []string {
	return slices.DeleteFunc(slices.Clone(browsers), func(name string) bool {
		return strings.EqualFold(name, rulesToken)
	})
}

// probeMediaType asks the server for the media type of the resource with HEAD. Only when
// the server does not support HEAD (405/501) it falls back to a GET for the first byte.
// Other error statuses never trigger a GET, so one-time links are not consumed.
// It returns an empty string when the response gives no usable media type.
func (p *mimeroute) probeMediaType(ctx context.Context, address string) (string, error) {
	resp, err := p.probe(ctx, http.MethodHead, address)
	if err != nil {
		return "", err
	}

	if resp.status == http.StatusMethodNotAllowed || resp.status == http.StatusNotImplemented {
		if resp, err = p.probe(ctx, http.MethodGet, address); err != nil {
			return "", err
		}
	}

	if resp.status != http.StatusOK && resp.status != http.StatusPartialContent {
		return "", nil
	}

	return mediaTypeFromHeader(resp.header), nil
}

func (p *mimeroute) probe(ctx context.Context, method, address string) (probeResponse, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return probeResponse{}, err
	}

	req.Header.Set("User-Agent", userAgent)
	if method == http.MethodGet {
		req.Header.Set("Range", rangeFirstByte)
	}

	resp, err := p.Client.Do(req)
	if err != nil {
		return probeResponse{}, err
	}
	// The body is never read: only the status and headers matter, even if the server
	// ignores the Range header and starts sending the whole file.
	_ = resp.Body.Close()

	return probeResponse{status: resp.StatusCode, header: resp.Header}, nil
}

// mediaTypeFromHeader returns the lower-case media type from Content-Type. For generic
// binary responses it derives the type from the Content-Disposition filename instead.
func mediaTypeFromHeader(header http.Header) string {
	mediaType := parseMediaType(header.Get("Content-Type"))

	if genericMediaTypes[mediaType] {
		if fromFilename := mediaTypeFromDisposition(header.Get("Content-Disposition")); fromFilename != "" {
			return fromFilename
		}
	}

	return mediaType
}

func mediaTypeFromDisposition(disposition string) string {
	if disposition == "" {
		return ""
	}

	_, params, err := mime.ParseMediaType(disposition)
	if err != nil {
		return ""
	}

	ext := strings.ToLower(path.Ext(params["filename"]))
	if ext == "" {
		return ""
	}

	return parseMediaType(mime.TypeByExtension(ext))
}

func parseMediaType(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}

	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) {
		return ""
	}

	return strings.ToLower(mediaType)
}

// splitList splits a comma-separated list, trimming items and dropping empty ones.
func splitList(value string) []string {
	var items []string

	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}

func (p *mimeroute) Shutdown(_ context.Context) {
	// no-op: mimeroute has no background work
}

var Plugin mimeroute
