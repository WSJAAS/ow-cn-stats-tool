// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

// Deliver a complete mouse gesture to the test HWND only. Let Windows route
// unhandled messages normally so that accidental double navigation is visible.
func sideClick(h, button uintptr) {
	sendMessage.Call(h, 0x020b, button<<16|button<<5, 0)
	sendMessage.Call(h, 0x020c, button<<16, 0)
}

func checkBackButton(u *nativeUI, id string) error {
	user.NewProc("UpdateWindow").Call(u.a.hwnd)
	var left, top, count int
	for _, t := range u.hits {
		if t.id == "panelSurface" {
			left, top = t.x, t.y
		}
		if t.id != id || t.run == nil {
			continue
		}
		count++
		x, y := t.x+t.w/2, t.y+t.h/2
		if t.x > left+48 || t.y > top+32 || u.at(x, y).id != id {
			return fmt.Errorf("%s not reachable at top left of %q: %+v", id, u.panel, t.region)
		}
		r := bounds(u.a.hwnd)
		pos := frameCoords(r.Left+int32(u.px(x)), r.Top+int32(u.px(y)))
		if hit := first(sendMessage.Call(u.a.hwnd, wmNCHitTest, 0, pos)); hit != htClient {
			return fmt.Errorf("%s hit test = %d instead of HTCLIENT", id, hit)
		}
	}
	if count != 1 {
		return fmt.Errorf("expected one %q button on %q, found %d", id, u.panel, count)
	}
	return nil
}

func TestMouseBackSource(t *testing.T) {
	for _, tc := range []struct {
		msg  uint32
		w, l uintptr
		want bool
	}{
		{0x20b, 1 << 16, 0, false},         // press
		{0x20c, 1<<16 | 4, 0, true},        // release with Shift
		{0x20c, 2 << 16, 0, false},         // forward
		{0xac, 1<<16 | htCaption, 0, true}, // integrated drag area
		{0x319, 0, 0x80010000, true},       // child control
		{0x319, 0, 0x80020000, false},
		{0x319, 0, 0x00010000, false}, // keyboard browser key
	} {
		if mouseBack(tc.msg, tc.w, tc.l) != tc.want {
			t.Errorf("message %#x, w=%#x, l=%#x", tc.msg, tc.w, tc.l)
		}
	}
}

func TestWin32BackNavigation(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := nativeWait(a, "home", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		// The profile link should return to its exact scoreboard. Opening a
		// panel above that profile must not discard either level.
		if err := onUI(a, func() error {
			me := store.Player{ID: "100", Name: "测试玩家#1234"}
			peer := store.Player{ID: "200", Name: "测试队友#5678"}
			u.setPlayer(&dashen.Profile{Player: me}, false)
			u.result, u.hero, u.sortKey = "胜", "天使", "finalHit"
			u.detail = &dashen.Detail{Match: dashen.Match{ID: "m1", Map: "花村"}, Team: []dashen.Participant{{Player: me}, {Player: peer}}}
			u.setPlayer(&dashen.Profile{Player: peer}, true)
			u.redraw()
			if err := checkBackButton(u, "back"); err != nil {
				return err
			}
			if err := nativeShot(u, "back-player"); err != nil {
				return err
			}
			if err := nativeClick(u, "settings"); err != nil {
				return err
			}
			if err := nativeClick(u, "ai"); err != nil {
				return err
			}
			if err := checkBackButton(u, "panelClose"); err != nil {
				return err
			}
			sideClick(a.hwnd, 2)
			if u.panel != "ai" {
				return errors.New("forward side button navigated back")
			}
			sideClick(a.hwnd, 1)
			if u.panel != "settings" || u.profile == nil || u.profile.Player.ID != "200" || len(u.stack) != 1 {
				return errors.New("AI back skipped settings or lost the queried player")
			}
			if err := checkBackButton(u, "panelClose"); err != nil {
				return err
			}
			sideClick(a.hwnd, 1)
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "back from settings to peer", func(u *nativeUI) bool {
			return u.panel == "" && u.profile != nil && u.profile.Player.ID == "200" && len(u.stack) == 1 && u.edits["query"] != nil
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			sideClick(u.edits["query"].h, 1)
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "edit child returns to scoreboard", func(u *nativeUI) bool {
			return u.detail != nil && u.detail.ID == "m1" && u.sortKey == "finalHit" && len(u.stack) == 0
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := checkBackButton(u, "scoreClose"); err != nil {
				return err
			}
			// WM_APPCOMMAND, FAPPCOMMAND_MOUSE | APPCOMMAND_BROWSER_BACKWARD.
			sendMessage.Call(a.hwnd, 0x0319, a.hwnd, 0x80010000)
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "one level from scoreboard to filtered list", func(u *nativeUI) bool {
			return u.detail == nil && u.profile != nil && u.profile.Player.ID == "100" && u.result == "胜" && u.hero == "天使"
		}); err != nil {
			return err
		}
		return onUI(a, func() error {
			sideClick(a.hwnd, 1)
			if a.quitting || !shown(a.hwnd) || u.panel != "" || u.profile == nil || u.profile.Player.ID != "100" {
				return errors.New("back from home hid the window or cleared the player")
			}
			return nil
		})
	})
}

func TestWin32NestedBack(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		card := dashen.Profile{Player: store.Player{ID: "735", Name: "离线玩家#1234"}}
		if err := a.backend.SaveArchive(t.Context(), card, "sport", nil, nil); err != nil {
			return err
		}
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		back := func(id, panel string) error {
			if err := onUI(a, func() error {
				if err := checkBackButton(u, id); err != nil {
					return err
				}
				sideClick(a.hwnd, 1)
				return nil
			}); err != nil {
				return err
			}
			return nativeWait(a, "back to "+panel, func(u *nativeUI) bool { return u.panel == panel && !u.panelBusy })
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("preferences"); err != nil {
			return err
		}
		if err := nativeWait(a, "preference editor", func(u *nativeUI) bool { return u.panel == "preferences" && u.edits["keyMain"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.setValue("keyMain", "Alt+F8")
			return nil
		}); err != nil {
			return err
		}
		if err := back("settings", "settings"); err != nil {
			return err
		}
		if err := click("about"); err != nil {
			return err
		}
		if err := click("gallery"); err != nil {
			return err
		}
		if err := back("galleryClose", "about"); err != nil {
			return err
		}
		if err := back("settings", "settings"); err != nil {
			return err
		}
		if err := click("manual"); err != nil {
			return err
		}
		if err := nativeWait(a, "manual editor", func(u *nativeUI) bool { return u.edits["role"] != nil }); err != nil {
			return err
		}
		if err := back("panelClose", "settings"); err != nil {
			return err
		}
		if err := click("privacy"); err != nil {
			return err
		}
		if err := click("archives"); err != nil {
			return err
		}
		if err := nativeWait(a, "archive list", func(u *nativeUI) bool { return !u.panelBusy && len(u.records.people) == 1 }); err != nil {
			return err
		}
		if err := click("archive-735"); err != nil {
			return err
		}
		if err := nativeWait(a, "archive detail", func(u *nativeUI) bool { return !u.panelBusy && u.records.data.Profile.Player.ID == "735" }); err != nil {
			return err
		}
		if err := click("archiveDelete"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if !u.records.confirming {
				return errors.New("missing archive confirmation")
			}
			sideClick(a.hwnd, 1)
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "back cancels deletion only", func(u *nativeUI) bool {
			return !u.records.confirming && !u.records.deleting && u.records.id == "735"
		}); err != nil {
			return err
		}
		if err := back("archiveBack", "archives"); err != nil {
			return err
		}
		if err := nativeWait(a, "archive preserved", func(u *nativeUI) bool {
			return u.records.id == "" && len(u.records.people) == 1 && u.records.people[0].ID == "735"
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { sideClick(a.hwnd, 1); return nil }); err != nil {
			return err
		}
		if err := nativeWait(a, "back to privacy", func(u *nativeUI) bool { return u.panel == "privacy" }); err != nil {
			return err
		}
		if err := back("settings", "settings"); err != nil {
			return err
		}
		if err := click("preferences"); err != nil {
			return err
		}
		if err := nativeWait(a, "nested back preserves the unsaved hotkey", func(u *nativeUI) bool {
			return u.panel == "preferences" && u.value("keyMain") == "Alt+F8" && a.prefs.MainKey == ""
		}); err != nil {
			return err
		}
		if err := back("settings", "settings"); err != nil {
			return err
		}
		return back("panelClose", "")
	})
}
