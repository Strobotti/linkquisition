package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/strobotti/linkquisition"
	"github.com/strobotti/linkquisition/internal/i18n"
)

const logDirPerms = 0755
const logFilePerms = 0644
const maxLogFileSize = 1 << 20 // 1 MB
const pluginExtension = ".so"

type Application struct {
	Fapp            fyne.App
	BrowserService  linkquisition.BrowserService
	SettingsService linkquisition.SettingsService

	Logger  *slog.Logger
	plugins []linkquisition.Plugin
}

// applyTheme configures the Fyne app theme based on the user's ui.theme setting.
// "system" (or empty) uses the OS default; "dark" and "light" force the variant.
func applyTheme(fapp fyne.App, settingsService linkquisition.SettingsService) {
	settings := settingsService.GetSettings()

	switch settings.Ui.GetTheme() {
	case linkquisition.ThemeDark:
		fapp.Settings().SetTheme(theme.DarkTheme())
	case linkquisition.ThemeLight:
		fapp.Settings().SetTheme(theme.LightTheme())
	case linkquisition.ThemeSystem:
		// Fyne follows the OS by default — no action needed.
	}
}

func setupLogger(settingsService linkquisition.SettingsService) *slog.Logger {
	fallbackLog := slog.New(slog.NewTextHandler(os.Stdout, nil))
	settings := settingsService.GetSettings()

	// ensure the path to the log file exists
	if err := os.MkdirAll(settingsService.GetLogFolderPath(), logDirPerms); err != nil {
		fmt.Printf("error creating log folder: %v\n", err)

		return fallbackLog
	}

	var logWriter io.Writer
	var err error

	if logWriter, err = os.OpenFile(settingsService.GetLogFilePath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, logFilePerms); err != nil {
		fmt.Printf("error opening log file for writing: %v\n", err)

		return fallbackLog
	}

	logLevel := settings.LogLevel
	if logLevelOverride != "" {
		logLevel = logLevelOverride
	}

	logHandlerOpts := &slog.HandlerOptions{
		Level: linkquisition.MapSettingsLogLevelToSlog(
			logLevel,
		),
	}

	return slog.New(slog.NewTextHandler(logWriter, logHandlerOpts))
}

// NewApplication creates the shared Fyne application around platform-specific services.
func NewApplication() *Application {
	app.SetMetadata(fyne.AppMetadata{
		ID:         "com.strobotti.linkquisition",
		Name:       "Linkquisition",
		Migrations: map[string]bool{"fyneDo": true},
	})

	fapp := app.New()
	browserService, settingsService := newPlatformServices()
	applyTheme(fapp, settingsService)

	logger := setupLogger(settingsService)
	plugins := loadApplicationPlugins(settingsService, logger)

	return &Application{
		Fapp:            fapp,
		BrowserService:  browserService,
		SettingsService: settingsService,
		Logger:          logger,
		plugins:         plugins,
	}
}

// rotateLogFile checks the log file size and rotates it if it exceeds the threshold.
// Keeps at most one backup (linkquisition.log.1).
func rotateLogFile(settingsService linkquisition.SettingsService) error {
	logPath := settingsService.GetLogFilePath()

	info, err := os.Stat(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // file doesn't exist yet, nothing to rotate
		}

		return fmt.Errorf("stat log file: %w", err)
	}

	if info.Size() < maxLogFileSize {
		return nil
	}

	backupPath := logPath + ".1"
	if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove old log backup: %w", err)
	}

	if err := os.Rename(logPath, backupPath); err != nil {
		return fmt.Errorf("rotate log file: %w", err)
	}

	return nil
}

// processPlugins runs the URL through all plugins and returns the final result.
// The returned URL is the (possibly modified) URL; Action and Message describe
// what the host should do next.
func (a *Application) processPlugins(ctx context.Context, urlToOpen string) linkquisition.PluginResult {
	for _, plug := range a.plugins {
		result := plug.ProcessURL(ctx, urlToOpen)

		switch result.Action {
		case linkquisition.ActionBlock:
			return linkquisition.PluginResult{URL: result.URL, Action: linkquisition.ActionBlock, Message: result.Message}
		case linkquisition.ActionWarn:
			return linkquisition.PluginResult{URL: result.URL, Action: linkquisition.ActionWarn, Message: result.Message}
		case linkquisition.ActionOpenDirect:
			return linkquisition.PluginResult{URL: result.URL, Action: linkquisition.ActionOpenDirect}
		case linkquisition.ActionOpenWith:
			return linkquisition.PluginResult{URL: result.URL, Action: linkquisition.ActionOpenWith, Browsers: result.Browsers}
		case linkquisition.ActionContinue:
			urlToOpen = result.URL
		}

		// For non-continue actions, stop the chain unless explicitly told to continue
		if result.Action != linkquisition.ActionContinue && !result.ContinueChain {
			break
		}
	}

	return linkquisition.PluginResult{URL: urlToOpen, Action: linkquisition.ActionContinue}
}

// RunGUI launches the GUI mode of the application. If urlToOpen is empty, the
// configurator is shown; otherwise the browser picker handles the URL.
func (a *Application) RunGUI(ctx context.Context, urlToOpen string) error {
	defer a.shutdownPlugins(ctx)

	stopOnCancel := context.AfterFunc(ctx, func() {
		fyne.Do(a.Fapp.Quit)
	})
	defer stopOnCancel()

	// Initialize localization before any UI strings are used
	i18n.Init(a.SettingsService.GetSettings().Locale)

	if urlToOpen == "" {
		a.Logger.Debug("Starting configurator (no URL argument)")

		// Start watching for URLs arriving via platform events (macOS Apple Events)
		// while the configurator is open.
		watchCtx, watchCancel := context.WithCancel(ctx)
		watchDone := a.startURLWatcher(watchCtx)
		defer func() {
			watchCancel()
			<-watchDone
		}()

		configurator := NewConfigurator(a.Fapp, a.BrowserService, a.SettingsService, a.Logger)
		configurator.Run()

		a.Logger.Debug("Configurator closed")

		return nil
	}

	// Rotate the log file if it has grown too large. Deferred so it runs as one
	// of the last things before the process exits in the URL-opening path.
	defer func() {
		if err := rotateLogFile(a.SettingsService); err != nil {
			a.Logger.Warn("Failed to rotate log file", "error", err)
		}
	}()

	a.Logger.Debug(fmt.Sprintf("Starting linkquisition with input: %#q", urlToOpen))

	processCtx, cancel := context.WithTimeout(ctx, pluginProcessTimeout)
	defer cancel()

	result := a.processPlugins(processCtx, urlToOpen)
	processedURL := result.URL

	switch result.Action {
	case linkquisition.ActionBlock:
		a.showBlockDialog(result.Message)
		return nil
	case linkquisition.ActionWarn:
		a.showWarnDialog(processedURL, result.Message)
		return nil
	case linkquisition.ActionOpenDirect:
		return a.openInFirstBrowser(processedURL)
	case linkquisition.ActionOpenWith:
		return a.openWithPluginBrowsers(ctx, processedURL, result.Browsers)
	case linkquisition.ActionContinue:
		// normal flow: match against browser rules or show picker
	}

	return a.openWithBrowserOrPicker(ctx, processedURL)
}

// showBlockDialog displays a blocking dialog and exits without opening any URL.
func (a *Application) showBlockDialog(message string) {
	w := a.Fapp.NewWindow(i18n.T("plugin.blocked_title"))
	w.Resize(fyne.NewSize(500, 300)) //nolint:mnd
	w.CenterOnScreen()

	dialog.ShowInformation(
		i18n.T("plugin.blocked_title"),
		message,
		w,
	)

	w.ShowAndRun()
}

// showWarnDialog displays a warning dialog with "Open anyway" and "Cancel" options.
// Cancel is visually highlighted (primary) and is the default action.
// Enter and Escape both dismiss without opening.
func (a *Application) showWarnDialog(urlToOpen, message string) {
	w := a.Fapp.NewWindow(i18n.T("plugin.warning_title"))
	w.Resize(fyne.NewSize(500, 300)) //nolint:mnd
	w.CenterOnScreen()

	cancelBtn := widget.NewButton(i18n.T("plugin.warn_cancel"), func() {
		a.Fapp.Quit()
	})
	cancelBtn.Importance = widget.HighImportance

	proceedBtn := widget.NewButton(i18n.T("plugin.warn_proceed"), func() {
		if err := a.openInFirstBrowser(urlToOpen); err != nil {
			a.Logger.Error("Failed to open URL in browser", "url", urlToOpen, "error", err)
		}
		a.Fapp.Quit()
	})
	proceedBtn.Importance = widget.DangerImportance

	msgLabel := widget.NewLabel(message)
	msgLabel.Wrapping = fyne.TextWrapWord

	d := dialog.NewCustomWithoutButtons(
		i18n.T("plugin.warning_title"),
		container.NewBorder(
			nil,
			container.NewHBox(layout.NewSpacer(), proceedBtn, cancelBtn),
			nil,
			nil,
			msgLabel,
		),
		w,
	)
	d.Resize(fyne.NewSize(460, 200)) //nolint:mnd
	d.Show()

	// Enter and Escape both cancel (safe default)
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyReturn || ev.Name == fyne.KeyEscape {
			a.Fapp.Quit()
		}
	})
	w.SetCloseIntercept(func() {
		a.Fapp.Quit()
	})

	w.ShowAndRun()
}

// openWithBrowserOrPicker handles the normal URL opening flow: match rules or show picker.
func (a *Application) openWithBrowserOrPicker(ctx context.Context, urlToOpen string) error {
	var browsers []linkquisition.Browser

	isConfigured, configErr := a.SettingsService.IsConfigured()
	if configErr != nil {
		a.Logger.Warn("configuration error", "error", configErr.Error())
	}

	if isConfigured {
		if browser, matchErr := a.SettingsService.GetSettings().GetMatchingBrowser(urlToOpen); matchErr == nil {
			a.Logger.Debug(fmt.Sprintf("found a matching browser-rule for browser %#q with URL %#q", browser.Name, urlToOpen))
			if a.BrowserService.OpenUrlWithBrowser(urlToOpen, browser) == nil {
				return nil
			}
		}
		browsers = a.SettingsService.GetSettings().GetSelectableBrowsers()
	} else {
		var err error
		if browsers, err = a.BrowserService.GetAvailableBrowsers(); err != nil {
			return err
		}
		a.Logger.Warn("browsers not configured, falling back to system settings")
	}

	bp := NewBrowserPicker(a.Fapp, a.BrowserService, browsers, a.SettingsService, a.Logger, a.collectUIHooks())
	return bp.Run(ctx, urlToOpen)
}

// resolvePluginBrowsers looks up the browser names selected by a plugin
// (ActionOpenWith) in the settings and logs the ones that are not configured.
func (a *Application) resolvePluginBrowsers(names []string) []linkquisition.Browser {
	found, missing := a.SettingsService.GetSettings().GetBrowsersByName(names)
	if len(missing) > 0 {
		a.Logger.Warn("plugin requested unknown browser", "browsers", missing)
	}

	return found
}

// openWithPluginBrowsers handles ActionOpenWith: a single configured browser opens
// the URL directly, several limit the picker to those browsers, and none falls back
// to the normal flow (rules, then picker).
func (a *Application) openWithPluginBrowsers(ctx context.Context, urlToOpen string, names []string) error {
	found := a.resolvePluginBrowsers(names)

	switch len(found) {
	case 0:
		return a.openWithBrowserOrPicker(ctx, urlToOpen)
	case 1:
		if !a.openWithPluginBrowser(urlToOpen, &found[0]) {
			return a.openWithBrowserOrPicker(ctx, urlToOpen)
		}

		return nil
	default:
		bp := NewBrowserPicker(a.Fapp, a.BrowserService, found, a.SettingsService, a.Logger, a.collectUIHooks())

		return bp.WithoutRememberChoice().Run(ctx, urlToOpen)
	}
}

// openWithFirstPluginBrowser opens the URL with the first configured plugin-selected
// browser, without a picker (used where no picker can be shown, e.g. while the macOS
// configurator is open). It returns false when nothing was opened.
func (a *Application) openWithFirstPluginBrowser(urlToOpen string, names []string) bool {
	found := a.resolvePluginBrowsers(names)

	return len(found) > 0 && a.openWithPluginBrowser(urlToOpen, &found[0])
}

// openWithPluginBrowser launches a plugin-selected browser and logs a failure.
func (a *Application) openWithPluginBrowser(urlToOpen string, browser *linkquisition.Browser) bool {
	a.Logger.Debug(fmt.Sprintf("opening URL %#q with plugin-selected browser %#q", urlToOpen, browser.Name))

	if err := a.BrowserService.OpenUrlWithBrowser(urlToOpen, browser); err != nil {
		a.Logger.Warn("failed to open URL with plugin-selected browser", "browser", browser.Name, "url", urlToOpen, "error", err)

		return false
	}

	return true
}

func (a *Application) shutdownPlugins(parent context.Context) {
	if len(a.plugins) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), pluginShutdownTimeout)
	defer cancel()

	var wg sync.WaitGroup
	for _, plug := range a.plugins {
		wg.Add(1)
		go func(p linkquisition.Plugin) {
			defer wg.Done()
			p.Shutdown(ctx)
		}(plug)
	}

	shutdownDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
	case <-ctx.Done():
		a.Logger.Warn("Plugin shutdown timed out", "error", ctx.Err())
	}
}

// collectUIHooks returns all loaded plugins that implement the PluginUIHook interface.
func (a *Application) collectUIHooks() []linkquisition.PluginUIHook {
	var hooks []linkquisition.PluginUIHook
	for _, plug := range a.plugins {
		if hook, ok := plug.(linkquisition.PluginUIHook); ok {
			hooks = append(hooks, hook)
		}
	}
	return hooks
}

func (a *Application) openInFirstBrowser(urlToOpen string) error {
	var browsers []linkquisition.Browser

	if isConfigured, _ := a.SettingsService.IsConfigured(); isConfigured {
		browsers = a.SettingsService.GetSettings().GetSelectableBrowsers()
	} else {
		var err error
		if browsers, err = a.BrowserService.GetAvailableBrowsers(); err != nil {
			return err
		}
	}

	if len(browsers) == 0 {
		a.Logger.Error("no browsers available to open URL", "url", urlToOpen)
		return fmt.Errorf("no browsers available")
	}

	a.Logger.Debug(fmt.Sprintf("opening URL in first browser: %s", browsers[0].Name), "url", urlToOpen)
	return a.BrowserService.OpenUrlWithBrowser(urlToOpen, &browsers[0])
}
