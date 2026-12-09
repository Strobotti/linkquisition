package main

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
)

// browserFocusHandOffTimeout bounds how long a window stays open after launching a
// browser while waiting for the browser to take the focus.
const browserFocusHandOffTimeout = time.Second

// quitAfterBrowserLaunch quits the app after a browser was launched from one of its
// windows. With a Wayland activation token in play (waitForFocus), it waits until the
// browser has taken the focus: closing right away hands the focus back to the previously
// active window, and on KWin any token that window requests replaces the browser's, so
// the browser only flashes in the taskbar (https://bugs.kde.org/show_bug.cgi?id=529833).
func quitAfterBrowserLaunch(fapp fyne.App, waitForFocus bool) {
	if !waitForFocus {
		fyne.Do(fapp.Quit)
		return
	}

	quitOnceFocusLeaves(
		func(onFocusLost func()) {
			fyne.Do(func() { fapp.Lifecycle().SetOnExitedForeground(onFocusLost) })
		},
		func() { fyne.Do(fapp.Quit) },
		browserFocusHandOffTimeout,
	)
}

// quitOnceFocusLeaves calls quit once, when the focus-lost callback registered through
// setOnFocusLost fires or after wait, whichever comes first. quit runs on its own
// goroutine, never inside the focus callback.
func quitOnceFocusLeaves(setOnFocusLost func(func()), quit func(), wait time.Duration) {
	var once sync.Once
	quitOnce := func() { once.Do(func() { go quit() }) }

	setOnFocusLost(quitOnce)
	time.AfterFunc(wait, quitOnce)
}
