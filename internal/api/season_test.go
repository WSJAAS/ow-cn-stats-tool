// SPDX-License-Identifier: GPL-3.0-only

package api_test

import (
	"fmt"
	"net/http"
	"path"
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
)

func TestSeasonReportsAndArchive(t *testing.T) {
	s, _ := archiveServer(t, responder(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		season := q.Get("season")
		switch path.Base(r.URL.Path) {
		case "queryCountInfo":
			games := map[string]string{"": "31", "24": "12"}[season]
			return reply(fmt.Sprintf(`{"code":0,"data":{"presetsSummaryData":{"matchSum":"%s"}}}`, games))
		case "queryMatchList":
			return reply(fmt.Sprintf(`{"code":0,"data":[{"matchId":"m%s-%s"}]}`, season, q.Get("gameMode")))
		case "queryMatchInfo":
			if season != "24" {
				t.Fatal("historical match requested without the selected season")
			}
			return archiveWire(r)
		default:
			return archiveWire(r)
		}
	}))
	call := func(route string, p api.Input) any {
		t.Helper()
		return callArchive(t, s, route, p)
	}

	// Fetch history last. A later automatic save must not replace the
	// current season's profile or populate its startup preview with old rows.
	for _, tc := range []struct{ season, games string }{{"", "31"}, {"24", "12"}} {
		p := call("profile", api.Input{Self: true, Season: tc.season}).(*dashen.Profile)
		if p.Season != tc.season || p.Games != tc.games {
			t.Fatalf("profile for season %q: %+v", tc.season, p)
		}
		for _, mode := range []string{"sport", "leisure"} {
			rows := call("matches", api.Input{ID: p.Player.ID, Mode: mode, Season: tc.season, Page: 1}).([]dashen.Match)
			if len(rows) != 1 || rows[0].Season != tc.season || rows[0].ID != "m"+tc.season+"-"+mode {
				t.Fatalf("list for season %q, mode %s: %+v", tc.season, mode, rows)
			}
		}
	}
	row := call("match-row", api.Input{ID: "100", Season: "24", Match: "m24-sport"}).(dashen.RowStats)
	detail := call("detail", api.Input{ID: "100", Season: "24", Match: "m24-leisure"}).(dashen.Detail)
	if row.FinalHit != "0" || detail.Season != "24" || len(detail.Team) != 2 || !detail.Team[0].IsMe {
		t.Fatal("historical row or scoreboard lost player context")
	}
	all := call("archive-read", api.Input{ID: "100"}).(archive.Page)
	if all.Total != 4 || !slices.Contains(all.Seasons, "24") {
		t.Fatalf("unfiltered archive: %+v", all)
	}
	for _, mode := range []string{"sport", "leisure"} {
		history := call("archive-read", api.Input{ID: "100", Season: "24", Mode: mode}).(archive.Page)
		if history.Total != 1 || len(history.Matches) != 1 || history.Matches[0].ID != "m24-"+mode ||
			history.Matches[0].Season != "24" || history.Matches[0].FinalHit != "0" {
			t.Fatalf("filtered archive for %s: %+v", mode, history)
		}
		current, ok := s.ReportPreview(t.Context(), "", mode)
		if !ok || current.Profile.Season != "" || current.Profile.Games != "31" ||
			len(current.Matches) != 1 || current.Matches[0].ID != "m-"+mode {
			t.Fatalf("default preview for %s: %+v", mode, current)
		}
		old, ok := s.ReportPreviewForSeason(t.Context(), "100", mode, "24")
		if !ok || old.Profile.Season != "24" || old.Profile.Games != "12" ||
			len(old.Matches) != 1 || old.Matches[0].ID != "m24-"+mode {
			t.Fatalf("historical preview for %s: %+v", mode, old)
		}
	}
	if _, err := s.Call(t.Context(), "archive-read", api.Input{ID: "100", Season: "024"}); err == nil {
		t.Fatal("invalid archive season accepted")
	}
	if _, ok := s.ReportPreviewForSeason(t.Context(), "100", "sport", "024"); ok {
		t.Fatal("invalid season preview accepted")
	}
}
