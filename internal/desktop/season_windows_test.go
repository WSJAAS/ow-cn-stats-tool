// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

func TestSeasonInputAndPageIsolation(t *testing.T) {
	for _, raw := range []string{"s25", " 25 ", " S25 ", "S 25"} {
		if id, ok := parseSeason(raw); !ok || id != "25" {
			t.Errorf("invalid conversion of %q", raw)
		}
	}
	for _, raw := range []string{"S", "  ", "S14", "2.5", "S025", "25&x=1", "-25", "1000"} {
		if _, ok := parseSeason(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
	u := &nativeUI{}
	p := reportProfile("one")
	u.setPlayer(p, false)
	u.setMatches("sport", 1, []dashen.Match{{ID: "shared", Stats: dashen.Stats{FinalHit: "16"}}})
	u.result, u.hero = "胜", "猎空"
	u.rememberPage()
	old := reportProfile("one")
	old.Season = "25"
	u.setPlayer(old, false)
	if u.page != 1 || u.hero != "" || u.result != "" || len(u.rows)+len(u.recent) != 0 {
		t.Fatal("season switch retained previous rows or filters")
	}
	u.previewList(matchTarget{"sport", 2})
	if u.preview != nil {
		t.Fatal("stale preview")
	}
	u.setMatches("sport", 1, []dashen.Match{{ID: "shared", Season: "25"}})
	if u.rows[0].FinalHit != "" {
		t.Fatal("mixed statistics across seasons")
	}
	u.rememberPage()
	u.setPlayer(p, false)
	u.previewList(matchTarget{"sport", 1})
	if u.preview == nil || u.preview.rows[0].FinalHit != "16" || u.preview.profile.Season != "" {
		t.Fatal("in-memory season isolation failed")
	}
}

type seasonWire struct {
	mockReports
	held, cancelled, refreshed atomic.Bool
}

func (f *seasonWire) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	season := q.Get("season")
	var data any
	switch path.Base(r.URL.Path) {
	case "queryCountInfo":
		if season == "20" {
			f.held.Store(true)
			<-r.Context().Done()
			f.cancelled.Store(true)
			return nil, r.Context().Err()
		}
		if season == "22" {
			data = map[string]any{}
			break
		}
		return f.mockReports.RoundTrip(r)
	case "queryMatchList":
		if season == "22" {
			data = []any{}
			break
		}
		if season == "25" && q.Get("gameMode") == "leisure" && q.Get("page") == "2" {
			f.refreshed.Store(true)
		}
		id := season + "-" + q.Get("gameMode") + "-" + q.Get("page")
		data = []any{map[string]any{"matchId": id, "roleType": "tank", "heroName": "温斯顿", "mapName": "漓江塔", "matchRet": 1, "teamScore": 2, "opponentScore": 1, "kill": 18, "assist": 5, "death": 4, "beginTs": 1796468400000, "heroDamage": 7712}}
	case "queryMatchInfo":
		if !strings.HasPrefix(q.Get("matchId"), season+"-") {
			return nil, fmt.Errorf("match season mismatch")
		}
		return f.mockReports.RoundTrip(r)
	default:
		return f.mockReports.RoundTrip(r)
	}
	b, _ := json.Marshal(map[string]any{"code": 0, "data": data})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
}

func TestWin32SeasonSwitch(t *testing.T) {
	wire := &seasonWire{}
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		shot := func(name string) error { return onUI(a, func() error { return nativeShot(u, name) }) }
		wait := func(s, mode string, page int) error {
			return nativeWait(a, fmt.Sprintf("season %q %s %d", s, mode, page), func(u *nativeUI) bool {
				return !u.listBusy && !u.profileBusy && u.preview == nil && u.profile != nil && u.season() == s && u.mode == mode && u.page == page && len(u.rows) == 1 && u.rows[0].ID == fmt.Sprintf("%s-%s-%d", s, mode, page) && u.rows[0].Season == s
			})
		}
		if _, err := a.backend.Call(t.Context(), "login", api.Input{Role: "12345", Token: "fixture"}); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.afterLogin(); u.notice = ""; return nil }); err != nil {
			return err
		}
		if err := wait("", "sport", 1); err != nil {
			return err
		}
		if err := click("season"); err != nil {
			return err
		}
		if err := shot("season-picker"); err != nil {
			return err
		}
		if err := click("season-25"); err != nil {
			return err
		}
		if err := wait("25", "sport", 1); err != nil {
			return err
		}
		if err := nativeWait(a, "supplemental stats for S25", func(u *nativeUI) bool { return len(u.rows) == 1 && u.rows[0].FinalHit != "" }); err != nil {
			return err
		}
		if err := shot("season-sport"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if !strings.Contains(u.aiReport(), "S25竞技") || strings.Contains(u.aiReport(), "本赛季") {
				return fmt.Errorf("wrong AI report season")
			}
			return nativeClick(u, "detail-0")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "historical scoreboard", func(u *nativeUI) bool { return u.detail != nil && u.detail.Season == "25" }); err != nil {
			return err
		}
		if err := click("chain-45678"); err != nil {
			return err
		}
		if err := nativeWait(a, "teammate same season", func(u *nativeUI) bool {
			return len(u.stack) == 1 && u.season() == "25" && u.profile.Player.ID == "45678" && !u.listBusy
		}); err != nil {
			return err
		}
		if err := click("back"); err != nil {
			return err
		}
		if err := nativeWait(a, "restore match", func(u *nativeUI) bool { return u.detail != nil && u.season() == "25" && u.profile.Player.ID == "12345" }); err != nil {
			return err
		}
		for _, id := range []string{"scoreClose", "mode-leisure"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := wait("25", "leisure", 1); err != nil {
			return err
		}
		if err := click("next"); err != nil {
			return err
		}
		if err := wait("25", "leisure", 2); err != nil {
			return err
		}
		wire.refreshed.Store(false)
		if err := click("refresh"); err != nil {
			return err
		}
		if err := wait("25", "leisure", 2); err != nil {
			return err
		}
		if !wire.refreshed.Load() {
			return fmt.Errorf("refresh lost page, season or mode")
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("mini"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if !u.mini || u.panel != "" || !strings.Contains(u.miniSummary(), "S25") || len(u.miniMatches()) != 1 || u.miniMatches()[0].ID != "25-leisure-1" {
				return fmt.Errorf("incorrect mini season")
			}
			return nativeShot(u, "season-mini")
		}); err != nil {
			return err
		}
		if err := click("main"); err != nil {
			return err
		}
		if err := nativeWait(a, "mini returns to historical report", func(u *nativeUI) bool {
			return !u.mini && u.panel == "" && u.season() == "25" && u.mode == "leisure" && u.page == 2
		}); err != nil {
			return err
		}
		for _, id := range []string{"season", "season-20"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "pending season", func(u *nativeUI) bool { return wire.held.Load() && u.season() == "25" }); err != nil {
			return err
		}
		for _, id := range []string{"season", "season-22"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "empty season", func(u *nativeUI) bool {
			return wire.cancelled.Load() && u.season() == "22" && u.mode == "leisure" && u.page == 1 && !u.listBusy && len(u.rows) == 0 && len(u.recent) == 0 && u.profile.Games == "" && u.preview == nil
		}); err != nil {
			return err
		}
		if err := shot("season-empty"); err != nil {
			return err
		}
		if err := click("season"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			user.NewProc("UpdateWindow").Call(a.hwnd)
			u.setValue("seasonID", "s24")
			return nativeClick(u, "seasonSubmit")
		}); err != nil {
			return err
		}
		if err := wait("24", "leisure", 1); err != nil {
			return err
		}
		for _, id := range []string{"season", "season-current"} {
			if err := click(id); err != nil {
				return err
			}
		}
		return wait("", "leisure", 1)
	})
}
