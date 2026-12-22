// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func TestArchiveSeasonLabelsAndCard(t *testing.T) {
	if archiveSeasonName("") != "未标赛季" || archiveSeasonName("25") != "S25" {
		t.Fatal("offline matches without a season must not be called current")
	}
	u := iconCanvas(t)
	u.records.season = "25"
	u.records.data.Seasons = []string{"25", "24"}
	u.drawArchiveSeason(320, 15)
	if hit := u.at(374, 32); hit.id != "archiveSeason" || hit.run == nil {
		t.Fatal("missing season picker")
	}
	for _, tc := range []struct {
		season, games string
		show          bool
	}{{"", "12", false}, {"24", "11", false}, {"25", "", false}, {"25", "0", true}} {
		u.hits = nil
		u.drawArchiveCard(16, 74, 640, dashen.Profile{Season: tc.season, Games: tc.games})
		if got := slices.ContainsFunc(u.hits, func(h target) bool { return h.id == "archiveRank-dps" }); got != tc.show {
			t.Errorf("season %q games %q: rendered role cards = %v", tc.season, tc.games, got)
		}
	}
}

// Use only synthetic records in nativeRun's temporary databases. Exercise the
// same selection callback as the popup without driving the user's mouse.
func TestWin32ArchiveSeasonFilter(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		card := dashen.Profile{Player: store.Player{ID: "735", Name: "离线赛季#1234"}}
		for _, season := range []string{"", "24", "25"} {
			card.Season = season
			card.Games = map[string]string{"": "8", "24": "12", "25": "33"}[season]
			n := 1
			if season == "25" {
				n = archive.PageSize + 1
			}
			var rows []dashen.Match
			for i := 0; i < n; i++ {
				rows = append(rows, dashen.Match{
					ID: fmt.Sprintf("m%s-%02d", season, i), Season: season, Map: "花村", RoleType: "tank",
					Stats: dashen.Stats{Hero: "温斯顿"},
				})
			}
			if err := a.backend.SaveArchive(t.Context(), card, "sport", rows, nil); err != nil {
				return err
			}
		}
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		wait := func(season, games string, page, total int) error {
			return nativeWait(a, "saved season "+season, func(u *nativeUI) bool {
				v := &u.records
				return !u.panelBusy && !u.panelIssue && v.season == season && v.page == page && v.data.Total == total &&
					v.data.Profile.Season == season && v.data.Profile.Games == games &&
					slices.Equal(v.data.Seasons, []string{"25", "24"}) &&
					!slices.ContainsFunc(v.data.Matches, func(m archive.Match) bool { return season != "" && m.Season != season })
			})
		}
		selectSeason := func(s string) error {
			return onUI(a, func() error {
				u.selectArchiveSeason(s)
				user.NewProc("UpdateWindow").Call(a.hwnd)
				if !u.panelBusy || slices.ContainsFunc(u.hits, func(h target) bool { return h.id == "archiveRank-tank" }) {
					return fmt.Errorf("old season stats visible while loading %s", s)
				}
				return nil
			})
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("archives"); err != nil {
			return err
		}
		if err := nativeWait(a, "archive list", func(u *nativeUI) bool {
			return u.panel == "archives" && !u.panelBusy && len(u.records.people) == 1
		}); err != nil {
			return err
		}
		if err := click("archive-735"); err != nil {
			return err
		}
		if err := wait("", "8", 1, archive.PageSize+3); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.setValue("archiveMatch", "温斯顿"); return nil }); err != nil {
			return err
		}
		if err := selectSeason("25"); err != nil {
			return err
		}
		for _, action := range []string{"archiveMode-sport", "archiveRole-tank", "archiveNext"} {
			if err := wait("25", "33", 1, archive.PageSize+1); err != nil {
				return err
			}
			if err := click(action); err != nil {
				return err
			}
		}
		if err := wait("25", "33", 2, archive.PageSize+1); err != nil {
			return err
		}
		if err := selectSeason("24"); err != nil {
			return err
		}
		if err := wait("24", "12", 1, 1); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			v := &u.records
			if v.mode != "sport" || v.role != "tank" || v.query != "温斯顿" || u.profile != nil || u.signedIn {
				return fmt.Errorf("season change lost filters or opened a live report")
			}
			return nativeShot(u, "archive-season")
		}); err != nil {
			return err
		}
		if err := click("archiveMode-leisure"); err != nil {
			return err
		}
		if err := wait("24", "12", 1, 0); err != nil {
			return err
		}
		if err := click("archiveReset"); err != nil {
			return err
		}
		if err := wait("", "8", 1, archive.PageSize+3); err != nil {
			return err
		}
		if err := selectSeason("25"); err != nil {
			return err
		}
		if err := click("archiveBack"); err != nil {
			return err
		}
		if err := nativeWait(a, "cleared season on back", func(u *nativeUI) bool {
			return u.panel == "archives" && !u.panelBusy && u.records.id == "" && u.records.season == "" && len(u.records.people) == 1
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { sideClick(a.hwnd, 1); return nil }); err != nil {
			return err
		}
		return nativeWait(a, "mouse back from offline archive list to settings", func(u *nativeUI) bool {
			return u.panel == "settings" && !u.signedIn && u.profile == nil
		})
	})
}
