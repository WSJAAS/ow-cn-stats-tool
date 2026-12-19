// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func TestNativeStatFormatting(t *testing.T) {
	for in, want := range map[string]string{"0": "0", "": "—", "10452": "10,452", "1234567.8": "1,234,568", "-987.5": "-987", "not a number": "—", "NaN": "—", "+Inf": "—"} {
		if got := fmtInt(in); got != want {
			t.Errorf("fmtInt(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"": "—", "0": "0%", "57.6%": "57.6%", "55.56": "55.6%", "12.25": "12.3%", "87.0": "87%"} {
		if got := fmtPct(in); got != want {
			t.Errorf("fmtPct(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"": "", "-5": "", "0": "0′00″", "804.6": "13′25″", "59.9": "1′00″"} {
		if got := matchDuration(in); got != want {
			t.Errorf("matchDuration(%q) = %q, want %q", in, got, want)
		}
	}
	if matchDate("invalid") != "—" || matchDate("1797603300") == "—" || matchDate("1797603300") != matchDate("1797603300000") {
		t.Error("timestamp conversion differs for seconds and milliseconds")
	}
	if matchScore(dashen.Match{Home: "0", Away: "3"}) != "0 : 3" || matchScore(dashen.Match{Home: "3"}) != "—" {
		t.Error("score must require both values and retain a real zero")
	}
}

func TestNativeMatchFilterAndTrend(t *testing.T) {
	rows := []dashen.Match{
		{Result: "胜", Stats: dashen.Stats{Hero: "天使", Kill: "10", Assist: "20", Death: "2"}},
		{Result: "胜", Stats: dashen.Stats{Hero: "猎空", Kill: "20", Assist: "5", Death: "5"}},
		{Result: "负", Stats: dashen.Stats{Hero: "天使", Kill: "5", Assist: "10", Death: "5"}},
		{Result: "", Stats: dashen.Stats{Hero: "安娜", Kill: "90", Assist: "30"}},
	}
	s := summarize(rows)
	if s.wins != 2 || s.losses != 1 || s.winRate != "67%" || s.kda != "5.83" || s.streak != 2 || s.streakType != "胜" ||
		!slices.Equal(s.heroes, []string{"天使", "安娜", "猎空"}) || s.counts["天使"] != 2 {
		t.Fatalf("wrong aggregate: %+v", s)
	}
	var state reportState
	state.setMatches("sport", 1, rows)
	if got := matchIndices(state.rows, "负", "天使"); !slices.Equal(got, []int{2}) {
		t.Fatalf("combined filters lost original index: %v", got)
	}
	if got := matchIndices(state.rows, "", "天使"); !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("hero filter: %v", got)
	}
	s = summarize([]dashen.Match{{Result: "胜"}, {}, {Result: "胜"}, {Result: "平"}})
	if s.streak != 1 || s.winRate != "67%" || s.kda != "—" {
		t.Fatalf("empty results must end streaks and leave win rate alone: %+v", s)
	}
	if s := summarize(nil); s.winRate != "—" || s.kda != "—" {
		t.Errorf("empty trend: %+v", s)
	}
}

func TestNativeScoreTotalsPeaksAndIdentity(t *testing.T) {
	d := dashen.Detail{
		Team: []dashen.Participant{
			{Player: store.Player{ID: "1", Name: "同名#1111"}, IsMe: true, PartyWith: []string{"2"}, Stats: dashen.Stats{Kill: "0", FinalHit: "0", Damage: "100", Heal: "30"}},
			{Player: store.Player{ID: "2", Name: "海风#2222"}, PartyWith: []string{"1", "3"}, Stats: dashen.Stats{Kill: "0", FinalHit: "12", Damage: "100"}},
			{Player: store.Player{ID: "3", Name: "同名#3333"}, PartyWith: []string{"2"}, Stats: dashen.Stats{Kill: "0", FinalHit: "3", Damage: "90", Heal: "5"}},
		},
		Enemy: []dashen.Participant{
			{Player: store.Player{ID: "4", Name: "海风#4444"}, Stats: dashen.Stats{Kill: "5", FinalHit: "9", Damage: "80", Heal: "10"}},
		},
	}
	a := analyzeScore(&d, "2")
	if a.sides[0].total("finalHit") != 15 || a.sides[1].total("finalHit") != 9 || a.record["finalHit"] != 12 || a.record["damage"] != 0 ||
		a.peak["heal"] != 30 || a.record["heal"] != 0 || !math.IsNaN(a.sides[0].total("heal")) {
		t.Errorf("incomplete or tied columns must not produce false leaders or totals: %+v", a)
	}
	if _, ok := scoreShare(a.sides[0].total("heal"), a.sides[1].total("heal")); ok {
		t.Error("incomplete share")
	}
	if v, ok := scoreShare(a.sides[0].total("kill"), a.sides[1].total("kill")); !ok || v != 0 {
		t.Error("real 0% share suppressed")
	}
	if v, ok := scoreShare(15, 9); !ok || v != 63 {
		t.Errorf("share = %d, %v", v, ok)
	}
	if !slices.Equal(a.party, []string{"2"}) || a.sides[0].title != "我方" || scoreTip(d.Team[1], d.Team) != "海风#2222\n开黑队友 同名#1111、同名#3333" {
		t.Errorf("party identity should use IDs and direct teammates")
	}
	d.Team, d.Enemy = d.Enemy, d.Team
	a = analyzeScore(&d, "4")
	if a.sides[0].title != "查看方" || a.sides[1].title != "我方" || !slices.Equal(a.party, []string{"2"}) {
		t.Errorf("account on the other side: %+v", a)
	}
	d.Team, d.Enemy = d.Enemy[1:], nil
	a = analyzeScore(&d, "2")
	if a.hasMe || !slices.Equal(a.party, []string{"1", "3"}) || !math.IsNaN(a.sides[1].total("damage")) {
		t.Errorf("viewer fallback or empty side: %+v", a)
	}
}

func TestNativeScoreStableSortCycle(t *testing.T) {
	players := make([]dashen.Participant, 5)
	for i, n := range []string{"", "8", "0", "8", "12"} {
		players[i].ID = fmt.Sprint(i)
		players[i].FinalHit = n
	}
	var u nativeUI
	u.scoreScroll = 120
	for _, want := range []string{"41320", "21340", "01234"} {
		u.sortBy("finalHit")
		ids := ""
		for _, p := range scoreOrder(players, u.sortKey, u.ascending) {
			ids += p.ID
		}
		if ids != want || u.scoreScroll != 120 {
			t.Errorf("got %q, want %q retaining scroll", ids, want)
		}
	}
	players[0].Stats = dashen.Stats{Kill: "5", Assist: "25", Death: "2"}
	players[1].Stats = dashen.Stats{Kill: "4", Assist: "6", Death: "0"}
	if scoreOrder(players, "kda", true)[0].ID != "1" || scoreOrder(players, "kda", false)[0].ID != "0" {
		t.Error("KDA order should use the ratio with a minimum divisor of one")
	}
}

// Exercise drawing and the actual clipped hit regions on a memory DC. No
// visible desktop, WebView2, external service, or locally saved account needed.
func TestNativeMatchTargets(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(0))
	if dc == 0 {
		t.Fatal("CreateCompatibleDC failed")
	}
	u := nativeUI{canvas: canvas{dc: dc, dpi: 96, area: region{0, 0, 672, 421}, c: lightColors, fonts: map[int]uintptr{}}}
	defer func() {
		gdi.NewProc("DeleteDC").Call(dc)
		for _, font := range u.fonts {
			deleteObject.Call(font)
		}
	}()
	find := func(id string) target {
		t.Helper()
		for _, hit := range u.hits {
			if hit.id == id {
				return hit
			}
		}
		t.Fatalf("missing control %q", id)
		return target{}
	}
	u.profile = &dashen.Profile{Player: store.Player{ID: "0"}}
	u.setMatches("sport", 1, []dashen.Match{{ID: "a", Result: "胜"}, {ID: "b", Result: "负"}})
	u.drawMatches(16, 0, 640)
	before := find("detail-1").region
	find("result-负").run()
	u.finishRow(1, dashen.RowStats{FinalHit: "0", PartyNames: []string{"甲#1111"}}, nil)
	u.hits = nil
	u.drawMatches(16, 0, 640)
	r := find("detail-1")
	if r.h != before.h || r.y >= before.y || !strings.Contains(r.hint, "甲#1111") || r.run == nil {
		t.Errorf("filter must preserve original identity and row height: %+v", r)
	}
	players := make([]dashen.Participant, 10)
	for i := range players {
		players[i].ID = fmt.Sprint(i)
		players[i].Name = "同名#" + players[i].ID
		players[i].FinalHit = players[i].ID
	}
	u.setDetail(1, dashen.Detail{Team: players[:5], Enemy: players[5:]})
	u.hits = nil
	u.drawScore(672, 421)
	if find("chain-0").run != nil || find("chain-1").run == nil || u.maxScroll <= 0 {
		t.Error("wrong player links or scroll range")
	}
	u.scoreScroll = u.maxScroll
	u.hits = nil
	u.drawScore(672, 421)
	find("sort-enemy-finalHit").run()
	u.hits = nil
	u.drawScore(672, 421)
	if find("chain-9").y >= find("chain-5").y || u.scoreScroll != u.maxScroll || find("scoreClose").y != 12 {
		t.Error("sorting from the enemy header should retain scroll and fixed close button")
	}
}
