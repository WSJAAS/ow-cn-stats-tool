// SPDX-License-Identifier: GPL-3.0-only

package dashen_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

func TestSeasonChoices(t *testing.T) {
	want := []string{"", "26", "25", "24", "23", "22", "21", "20", "19", "18", "17", "16", "15"}
	if got := dashen.Seasons(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	for _, s := range append(want, "27", "100", "999") {
		if !dashen.ValidSeason(s) {
			t.Errorf("rejected %q", s)
		}
	}
	if dashen.SeasonLabel("") != "本赛季" || dashen.SeasonLabel("25") != "S25" {
		t.Fatal("incorrect season labels")
	}
	for _, s := range []string{"0", "14", "015", "S25", "+25", "25 ", " 25", "２５", "24.0", "1000", "25&token=x"} {
		if dashen.ValidSeason(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestInvalidSeasonFailsBeforePlayerLookup(t *testing.T) {
	c := dashen.New(account, wire(func(*http.Request) (*http.Response, error) {
		t.Fatal("bad season sent upstream")
		return nil, nil
	}), dashen.NewCatalog())
	ctx := t.Context()
	const bad = "025"
	_, self := c.SelfForSeason(ctx, bad, false)
	_, profile := c.ProfileForSeason(ctx, "", account.Name, bad, false)
	_, matches := c.MatchesForSeason(ctx, "123", "sport", bad, 1, false)
	_, row := c.MatchRowForSeason(ctx, "123", "m", bad, false)
	_, detail := c.DetailForSeason(ctx, "123", "m", bad, false)
	for _, err := range []error{self, profile, matches, row, detail} {
		if err != dashen.ErrFormat {
			t.Errorf("invalid season error = %v", err)
		}
	}
}

func TestSeasonRequestsAndCache(t *testing.T) {
	calls := make(map[string]int)
	c := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		endpoint := path.Base(r.URL.Path)
		q := r.URL.Query()
		s := q.Get("season")
		calls[endpoint]++
		if endpoint == "queryCard" {
			if q.Has("season") {
				t.Fatal("account identity must not depend on season")
			}
			return response(`{"code":0,"data":{"bnetId":"123","customerToken":"example"}}`)
		}
		if len(q["season"]) != 1 || q.Get("token") != "example" {
			t.Fatalf("incorrect report arguments for %s", endpoint)
		}
		// Same player, mode, page, match ID and token across all seasons.
		// Only the season query parameter can distinguish these responses.
		value := map[string]string{"": "1", "24": "2", "23": "3"}[s]
		switch endpoint {
		case "queryCountInfo":
			if q.Get("gameMode") != "sport" {
				t.Fatal("wrong stats mode")
			}
			return response(fmt.Sprintf(`{"code":0,"data":{"presetsSummaryData":{"matchSum":"%s"}}}`, value))
		case "queryMatchList":
			if q.Get("gameMode") != "leisure" || q.Get("page") != "2" {
				t.Fatal("wrong list mode or page")
			}
			return response(fmt.Sprintf(`{"code":0,"data":[{"matchId":"m","kill":"%s"}]}`, value))
		case "queryMatchInfo":
			if q.Get("matchId") != "m" {
				t.Fatal("wrong match ID")
			}
			return response(fmt.Sprintf(`{"code":0,"data":{"teammateList":[{"bnetId":"123","finalHit":"%s"}]}}`, value))
		}
		t.Fatalf("unexpected endpoint %s", endpoint)
		return nil, nil
	}), dashen.NewCatalog())
	ctx := t.Context()
	for _, tc := range []struct{ season, value string }{{"", "1"}, {"24", "2"}, {"23", "3"}, {"24", "2"}, {"", "1"}} {
		p, err := c.SelfForSeason(ctx, tc.season, false)
		if err != nil || p.Season != tc.season || p.Games != tc.value {
			t.Fatalf("season %q, profile %+v, %v", tc.season, p, err)
		}
		rows, err := c.MatchesForSeason(ctx, p.Player.ID, "leisure", tc.season, 2, false)
		if err != nil || len(rows) != 1 || rows[0].Season != tc.season || rows[0].Kill != tc.value {
			t.Fatalf("season %q, rows %+v, %v", tc.season, rows, err)
		}
		row, err := c.MatchRowForSeason(ctx, p.Player.ID, rows[0].ID, tc.season, false)
		if err != nil || row.FinalHit != tc.value {
			t.Fatalf("season %q, row %+v, %v", tc.season, row, err)
		}
		d, err := c.DetailForSeason(ctx, p.Player.ID, rows[0].ID, tc.season, false)
		if err != nil || d.Season != tc.season || len(d.Team) != 1 || d.Team[0].FinalHit != tc.value {
			t.Fatalf("season %q, detail %+v, %v", tc.season, d, err)
		}
		raw, err := json.Marshal([]any{p, rows[0], d})
		n := strings.Count(string(raw), `"season":`)
		if err != nil || tc.season == "" && n != 0 || tc.season != "" && n != 3 {
			t.Fatalf("season %q JSON fields = %d, %v", tc.season, n, err)
		}
	}
	if calls["queryCard"] != 1 || calls["queryCountInfo"] != 3 || calls["queryMatchList"] != 3 || calls["queryMatchInfo"] != 3 {
		t.Fatal("unexpected cache behavior", calls)
	}
}

func TestSeasonWithoutMatches(t *testing.T) {
	c := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch path.Base(r.URL.Path) {
		case "searchBnetAccount":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["season"] != nil || q.Has("season") {
				t.Fatal("player search must not depend on season")
			}
			return response(`{"code":0,"data":{"bnetId":"123","customerToken":"example"}}`)
		case "queryCard":
			if !q.Has("season") || q.Get("season") != "" {
				t.Fatal("customer card must retain the default season parameter")
			}
			return response(`{"code":0,"data":{"bnetId":"123","level":8}}`)
		}
		if q.Get("season") != "22" {
			t.Fatal("unexpected fallback to another season")
		}
		return response(`{"code":0,"data":null}`)
	}), dashen.NewCatalog())
	ctx := t.Context()
	p, err := c.ProfileForSeason(ctx, "", account.Name, "22", false)
	if err != nil || p.Season != "22" || p.Level != "8" || p.Games != "" || p.Warning != "" || len(p.Roles)+len(p.Heroes) != 0 {
		t.Fatalf("empty season lost identity or invented statistics: %+v %v", p, err)
	}
	rows, err := c.MatchesForSeason(ctx, p.Player.ID, "sport", "22", 1, false)
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatal("expected empty list", rows, err)
	}
	if _, err := c.DetailForSeason(ctx, p.Player.ID, "m", "22", false); err != dashen.ErrEmpty {
		t.Fatal("missing match must not become an empty scoreboard", err)
	}
}
