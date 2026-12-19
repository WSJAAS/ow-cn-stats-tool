// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func miniIDs(matches []dashen.Match) []string {
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	return ids
}

func TestMiniRoleSelection(t *testing.T) {
	u := nativeUI{miniRole: "tank"}
	u.setPlayer(reportProfile("player"), false)
	u.setMatches("sport", 1, []dashen.Match{
		{ID: "newest"}, {ID: "a", RoleType: "dps"}, {ID: "b", RoleType: "tank"},
		{ID: "b", RoleType: "tank"}, {ID: "c", RoleType: "healer"}, {ID: "d", RoleType: "tank"}, {ID: "e", RoleType: "tank"}, {ID: "f", RoleType: "tank"},
	})
	if got := miniIDs(u.miniRoleMatches("")); !slices.Equal(got, []string{"newest", "a", "b"}) {
		t.Fatalf("all matches: %v", got)
	}
	if got := miniIDs(u.miniMatches()); !slices.Equal(got, []string{"b", "d", "e"}) {
		t.Fatalf("filter before limiting, deduplicate overlapping IDs: %v", got)
	}
	if got := miniIDs(u.miniRoleMatches("healer")); !slices.Equal(got, []string{"c"}) || u.miniRole != "tank" {
		t.Fatalf("read-only role summary: %v", got)
	}
	if _, next, _ := u.recentForRole("tank"); next != 0 {
		t.Fatal("three matches should suffice")
	}
	u.setMatches("sport", 1, []dashen.Match{{Map: "first"}, {Map: "second"}, {ID: "c"}})
	if got := u.miniRoleMatches(""); len(got) != 3 || got[0].Map != "first" || got[1].Map != "second" {
		t.Fatal("missing IDs should not merge distinct matches")
	}
	if got, next, limited := u.recentForRole("tank"); len(got) != 0 || next != 0 || !limited {
		t.Fatal("all-unknown page must stop role search without inferring a role")
	}
}

func TestMiniHistoryBoundsAndIsolation(t *testing.T) {
	u := nativeUI{miniRole: "healer"}
	u.setPlayer(reportProfile("me"), false)
	u.setMatches("sport", 1, []dashen.Match{{ID: "a", RoleType: "healer"}, {ID: "b", RoleType: "dps"}})
	u.hero, u.result, u.scroll = "天使", "胜", 120
	check := func(ids []string, next int, limited bool) {
		t.Helper()
		matches, n, l := u.recentForRole("healer")
		if !slices.Equal(miniIDs(matches), ids) || n != next || l != limited {
			t.Fatalf("got %v, next=%d limited=%t", miniIDs(matches), n, l)
		}
	}
	check([]string{"a"}, 2, false)
	u.rememberMiniPage("sport", 2, []dashen.Match{{ID: "a", RoleType: "healer"}, {ID: "c", RoleType: "healer"}})
	check([]string{"a", "c"}, 3, false)
	u.rememberMiniPage("sport", 3, []dashen.Match{{ID: "d", RoleType: "dps"}})
	check([]string{"a", "c"}, 0, true)
	if u.page != 1 || len(u.rows) != 2 || u.rows[1].ID != "b" || u.hero != "天使" || u.result != "胜" || u.scroll != 120 {
		t.Fatal("supplemental reading modified main page")
	}
	u.rememberMiniPage("sport", 2, []dashen.Match{{ID: "a", RoleType: "healer"}})
	check([]string{"a"}, 0, false)
	u.rememberMiniPage("sport", 2, nil)
	check([]string{"a"}, 0, false)
	u.beginList(matchTarget{"leisure", 1})
	if len(u.miniMatches()) != 0 {
		t.Fatal("showed competitive matches while switching to leisure")
	}
	u.listBusy = false
	if got := miniIDs(u.miniMatches()); !slices.Equal(got, []string{"a"}) {
		t.Fatal("failed switch should retain the previous mode")
	}
	u.setMatches("leisure", 1, []dashen.Match{{ID: "other", RoleType: "healer"}})
	check([]string{"other"}, 2, false)
	u.setPlayer(reportProfile("peer"), true)
	if len(u.miniMatches()) != 0 {
		t.Fatal("previous player leaked into a new report")
	}
	if !u.popPage(-1) || u.recentMode != "leisure" {
		t.Fatal("back did not restore selected player's mode")
	}
	check([]string{"other"}, 2, false)
}

func TestMiniCrossPageDetail(t *testing.T) {
	var s reportState
	s.setPlayer(reportProfile("me"), false)
	s.setMatches("sport", 1, []dashen.Match{{ID: "10", RoleType: "dps"}, {ID: "11", RoleType: "tank"}})
	s.markRecentRefresh(s.recent)
	s.setMatches("sport", 2, []dashen.Match{{ID: "20", RoleType: "tank"}, {ID: "21", RoleType: "healer"}})
	s.hero, s.result, s.scroll = "天使", "胜", 117
	if matches, next, _ := s.recentForRole("tank"); !slices.Equal(miniIDs(matches), []string{"11", "20"}) || next != 3 {
		t.Fatal("did not reuse main-window page two")
	}
	s.setDetail(-1, dashen.Detail{Match: dashen.Match{ID: "11"}, Team: []dashen.Participant{{Player: store.Player{ID: "me"}, Stats: dashen.Stats{FinalHit: "7"}}}})
	if s.detail.ID != "11" || s.rows[1].ID != "21" || !s.rows[1].pending || s.rows[1].FinalHit != "" || s.recentRefresh["11"] || !s.recentRefresh["10"] {
		t.Fatal("applied first-page match to unrelated row or lost refresh intent")
	}
	s.dismissScore()
	if s.page != 2 || s.hero != "天使" || s.result != "胜" || s.scroll != 117 {
		t.Fatal("closing detail changed underlying page")
	}
}

func TestMiniSearchCancellation(t *testing.T) {
	var s reportState
	for _, cancel := range []func(){s.stopMiniSearch, func() { s.beginList(matchTarget{"leisure", 1}) }, func() { s.beginPlayer(playerQuery{}) }, s.reset} {
		ctx := s.miniReq.start(t.Context())
		s.miniSearching, s.miniMoreError, s.miniLimited = true, "old", true
		cancel()
		if ctx.Err() == nil || s.miniSearching || s.miniMoreError != "" || s.miniLimited {
			t.Fatal("stale mini callback could overwrite a new selection")
		}
	}
}

func TestMiniHiddenWindowStopsSupplement(t *testing.T) {
	u := nativeUI{a: &App{mini: true}, miniRole: "healer"}
	u.setPlayer(reportProfile("me"), false)
	u.setMatches("sport", 1, []dashen.Match{{ID: "a", RoleType: "healer"}})
	// Simulate the list finishing after the window was hidden (no visible HWND).
	u.a.quitting = true // suppress redraw of the nonexistent test HWND
	u.fillMiniMatches()
	if u.miniSearching || u.miniReq.cancel != nil {
		t.Fatal("a hidden window requested more games")
	}
}
