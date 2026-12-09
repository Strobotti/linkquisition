//go:build linux

package freedesktop

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/alessio/shellescape.v1"

	"github.com/strobotti/linkquisition"
	"github.com/strobotti/linkquisition/internal/browserprofiles"
	"github.com/strobotti/linkquisition/internal/launchenv"
)

var _ linkquisition.BrowserService = (*BrowserService)(nil)

type BrowserService struct {
	XdgService          *XdgService
	DesktopEntryService *DesktopEntryService
	BrowserIconLoader   BrowserIconLoader

	activationMu          sync.Mutex
	activationTokenSource func() string
}

func (b *BrowserService) GetAvailableBrowsers() ([]linkquisition.Browser, error) {
	paths := b.XdgService.GetApplicationPaths()

	if len(paths) == 0 {
		return nil, fmt.Errorf("no valid desktop entry paths found in $XDG_DATA_DIRS")
	}

	var browsers []linkquisition.Browser

	for _, dir := range paths {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".desktop") {
				continue
			}

			path := filepath.Join(dir, entry.Name())

			if !desktopEntryHasCategory(path, "WebBrowser") {
				continue
			}

			// skip Linkquisition as an available browser
			if strings.Contains(entry.Name(), "linkquisition") {
				continue
			}

			desktopEntry, err := b.DesktopEntryService.CreateFromPath(path)
			if err != nil {
				return nil, fmt.Errorf("failed to parse desktop entry %q: %v", path, err)
			}

			browser := linkquisition.Browser{
				Name:     desktopEntry.Name,
				Command:  desktopEntry.Exec,
				IconPath: b.BrowserIconLoader.ResolveIconName(desktopEntry.Icon),
			}
			browsers = appendDetectedProfiles(browsers, &browser)
		}
	}

	return browsers, nil
}

func appendDetectedProfiles(browsers []linkquisition.Browser, browser *linkquisition.Browser) []linkquisition.Browser {
	profiles := browserprofiles.Detect(browser.Name)
	if len(profiles) == 0 {
		return append(browsers, *browser)
	}

	for _, profile := range profiles {
		profiledBrowser := *browser
		profiledBrowser.Name = browser.Name + " — " + profile.Name
		profiledBrowser.ProfileName = profile.Name
		profiledBrowser.ProfilePath = profile.ID
		profiledBrowser.ProfileType = profile.Type
		profiledBrowser.ProfileIsDefault = profile.IsDefault
		browsers = append(browsers, profiledBrowser)
	}
	return browsers
}

func (b *BrowserService) GetDefaultBrowser() (linkquisition.Browser, error) {
	deName, err := b.XdgService.SettingsGet("default-web-browser")
	if err != nil {
		return linkquisition.Browser{}, err
	}

	dePath, err := b.XdgService.GetDesktopEntryPathForFilename(deName)
	if err != nil {
		return linkquisition.Browser{}, err
	}

	desktopEntry, err := b.DesktopEntryService.CreateFromPath(dePath)
	if err != nil {
		return linkquisition.Browser{}, err
	}

	browser := linkquisition.Browser{
		Name:    desktopEntry.Name,
		Command: desktopEntry.Exec,
	}

	return browser, nil
}

func (b *BrowserService) OpenUrlWithDefaultBrowser(url string) error {
	cmd := exec.Command("xdg-open", url)
	cmd.Env = b.launchEnviron(cmd.Environ())

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to open URL %#q with default browser: %v", url, err)
	}

	return nil
}

func (b *BrowserService) OpenUrlWithBrowser(u string, browser *linkquisition.Browser) error {
	u = shellescape.Quote(u)

	command := browser.Command
	if browser.ProfileType == browserprofiles.TypeChromium {
		command = addLaunchArgument(command, "--profile-directory="+shellescape.Quote(browser.ProfilePath))
	}
	if browser.ProfileType == browserprofiles.TypeFirefox {
		command = addLaunchArgument(command, "-P "+shellescape.Quote(browser.ProfileName))
	}
	if browser.PrivateMode {
		privateArgument, ok := browserprofiles.PrivateArgument(browser.Name)
		if !ok {
			return fmt.Errorf("private browsing is not supported for browser %q", browser.Name)
		}
		command = addLaunchArgument(command, privateArgument)
	}
	command = strings.ReplaceAll(command, "%u", u)
	command = strings.ReplaceAll(command, "%U", u)

	// Start rather than Run: browsers that are not yet running stay alive as the main
	// process, and waiting for them would keep the picker open. Browsers that are already
	// running hand the URL off and exit immediately, which is why the picker used to
	// close only in that case.
	cmd := exec.Command("sh", "-c", command)
	cmd.Env = b.launchEnviron(cmd.Environ())
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to open URL %#q with browser %#q: %v", u, browser.Name, err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("failed to release browser process %#q: %v", browser.Name, err)
	}

	return nil
}

func addLaunchArgument(command, argument string) string {
	for _, placeholder := range []string{"%u", "%U"} {
		if strings.Contains(command, placeholder) {
			return strings.Replace(command, placeholder, argument+" "+placeholder, 1)
		}
	}
	return command + " " + argument
}

func (b *BrowserService) AreWeTheDefaultBrowser() bool {
	value, err := b.XdgService.SettingsCheck("default-web-browser", "linkquisition.desktop")
	if err != nil {
		return false
	}

	return value == "yes"
}

func (b *BrowserService) MakeUsTheDefaultBrowser() error {
	err := b.XdgService.SettingsSet("default-web-browser", "linkquisition.desktop")
	if err != nil {
		return fmt.Errorf("failed to set Linkquisition as the default browser: %v", err)
	}

	return nil
}

func (b *BrowserService) SetDefaultBrowser(browser *linkquisition.Browser) error {
	return b.XdgService.SettingsSet("default-web-browser", browser.Name)
}

func (b *BrowserService) NewBrowser(command string) (linkquisition.Browser, error) {
	browser := linkquisition.Browser{
		Command: command,
	}

	dePath, err := b.XdgService.GetDesktopEntryPathForBinary(command)
	if err != nil {
		return browser, fmt.Errorf("failed to find desktop entry for binary %q: %v", command, err)
	}

	desktopEntry, err := b.DesktopEntryService.CreateFromPath(dePath)
	if err != nil {
		return browser, fmt.Errorf("failed to parse desktop entry for binary %q: %v", command, err)
	}

	browser.Name = desktopEntry.Name

	return browser, nil
}

// GetIconForBrowser returns the icon for the given browser
func (b *BrowserService) GetIconForBrowser(browser *linkquisition.Browser) ([]byte, error) {
	return b.BrowserIconLoader.LoadIcon(browser)
}

// desktopEntryHasCategory checks if a .desktop file contains the given category
// by scanning the Categories= line without fully parsing the file.
func desktopEntryHasCategory(path, category string) bool { //nolint:unparam // keeping param for testability
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	prefix := "Categories="
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, prefix) {
			return strings.Contains(line, category)
		}
	}
	return false
}

// SetActivationTokenSource registers a function that returns a fresh activation token
// for the next launched browser, e.g. one requested from the Wayland compositor for
// the picker window. An empty token keeps the one Linkquisition was started with.
func (b *BrowserService) SetActivationTokenSource(source func() string) {
	b.activationMu.Lock()
	defer b.activationMu.Unlock()

	b.activationTokenSource = source
}

// launchEnviron returns the environment for a launched browser: the inherited one
// without Linkquisition's own instance specific variables, carrying a fresh activation
// token when one is available.
func (b *BrowserService) launchEnviron(environ []string) []string {
	environ = launchenv.SanitizeEnviron(environ)

	b.activationMu.Lock()
	source := b.activationTokenSource
	b.activationMu.Unlock()

	if source == nil {
		return environ
	}

	return launchenv.WithActivationToken(environ, source())
}
