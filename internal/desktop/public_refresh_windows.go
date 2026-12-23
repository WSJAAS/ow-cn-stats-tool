// SPDX-License-Identifier: GPL-3.0-only

package desktop

import "time"

const publicTimer = 17

// This clock only checks the age of the open public page. No player query,
// translation or off-screen month is started from it. The window dispatcher
// consumes timers once; leaving the reader stops rearming this one.
func (u *nativeUI) armPublicRefresh() {
	if u.a.ready && (u.panel == "patches" || u.panel == "guide" && u.guide.hero.Key != "") {
		u.timer(publicTimer, uintptr(time.Minute.Milliseconds()))
	}
}

func (u *nativeUI) recheckPublic() {
	if u.a.quitting || u.a.minimized || u.a.mini {
		return
	}
	switch u.panel {
	case "guide":
		if u.guide.hero.Key == "" {
			return
		}
		if u.guide.tab == "changes" {
			u.updateGuideMonth(false)
		} else {
			u.loadGuide(false)
		}
	case "patches":
		if !u.patches.loading && !u.patches.translating {
			u.patches.keepSelection = true
			u.updatePatchReader(false)
		}
	default:
		return
	}
	u.armPublicRefresh()
}

// Avoid repeating requests while the app is hidden, minimized or inactive.
// WM_ACTIVATE schedules a check on return. A private desktop can have an
// active window without a system foreground window. Never override a
// different foreground HWND with our thread's local active window.
func (u *nativeUI) checkVisiblePublicPage() {
	if !u.a.ready || !shown(u.a.hwnd) {
		return
	}
	foreground := first(user.NewProc("GetForegroundWindow").Call())
	if foreground == 0 {
		foreground = first(user.NewProc("GetActiveWindow").Call())
	}
	if foreground == u.a.hwnd {
		u.recheckPublic()
	}
}

func checkedTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	local := at.Local()
	if local.Format(time.DateOnly) == time.Now().Format(time.DateOnly) {
		return local.Format("15:04")
	}
	return local.Format("01-02 15:04")
}
