// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"slices"
	"strconv"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func reportProfile(id string) *dashen.Profile {
	return &dashen.Profile{Player: store.Player{ID: id}}
}

func TestReportRefreshPagingAndMini(t *testing.T) {
	var s reportState
	s.setPlayer(reportProfile("1"), false)
	matches := []dashen.Match{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}}
	s.setMatches("leisure", 1, matches)
	s.result, s.hero = "胜", "天使"
	s.setPlayer(reportProfile("1"), false)
	s.setMatches("leisure", 1, matches)
	if s.result != "胜" || s.hero != "天使" || s.mode != "leisure" {
		t.Fatal("same-player refresh dropped filters or mode")
	}
	s.setMatches("leisure", 2, []dashen.Match{{ID: "g"}})
	if s.result != "" || s.hero != "" || len(s.recent) != 5 || s.recent[4].ID != "e" {
		t.Fatal("page change must clear filters and retain the first five matches for mini")
	}
	s.hero = "猎空"
	if s.setMatches("leisure", 3, nil) || !s.end || s.page != 2 || s.rows[0].ID != "g" || s.hero != "猎空" {
		t.Fatal("an empty next page must leave the previous list intact")
	}
	s.setMatches("sport", 1, nil)
	if s.end || s.hero != "" || len(s.rows) != 0 || len(s.recent) != 0 || s.recentMode != "sport" {
		t.Fatal("an empty first page must replace the preceding mode")
	}
}

func TestReportRowFailuresAndDetail(t *testing.T) {
	for _, failure := range []error{dashen.ErrBusy, dashen.ErrNetwork} {
		var s reportState
		s.setPlayer(reportProfile("other"), false)
		s.setMatches("sport", 1, []dashen.Match{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {}})
		s.finishRow(0, dashen.RowStats{FinalHit: "0"}, nil)
		s.rows[1].forceRefresh = true
		s.finishRow(1, dashen.RowStats{}, dashen.ErrPrivate)
		if s.rows[0].pending || s.rows[0].failed || s.rows[0].FinalHit != "0" || !s.rows[1].failed || !s.rows[1].forceRefresh || !s.rows[2].pending {
			t.Fatal("a private match should only affect one row, preserving real zeros")
		}
		s.finishRow(2, dashen.RowStats{}, failure)
		if !s.rows[3].failed || s.rows[3].pending || s.rows[4].failed || s.rows[4].pending {
			t.Fatal("only pending rows should stop on throttling or network loss")
		}
		s.rows[2].forceRefresh = true
		s.setDetail(2, dashen.Detail{
			Team: []dashen.Participant{
				{Player: store.Player{ID: "me", Name: "我"}, IsMe: true, Stats: dashen.Stats{FinalHit: "7"}},
			},
			Enemy: []dashen.Participant{
				{Player: store.Player{ID: "other"}, PartyWith: []string{"p", "q"}, Stats: dashen.Stats{FinalHit: "11"}},
				{Player: store.Player{ID: "p", Name: "开黑队友"}},
				{Player: store.Player{ID: "q"}},
			},
		})
		r := s.rows[2]
		if r.failed || r.pending || r.forceRefresh || r.FinalHit != "11" || !slices.Equal(r.party, []string{"开黑队友"}) {
			t.Fatalf("detail must recover the selected player's row: %+v", r)
		}
	}
}

func TestReportBackRestoresScoreAndCancelsRequests(t *testing.T) {
	var s reportState
	s.setPlayer(reportProfile("1"), false)
	s.setMatches("leisure", 2, []dashen.Match{{ID: "42"}})
	s.rows[0].forceRefresh = true
	s.setDetail(0, dashen.Detail{Match: dashen.Match{ID: "42"}})
	s.result, s.hero, s.sortKey, s.ascending = "胜", "猎空", "finalHit", true
	s.scroll, s.scoreScroll = 120, 45
	s.setPlayer(reportProfile("2"), true)
	if s.mode != "sport" || s.page != 1 || s.detail != nil || len(s.rows) != 0 || s.sortKey != "" || s.hero != "" {
		t.Fatal("a linked player must start on a new competitive page")
	}
	player := s.playerReq.start(t.Context())
	list := s.listReq.start(t.Context())
	detail := s.detailReq.start(t.Context())
	row := s.rowReq.start(t.Context())
	if !s.popPage(-1) || player.Err() == nil || list.Err() == nil || detail.Err() == nil || row.Err() == nil {
		t.Fatal("back must invalidate every in-flight request")
	}
	if s.profile.Player.ID != "1" || s.detail == nil || s.detail.ID != "42" || s.mode != "leisure" || s.page != 2 ||
		s.result != "胜" || s.hero != "猎空" || s.sortKey != "finalHit" || !s.ascending ||
		s.scroll != 120 || s.scoreScroll != 45 || !s.rows[0].forceRefresh || !s.rows[0].pending || len(s.stack) != 0 {
		t.Fatalf("wrong page restored: %+v", s.reportPage)
	}
}

func TestReportNavigationLimitAndJump(t *testing.T) {
	var s reportState
	for i := 0; i <= 24; i++ {
		s.setPlayer(reportProfile(strconv.Itoa(i)), i != 0)
	}
	if len(s.stack) != 20 || !s.popPage(2) || s.profile.Player.ID != "6" || len(s.stack) != 2 {
		t.Fatal("retaining the latest 20 pages or breadcrumb jump failed")
	}
	s.setPlayer(reportProfile("101"), false)
	if s.popPage(-1) {
		t.Fatal("an unrelated search retained navigation history")
	}
}

func TestReportCloseCancelsOnlyLinkedPlayer(t *testing.T) {
	var s reportState
	old := s.playerReq.start(t.Context())
	current := s.playerReq.start(t.Context())
	s.profileBusy = true
	s.dismissScore()
	if old.Err() == nil || current.Err() != nil || !s.profileBusy {
		t.Fatal("new request must supersede the old one, independent of the scoreboard")
	}
	s.chainBusy, s.detailBusy = true, true
	detail := s.detailReq.start(t.Context())
	s.dismissScore()
	if current.Err() == nil || detail.Err() == nil || s.chainBusy || s.profileBusy || s.detailBusy {
		t.Fatal("closing the board must invalidate both its detail and linked player requests")
	}
}
