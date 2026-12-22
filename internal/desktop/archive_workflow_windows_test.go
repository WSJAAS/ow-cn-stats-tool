// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

// Use the native window and the temporary databases created by nativeRun.
// Only mockReports supplies player data. Never capture a credential form.
func TestWin32ArchiveWorkflow(t *testing.T) {
	prefs := config.Default()
	prefs.Theme = "light"
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		shot := func(name string) error { return onUI(a, func() error { return nativeShot(u, name) }) }
		edit := func(id, value string) error {
			return onUI(a, func() error {
				if u.edits[id] == nil {
					return fmt.Errorf("missing edit %s", id)
				}
				u.setValue(id, value)
				return nil
			})
		}
		list := func(count int) error {
			return nativeWait(a, "archive list", func(u *nativeUI) bool {
				return u.panel == "archives" && !u.panelBusy && u.edits["archiveName"] != nil && len(u.records.people) == count
			})
		}
		card := func(id string, total int) error {
			return nativeWait(a, "archive card "+id, func(u *nativeUI) bool {
				page := u.records.data
				return u.panel == "archives" && u.edits["archiveMatch"] != nil && page.Profile.Player.ID == id && page.Total == total && len(page.Matches) == total
			})
		}
		ready := func(id string) error {
			return nativeWait(a, "all rows for "+id, func(u *nativeUI) bool {
				return u.panel == "" && u.profile != nil && u.profile.Player.ID == id && !u.listBusy && len(u.rows) == 9 && !slices.ContainsFunc(u.rows, func(row reportRow) bool { return row.pending || row.failed })
			})
		}
		if err := click("manual"); err != nil {
			return err
		}
		if err := nativeWait(a, "manual login", func(u *nativeUI) bool { return u.edits["token"] != nil }); err != nil {
			return err
		}
		if err := edit("role", "12345"); err != nil {
			return err
		}
		if err := edit("token", "fixture"); err != nil {
			return err
		}
		if err := click("loginSubmit"); err != nil {
			return err
		}
		if err := ready("12345"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("archives"); err != nil {
			return err
		}
		if err := list(1); err != nil {
			return err
		}
		if err := click("archive-12345"); err != nil {
			return err
		}
		if err := card("12345", 9); err != nil {
			return err
		}
		if err := shot("archive-detail"); err != nil {
			return err
		}
		// Both edit controls must filter without a synthetic click or Enter.
		if err := edit("archiveMatch", "天使"); err != nil {
			return err
		}
		if err := card("12345", 3); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			for _, row := range u.records.data.Matches {
				if row.Hero != "天使" || row.Mode != "sport" {
					return fmt.Errorf("unexpected match %s in hero results", row.ID)
				}
			}
			return nativeShot(u, "archive-filter")
		}); err != nil {
			return err
		}
		if err := click("archiveBack"); err != nil {
			return err
		}
		if err := list(1); err != nil {
			return err
		}
		if err := edit("archiveName", "不存在的昵称"); err != nil {
			return err
		}
		if err := list(0); err != nil {
			return err
		}
		if err := edit("archiveName", "北港"); err != nil {
			return err
		}
		if err := list(1); err != nil {
			return err
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		if err := nativeWait(a, "archive list returns to settings", func(u *nativeUI) bool {
			return u.panel == "settings" && u.edits["archiveName"] == nil
		}); err != nil {
			return err
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		if err := ready("12345"); err != nil {
			return err
		}
		if err := click("detail-0"); err != nil {
			return err
		}
		if err := nativeWait(a, "scoreboard", func(u *nativeUI) bool { return u.detail != nil }); err != nil {
			return err
		}
		if err := click("chain-45678"); err != nil {
			return err
		}
		if err := ready("45678"); err != nil {
			return err
		}
		if err := click("saveArchive"); err != nil {
			return err
		}
		if err := nativeWait(a, "manual save", func(u *nativeUI) bool { return !u.savingArchive }); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("archives"); err != nil {
			return err
		}
		if err := list(2); err != nil {
			return err
		}
		if err := shot("archive-list"); err != nil {
			return err
		}
		if err := click("archive-45678"); err != nil {
			return err
		}
		if err := card("45678", 9); err != nil {
			return err
		}
		if err := click("archiveDelete"); err != nil {
			return err
		}
		if err := shot("archive-delete"); err != nil {
			return err
		}
		if err := click("archiveCancel"); err != nil {
			return err
		}
		if err := card("45678", 9); err != nil {
			return err
		}
		if err := click("archiveDelete"); err != nil {
			return err
		}
		if err := click("archiveConfirm"); err != nil {
			return err
		}
		if err := list(1); err != nil {
			return err
		}
		return onUI(a, func() error {
			if survivor := u.records.people[0]; survivor.ID != "12345" || survivor.Count != 9 {
				return fmt.Errorf("unexpected surviving archive: %+v", survivor)
			}
			if u.profile == nil || u.profile.Player.ID != "45678" || len(u.rows) != 9 {
				return fmt.Errorf("archive deletion changed live report")
			}
			return nil
		})
	}, prefs)
}

func TestWin32OfflineArchive(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		card := dashen.Profile{Player: store.Player{ID: "735", Name: "离线记录#1234"}, Roles: []dashen.Role{{Key: "dps", Current: "黄金 1", Peak: "白金 3"}}}
		var rows []dashen.Match
		for i := 0; i < archive.PageSize+1; i++ {
			rows = append(rows, dashen.Match{ID: fmt.Sprintf("m%02d", i), Map: "花村", RoleType: "tank", Result: "平", Stats: dashen.Stats{Hero: "温斯顿", Kill: "0", Death: "2", Assist: "1", FinalHit: "0"}})
		}
		if err := a.backend.SaveArchive(t.Context(), card, "sport", rows, nil); err != nil {
			return err
		}
		if err := a.backend.SaveArchive(t.Context(), card, "leisure", []dashen.Match{{ID: "m22", Map: "多拉多", RoleType: "healer", Result: "负", Stats: dashen.Stats{Hero: "天使"}}}, nil); err != nil {
			return err
		}
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := onUI(a, func() error {
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			return nativeClick(u, "settings")
		}); err != nil {
			return err
		}
		if err := click("archives"); err != nil {
			return err
		}
		if err := nativeWait(a, "offline list", func(u *nativeUI) bool {
			return u.panel == "archives" && !u.panelBusy && !u.signedIn && len(u.records.people) == 1
		}); err != nil {
			return err
		}
		if err := click("archive-735"); err != nil {
			return err
		}
		check := func(n int) error {
			return nativeWait(a, "offline filters", func(u *nativeUI) bool { return !u.panelBusy && len(u.records.data.Matches) == n })
		}
		if err := check(20); err != nil {
			return err
		}
		if err := click("archiveNext"); err != nil {
			return err
		}
		if err := check(2); err != nil {
			return err
		}
		if err := click("archiveMode-leisure"); err != nil {
			return err
		}
		if err := check(1); err != nil {
			return err
		}
		if err := click("archiveRole-tank"); err != nil {
			return err
		}
		if err := check(0); err != nil {
			return err
		}
		if err := click("archiveRole-healer"); err != nil {
			return err
		}
		if err := check(1); err != nil {
			return err
		}
		if err := click("savedMatch-m22"); err != nil {
			return err
		}
		return onUI(a, func() error {
			if u.records.expanded != "m22" || u.records.page != 1 || u.signedIn || u.profile != nil {
				return fmt.Errorf("offline archive opened a live result")
			}
			return nativeShot(u, "archive-compact")
		})
	})
}
