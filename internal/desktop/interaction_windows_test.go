package desktop

import (
	"errors"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/config"
)

func pressKey(a *App, key uintptr) error {
	return onUI(a, func() error {
		h := first(getFocus.Call())
		if h == 0 {
			h = a.hwnd
		}
		if first(procPost.Call(h, 0x100, key, 0)) == 0 {
			return errors.New("PostMessage failed")
		}
		return nil
	})
}

func wheelToEnd(a *App) error {
	return onUI(a, func() error {
		sendMessage.Call(a.hwnd, 0x20a, uintptr(uint32(65536-120*30)<<16), 0)
		return nil
	})
}

func TestWin32BodyIgnoresKeys(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		if err := nativeWait(a, "query editor", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			setFocus.Call(a.hwnd)
			for _, key := range []uintptr{9, 13, 27, 32, 33, 34, 35, 36, 38, 40, 0x74, 'K', '1'} {
				for _, msg := range []uint32{0x100, 0x104} {
					if u.key(&winMessage{Hwnd: a.hwnd, Msg: msg, W: key}) {
						return errors.New("non-edit keyboard message intercepted")
					}
				}
			}
			if u.focused() != "" || u.panel != "" || u.scroll != 0 {
				return errors.New("keyboard changed idle window")
			}
			u.focus("query")
			e := u.edits["query"]
			e.composing = true
			defer func() { e.composing = false }()
			if u.key(&winMessage{Hwnd: e.h, Msg: 0x100, W: 13}) {
				return errors.New("IME Enter intercepted")
			}
			return nil
		})
	})
}

func TestWin32SearchAndSettings(t *testing.T) {
	for _, action := range []string{"one-click", "tab", "draft", "escape"} {
		t.Run(action, func(t *testing.T) {
			nativeRun(t, nil, mockReports{}, func(a *App) error {
				ui := a.main.(*nativeUI)
				click := func(id string) error { return onUI(a, func() error { return nativeClick(ui, id) }) }
				if err := nativeWait(a, "query edit", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
					return err
				}
				if action == "draft" {
					if err := click("settings"); err != nil {
						return err
					}
					if err := click("preferences"); err != nil {
						return err
					}
					if err := nativeWait(a, "preference editors", func(u *nativeUI) bool {
						return u.panel == "preferences" && u.edits["keyMain"] != nil && u.edits["keyMini"] != nil
					}); err != nil {
						return err
					}
					if err := onUI(a, func() error { ui.setValue("keyMain", "Ctrl+Alt+H"); ui.setValue("keyMini", "Ctrl+Shift+M"); return nil }); err != nil {
						return err
					}
					for _, id := range []string{"reduceMotion", "settings", "logs", "settings", "ai", "panelClose", "preferences"} {
						if err := click(id); err != nil {
							return err
						}
					}
					return onUI(a, func() error {
						user.NewProc("UpdateWindow").Call(a.hwnd)
						if ui.panel != "preferences" || ui.value("keyMain") != "Ctrl+Alt+H" || ui.value("keyMini") != "Ctrl+Shift+M" || !ui.draft.ReduceMotion || a.prefs != config.Default() {
							return errors.New("visiting logs or AI discarded or saved a preference draft")
						}
						return nil
					})
				}
				const q = "飞行员＃１２３４ 北港夜航#12567"
				if err := onUI(a, func() error {
					ui.focus("query")
					ui.setValue("query", q)
					if action == "escape" {
						// Queue delivery of suggestions after Escape, in the same UI turn.
						ui.lookup(false)
						seq := ui.lookupSeq
						ui.key(&winMessage{Hwnd: ui.edits["query"].h, Msg: 0x100, W: 27})
						if seq == ui.lookupSeq || ui.results {
							return errors.New("Escape left a live lookup")
						}
					}
					return nil
				}); err != nil || action == "escape" {
					return err
				}
				if err := nativeWait(a, "two candidates", func(u *nativeUI) bool { return u.results && len(u.candidates) == 2 }); err != nil {
					return err
				}
				if action == "tab" {
					if err := pressKey(a, 9); err != nil {
						return err
					}
					return onUI(a, func() error {
						if ui.results || ui.focused() != "" {
							return errors.New("Tab did not leave the single search editor")
						}
						return nil
					})
				}
				if err := click("settings"); err != nil {
					return err
				}
				if err := onUI(a, func() error {
					if ui.panel != "settings" || ui.results {
						return errors.New("first click swallowed")
					}
					return nil
				}); err != nil {
					return err
				}
				if err := click("panelClose"); err != nil {
					return err
				}
				return nativeWait(a, "return to draft", func(u *nativeUI) bool { return u.value("query") == q })
			})
		})
	}
}

// The second page fails once. Keep the first page visible and retry the same
// request, even when its original button is at the very bottom of the list.
type flakyPage struct{ requests atomic.Int32 }

func (f *flakyPage) RoundTrip(r *http.Request) (*http.Response, error) {
	if path.Base(r.URL.Path) == "queryMatchList" && r.URL.Query().Get("page") == "2" && f.requests.Add(1) == 1 {
		return nil, errors.New("offline fixture")
	}
	return mockReports{}.RoundTrip(r)
}

func TestWin32PageRecovery(t *testing.T) {
	wire := &flakyPage{}
	nativeRun(t, nil, wire, func(a *App) error {
		ui := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(ui, id) }) }
		if err := click("manual"); err != nil {
			return err
		}
		if err := nativeWait(a, "login controls", func(u *nativeUI) bool { return u.edits["role"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			ui.setValue("role", "12345")
			ui.setValue("token", "fixture")
			return nativeClick(ui, "loginSubmit")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "first page", func(u *nativeUI) bool { return len(u.rows) == 9 }); err != nil {
			return err
		}
		if err := onUI(a, func() error { ui.mx = 360; ui.my = 180; return nil }); err != nil {
			return err
		}
		if err := wheelToEnd(a); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if ui.scroll == 0 || ui.scroll != ui.maxScroll {
				return errors.New("wheel did not reach the last match")
			}
			return nativeClick(ui, "next")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "failed page", func(u *nativeUI) bool { return u.reportError != "" && !u.listBusy }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if ui.page != 1 || len(ui.rows) != 9 || ui.scroll == 0 || !strings.Contains(ui.reportError, "2") || !slices.ContainsFunc(ui.hits, func(t target) bool { return t.id == "retry" && t.h >= 24 }) {
				return errors.New("page 2 retry or original rows missing at bottom")
			}
			return nativeShot(ui, "page-error")
		}); err != nil {
			return err
		}
		if err := click("retry"); err != nil {
			return err
		}
		if err := nativeWait(a, "retry page 2", func(u *nativeUI) bool { return wire.requests.Load() == 2 && u.end && u.reportError == "" }); err != nil {
			return err
		}
		if err := onUI(a, func() error { ui.focus("query"); ui.setValue("query", "新玩家#54321"); return nil }); err != nil {
			return err
		}
		if err := pressKey(a, 27); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			ui.refresh()
			// Force all three clicks before the profile can be delivered.
			for _, mode := range []string{"leisure", "sport", "leisure"} {
				if err := nativeClick(ui, "mode-"+mode); err != nil {
					return err
				}
				if ui.targetMode() != mode || ui.mode != "sport" {
					return errors.New("mode intent and current rows disagree")
				}
			}
			return nil
		}); err != nil {
			return err
		}
		return nativeWait(a, "refresh preserves draft", func(u *nativeUI) bool {
			return !u.profileBusy && !u.listBusy && u.mode == "leisure" && u.value("query") == "新玩家#54321"
		})
	})
}

// The standard build opens the official site only under the existing opt-in.
// No real sign-in is submitted. The manual form is backed by mockReports.
func TestWin32ResumeSearch(t *testing.T) {
	if supportsScan && os.Getenv("OW_TEST_SIGNIN_PAGE") != "1" {
		t.Skip("需允许启动官网扫码面板")
	}
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := nativeWait(a, "search field", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.focus("query")
			u.setValue("query", "北港夜航#12567 海上来风＃８２８２")
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "two distinct players", func(u *nativeUI) bool { return len(u.candidates) == 2 }); err != nil {
			return err
		}
		for _, key := range []uintptr{40, 40, 13} {
			if err := pressKey(a, key); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "selected player", func(u *nativeUI) bool { return u.loginTarget != nil && u.loginTarget.Name == "海上来风#8282" }); err != nil {
			return err
		}
		if supportsScan {
			if err := onUI(a, func() error { return nativeClick(u, "manual") }); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "manual form", func(u *nativeUI) bool { return u.edits["role"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.setValue("role", "12345")
			u.setValue("token", "fixture")
			return nativeClick(u, "loginSubmit")
		}); err != nil {
			return err
		}
		return nativeWait(a, "resume submitted player, not owner", func(u *nativeUI) bool {
			return u.signedIn && u.profile != nil && u.profile.Player.ID == "45678" && u.account == "北港夜航#12567" && len(u.rows) > 0 && u.query == "" && u.loginTarget == nil
		})
	})
}
