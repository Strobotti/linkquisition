package linkquisition

import (
	"context"
	"log/slog"
)

// PluginAction determines what the host application should do after a plugin processes a URL.
type PluginAction int

const (
	// ActionContinue passes the (possibly modified) URL to the next plugin or browser matching.
	ActionContinue PluginAction = iota

	// ActionBlock stops processing and shows the Message to the user without opening anything.
	ActionBlock

	// ActionWarn shows the Message with an option for the user to proceed or cancel.
	ActionWarn

	// ActionOpenDirect bypasses browser matching and opens the URL in the first available browser.
	ActionOpenDirect

	// ActionOpenWith opens the URL with the browsers named in PluginResult.Browsers,
	// bypassing browser matching rules. Names refer to configured browser entries
	// (settings "browsers[].name"), are compared case-insensitively, and may refer to
	// hidden entries. One configured name opens the URL directly; several show the
	// browser picker limited to those browsers (without the "remember choice" option).
	// Unknown names are ignored; if none is configured, the normal flow (rules, then
	// picker) is used. A directly opened entry keeps its configured PrivateMode, as with
	// match rules. On macOS, while the configurator window is open (no picker can be
	// shown), the first configured name is used. The plugin chain always ends here,
	// regardless of ContinueChain.
	ActionOpenWith
)

// PluginResult represents what a plugin wants to happen with the URL.
type PluginResult struct {
	// URL is the (possibly modified) URL. Ignored when Action is ActionBlock.
	URL string

	// Action tells the host app what to do next.
	Action PluginAction

	// Message is shown to the user when Action is ActionBlock or ActionWarn.
	Message string

	// Browsers lists the names of configured browser entries to open the URL with
	// when Action is ActionOpenWith. Ignored for other actions.
	Browsers []string

	// ContinueChain indicates whether subsequent plugins should still run.
	// Default (false) means stop the chain when Action is not ActionContinue.
	// When Action is ActionContinue, the chain always continues regardless of this field.
	// When Action is ActionOpenWith, the chain always stops regardless of this field.
	ContinueChain bool
}

// PluginSettingType describes the data type of a plugin configuration setting.
type PluginSettingType int

const (
	SettingTypeString       PluginSettingType = iota // free-form string
	SettingTypeBool                                  // boolean toggle
	SettingTypeInt                                   // integer number
	SettingTypeDuration                              // Go duration string (e.g. "5s", "168h")
	SettingTypeStringList                            // list of strings
	SettingTypeChoice                                // one of the values in Options
	SettingTypeKeyValueList                          // list of {key, value} pairs (rendered as two-column table)
)

// PluginSettingDescriptor tells the host application (and eventually the GUI)
// how to render and validate a configuration field for a plugin.
type PluginSettingDescriptor struct {
	// Key is the JSON key in the plugin's settings map
	Key string

	// Label is a human-readable label for the setting
	Label string

	// Description provides additional context (tooltip / help text)
	Description string

	// Type indicates what kind of value this setting holds
	Type PluginSettingType

	// Default is the default value if not configured
	Default interface{}

	// Required indicates whether the setting must be provided
	Required bool

	// Options lists the valid values when Type is SettingTypeChoice
	Options []string

	// KeyField is the JSON field name for the first column when Type is SettingTypeKeyValueList
	KeyField string

	// KeyFieldLabel is the display label for the first column (defaults to KeyField if empty)
	KeyFieldLabel string

	// ValueField is the JSON field name for the second column when Type is SettingTypeKeyValueList
	ValueField string

	// ValueFieldLabel is the display label for the second column (defaults to ValueField if empty)
	ValueFieldLabel string
}

// PluginMetadata describes a plugin to the host application and GUI.
type PluginMetadata struct {
	// Name is the human-readable plugin name (e.g. "Defang", "Sanitize")
	Name string

	// Description is a short description of what the plugin does
	Description string

	// Author is the plugin author's name or handle
	Author string

	// Version is the plugin's version string
	Version string

	// URL is a link to the plugin's documentation or source
	URL string

	// Settings describes all configuration options the plugin accepts
	Settings []PluginSettingDescriptor
}

// Plugin is the interface that all plugins must implement.
type Plugin interface {
	// Metadata returns static information about the plugin, including
	// its name, description, and configurable settings.
	Metadata() PluginMetadata

	// Setup is called once when the plugin is loaded. Returns an error
	// if the plugin cannot initialize (e.g. invalid configuration).
	Setup(serviceProvider PluginServiceProvider, config map[string]interface{}) error

	// ProcessURL is called for each URL before browser matching.
	// The context carries a deadline — plugins must respect it.
	// Returns a PluginResult indicating what should happen next.
	ProcessURL(ctx context.Context, url string) PluginResult

	// Shutdown is called when the application is about to exit.
	// Plugins should use this to finish any background work (e.g. writing files).
	// The context carries a deadline — plugins must return before it expires.
	Shutdown(ctx context.Context)
}

// PluginHealthIssue describes an actionable problem discovered by a plugin.
// Message is currently plain English; plugins do not yet have localization support.
type PluginHealthIssue struct {
	Message string

	// ResetSettingsToDefaults indicates that resetting this plugin's settings to their defaults may resolve the issue.
	ResetSettingsToDefaults bool
}

// PluginHealthChecker is an optional interface for plugins that can check their configuration.
// HealthCheck receives the current saved settings and config folder, without requiring Setup.
// It must be safe to call concurrently with the plugin lifecycle, must not modify settings,
// and must not perform network requests. Return an error if the check cannot be completed.
type PluginHealthChecker interface {
	HealthCheck(config map[string]interface{}, configFolderPath string) ([]PluginHealthIssue, error)
}

// PluginServiceProvider is an interface that provides the logger and settings to the plugin.
// This is passed to the plugin as a dependency during Setup.
type PluginServiceProvider interface {
	GetLogger() *slog.Logger
	GetSettings() *Settings
	GetConfigFolderPath() string
}

// pluginServiceProvider is a struct that implements the PluginServiceProvider interface
type pluginServiceProvider struct {
	logger           *slog.Logger
	Settings         *Settings
	configFolderPath string
}

func (p *pluginServiceProvider) GetLogger() *slog.Logger {
	return p.logger
}

func (p *pluginServiceProvider) GetSettings() *Settings {
	return p.Settings
}

func (p *pluginServiceProvider) GetConfigFolderPath() string {
	return p.configFolderPath
}

func NewPluginServiceProvider(logger *slog.Logger, settings *Settings, configFolderPath string) PluginServiceProvider {
	return &pluginServiceProvider{logger: logger, Settings: settings, configFolderPath: configFolderPath}
}
