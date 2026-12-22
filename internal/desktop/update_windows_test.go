// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/update"
)

func TestUpdateReminderLifecycle(t *testing.T) {
	var s updateState
	s.finish("", errors.New("sensitive transport detail"))
	if s.showBanner() || s.failure == "" || strings.Contains(s.failure, "sensitive") {
		t.Fatalf("network error escaped into a reminder: %+v", s)
	}
	s.finish("v1.2.0", nil)
	if !s.showBanner() || s.failure != "" {
		t.Fatal("missing reminder after retry")
	}
	s.dismissed = s.latest
	s.finish("v1.2.0", nil)
	if s.showBanner() {
		t.Fatal("daily poll repeated a dismissed reminder")
	}
	s.finish("v1.3.0", nil)
	if !s.showBanner() {
		t.Fatal("dismissal suppressed a different version")
	}
	s.finish("", update.ErrRateLimited)
	if s.latest != "v1.3.0" || !strings.Contains(s.failure, "GitHub") {
		t.Fatal("rate limit discarded a known version")
	}
	s.finish("", nil)
	if s.showBanner() || s.failure != "" || !s.checked {
		t.Fatal("stale reminder after a successful current-version response")
	}
}

func TestUpdateControlsAtMinimumSize(t *testing.T) {
	u := iconCanvas(t)
	u.a = &App{prefs: config.Default()}
	u.area = region{0, 0, 672, 421}
	u.panel = "about"
	u.updates.finish("v65535.65535.65535", nil)
	u.drawPanel(672, 421)
	u.drawWindowButtons(672)
	for _, id := range []string{"checkUpdate", "autoUpdate", "downloadUpdate", "repo", "issues", "copyRepo", "gallery", "settings"} {
		i := slices.IndexFunc(u.hits, func(v target) bool { return v.id == id })
		if i == -1 {
			t.Fatal("missing", id)
		}
		h := u.hits[i]
		if h.run == nil || h.h < 26 || u.at(h.x+h.w/2, h.y+h.h/2).id != id {
			t.Fatal("unusable control", id)
		}
	}
}

type releaseFixture struct {
	calls     atomic.Int32
	cancelled atomic.Int32
	tags      chan string
}

func (f *releaseFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "api.github.com" {
		return mockReports{}.RoundTrip(req)
	}
	f.calls.Add(1)
	select {
	case <-req.Context().Done():
		f.cancelled.Add(1)
		return nil, req.Context().Err()
	case version := <-f.tags:
		body := fmt.Sprintf(`{"tag_name":%q,"draft":false,"prerelease":false,"assets":[{"name":"OWStats-win-x64.zip","state":"uploaded"}]}`, version)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

// Hold the GitHub reply while using the window. Never invoke the browser.
func TestWin32UpdateReminder(t *testing.T) {
	f := &releaseFixture{tags: make(chan string, 3)}
	nativeRun(t, nil, f, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := nativeWait(a, "startup check", func(u *nativeUI) bool { return u.updates.cancel != nil && f.calls.Load() == 1 }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.checkUpdates(false)
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			return nativeClick(u, "settings")
		}); err != nil {
			return err
		}
		if err := click("about"); err != nil {
			return err
		}
		f.tags <- "v99.0.0"
		if err := nativeWait(a, "update available in about", func(u *nativeUI) bool {
			return u.panel == "about" && u.updates.showBanner() && u.updates.latest == "v99.0.0"
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { return nativeShot(u, "update-about") }); err != nil {
			return err
		}
		if f.calls.Load() != 1 {
			return errors.New("overlapping checks")
		}
		for _, id := range []string{"settings", "panelClose"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := onUI(a, func() error { u.notice = ""; return nativeShot(u, "update-home") }); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("mini"); err != nil {
			return err
		}
		if err := nativeWait(a, "switch from settings to mini with a pending reminder", func(u *nativeUI) bool {
			return a.mini && u.mini && u.panel == "" && u.updates.showBanner()
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { return nativeShot(u, "update-mini") }); err != nil {
			return err
		}
		for _, id := range []string{"miniUpdate", "settings", "panelClose", "dismissUpdate", "settings", "about", "autoUpdate"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "saved opt-out", func(u *nativeUI) bool { return !u.panelBusy && a.prefs.DisableUpdateCheck && !u.updates.showBanner() }); err != nil {
			return err
		}
		if !config.Load(filepath.Join(a.dir, "settings.json")).DisableUpdateCheck {
			return errors.New("auto-check opt-out was not saved")
		}
		if err := onUI(a, func() error {
			u.autoCheckUpdates()
			if u.updates.cancel != nil {
				return errors.New("timer ignored the opt-out")
			}
			return nativeClick(u, "checkUpdate")
		}); err != nil {
			return err
		}
		f.tags <- productVersion()
		return nativeWait(a, "manual check while disabled", func(u *nativeUI) bool {
			return u.updates.cancel == nil && u.updates.latest == "" && u.updates.failure == "" && f.calls.Load() == 2
		})
	})
}

func TestWin32UpdateOptOut(t *testing.T) {
	prefs := config.Default()
	prefs.DisableUpdateCheck = true
	f := &releaseFixture{tags: make(chan string)}
	nativeRun(t, nil, f, func(a *App) error {
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			if u.updates.cancel != nil || f.calls.Load() != 0 {
				return errors.New("unexpected startup request")
			}
			// Exit with a pending manual check. Closing the app must cancel it.
			u.checkUpdates(false)
			return nil
		})
	}, prefs)
}

func TestWin32UpdateDisableDuringRequest(t *testing.T) {
	f := &releaseFixture{tags: make(chan string, 1)}
	nativeRun(t, nil, f, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := nativeWait(a, "pending startup request", func(u *nativeUI) bool {
			return u.updates.cancel != nil && f.calls.Load() == 1
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := nativeClick(u, "settings"); err != nil {
				return err
			}
			if err := nativeClick(u, "preferences"); err != nil {
				return err
			}
			user.NewProc("UpdateWindow").Call(a.hwnd)
			u.setValue("keyMain", "Alt+F9")
			if err := nativeClick(u, "settings"); err != nil {
				return err
			}
			if err := nativeClick(u, "about"); err != nil {
				return err
			}
			return nativeClick(u, "autoUpdate")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "cancelled startup check", func(u *nativeUI) bool {
			return !u.panelBusy && a.prefs.DisableUpdateCheck && u.updates.cancel == nil && f.cancelled.Load() == 1
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if u.updates.checked || u.updates.showBanner() || u.draft.MainKey != "Alt+F9" || a.prefs.MainKey != "" {
				return fmt.Errorf("checked=%t banner=%t draft=%q saved=%q", u.updates.checked, u.updates.showBanner(), u.draft.MainKey, a.prefs.MainKey)
			}
			return nativeClick(u, "checkUpdate")
		}); err != nil {
			return err
		}
		f.tags <- "v98.0.0"
		if err := nativeWait(a, "manual check after cancellation", func(u *nativeUI) bool {
			return u.updates.latest == "v98.0.0" && f.calls.Load() == 2
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := nativeClick(u, "settings"); err != nil {
				return err
			}
			return nativeClick(u, "preferences")
		}); err != nil {
			return err
		}
		return nativeWait(a, "update checks preserve the preference draft", func(u *nativeUI) bool {
			return u.panel == "preferences" && u.value("keyMain") == "Alt+F9" && a.prefs.MainKey == "" && a.prefs.DisableUpdateCheck
		})
	})
}
