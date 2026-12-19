// SPDX-License-Identifier: GPL-3.0-only

package api_test

import (
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func archiveWire(r *http.Request) (*http.Response, error) {
	switch path.Base(r.URL.Path) {
	case "getReport":
		return reply(`{"code":0,"data":{"user":{"name":"北岸#1234"}}}`)
	case "queryCard":
		if r.URL.Query().Get("token") == "mate-token" {
			return reply(`{"code":0,"data":{"bnetId":"200","name":"队友#5678"}}`)
		}
		return reply(`{"code":0,"data":{"bnetId":"100","name":"北岸#1234","customerToken":"owner-token"}}`)
	case "queryCountInfo":
		return reply(`{"code":0,"data":{"guideCountData":[{"roleType":"tank","matchSum":3}]}}`)
	case "queryMatchList":
		return reply(`{"code":0,"data":[{"matchId":"a","mapName":"国王大道","roleType":"tank","kill":0},{"matchId":"b","mapName":"漓江塔","roleType":"healer"}]}`)
	case "queryMatchInfo":
		return reply(`{"code":0,"data":{"teammateList":[{"bnetId":"100","name":"北岸#1234","friendBnetIds":["200"],"finalHit":0},{"bnetId":"200","name":"队友#5678","customerToken":"mate-token","finalHit":9}]}}`)
	}
	return nil, errors.New("unexpected request")
}

func archiveServer(t *testing.T, wire http.RoundTripper) (*api.Server, *archive.DB) {
	t.Helper()
	dir := t.TempDir()
	s := server(t, dir, wire)
	db, err := archive.Open(filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s.SetArchive(db)
	callArchive(t, s, "login", api.Input{Role: "107", Token: "fixture"})
	return s, db
}

func callArchive(t *testing.T, s *api.Server, route string, p api.Input) any {
	t.Helper()
	v, err := s.Call(t.Context(), route, p)
	if err != nil {
		t.Fatalf("%s: %v", route, err)
	}
	return v
}

func TestAutoArchiveOnlyOwnerAndManualPeer(t *testing.T) {
	s, _ := archiveServer(t, responder(archiveWire))
	call := func(route string, p api.Input) any { return callArchive(t, s, route, p) }
	call("profile", api.Input{Self: true})
	call("matches", api.Input{ID: "100", Mode: "sport", Page: 1})
	call("match-row", api.Input{ID: "100", Match: "a"})
	call("detail", api.Input{ID: "100", Match: "b"})
	for _, query := range []api.Input{{ID: "100", Name: "国王", Mode: "sport", Role: "tank", Page: 1}, {ID: "100", Role: "healer", Page: 1}} {
		page := call("archive-read", query).(archive.Page)
		if page.Total != 1 || len(page.Matches) != 1 || page.Matches[0].FinalHit != "0" || page.Matches[0].PartyCount == nil || *page.Matches[0].PartyCount != 1 {
			t.Fatalf("wrong owner data for %v: %+v", query, page)
		}
	}
	peer := call("profile", api.Input{ID: "200"}).(*dashen.Profile)
	rows := call("matches", api.Input{ID: "200", Self: true, Mode: "leisure", Page: 1}).([]dashen.Match)
	if profiles := call("archives", api.Input{}).([]archive.Summary); len(profiles) != 1 || profiles[0].ID != "100" || profiles[0].Count != 2 {
		t.Fatalf("unexpected automatic saves %+v", profiles)
	}
	if err := s.SaveArchive(t.Context(), *peer, "leisure", rows[:1], map[string]dashen.RowStats{"a": {FinalHit: "4"}}); err != nil {
		t.Fatal(err)
	}
	// An explicitly saved peer still must not receive subsequent automatic updates.
	call("matches", api.Input{ID: "200", Self: true, Mode: "sport", Page: 1})
	call("match-row", api.Input{ID: "200", Self: true, Match: "a"})
	if profiles := call("archives", api.Input{Name: "队友"}).([]archive.Summary); len(profiles) != 1 || profiles[0].Count != 1 {
		t.Fatal(profiles)
	}
	call("logout", api.Input{})
	call("clear", api.Input{Confirm: true})
	page := call("archive-read", api.Input{ID: "200", Mode: "leisure", Page: 1}).(archive.Page)
	if page.Total != 1 || page.Matches[0].FinalHit != "4" {
		t.Fatalf("index purge or automatic save modified peer: %+v", page)
	}
	for _, route := range []string{"archive-delete", "archives-clear"} {
		if _, err := s.Call(t.Context(), route, api.Input{ID: "200"}); err == nil {
			t.Fatalf("missing confirmation: %s", route)
		}
	}
	call("archive-delete", api.Input{ID: "200", Confirm: true})
	if profiles := call("archives", api.Input{}).([]archive.Summary); len(profiles) != 1 || profiles[0].ID != "100" {
		t.Fatal(profiles)
	}
	call("archives-clear", api.Input{Confirm: true})
	if profiles := call("archives", api.Input{}).([]archive.Summary); len(profiles) != 0 {
		t.Fatal(profiles)
	}
}

func TestArchiveBoundaries(t *testing.T) {
	for _, event := range []string{"delete", "clear", "disable", "replace", "logout", "expired"} {
		t.Run(event, func(t *testing.T) {
			reached, release := make(chan struct{}), make(chan struct{})
			var expired atomic.Bool
			s, _ := archiveServer(t, responder(func(r *http.Request) (*http.Response, error) {
				if path.Base(r.URL.Path) == "queryCountInfo" {
					close(reached)
					select {
					case <-release:
					case <-r.Context().Done():
						return nil, r.Context().Err()
					}
				}
				if path.Base(r.URL.Path) == "getReport" && expired.Load() {
					return reply(`{"code":401}`)
				}
				return archiveWire(r)
			}))
			old := s.ArchiveContext(t.Context())
			p := dashen.Profile{Player: store.Player{ID: "100", Name: "北岸#1234"}}
			if event == "delete" || event == "clear" {
				if err := s.SaveArchive(old, p, "", nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			pending := make(chan error, 1)
			go func() { _, err := s.Call(old, "profile", api.Input{Self: true}); pending <- err }()
			select {
			case <-reached:
			case err := <-pending:
				t.Fatalf("missing request: %v", err)
			}
			call := func(route string, p api.Input) { callArchive(t, s, route, p) }
			switch event {
			case "delete":
				call("archive-delete", api.Input{ID: "100", Confirm: true})
			case "clear":
				call("archives-clear", api.Input{Confirm: true})
			case "disable":
				p := s.Settings()
				p.DisableArchive = true
				call("settings", api.Input{Settings: p})
				p.DisableArchive = false
				call("settings", api.Input{Settings: p})
			case "replace":
				call("login", api.Input{Role: "888", Token: "replacement"})
			case "logout":
				call("logout", api.Input{})
			case "expired":
				expired.Store(true)
				if _, err := s.Call(t.Context(), "check", api.Input{}); !errors.Is(err, dashen.ErrExpired) {
					t.Fatal(err)
				}
			}
			close(release)
			err := <-pending
			sessionChanged := event == "logout" || event == "expired" || event == "replace"
			if (err != nil) != sessionChanged {
				t.Fatalf("unexpected effect on the original query: %v", err)
			}
			if err := s.SaveArchive(old, p, "", nil, nil); err == nil {
				t.Fatal("queued save crossed boundary")
			}
			if !sessionChanged {
				call("matches", api.Input{ID: "100", Mode: "sport", Page: 1})
				call("match-row", api.Input{ID: "100", Match: "a"})
			}
			if profiles := callArchive(t, s, "archives", api.Input{}).([]archive.Summary); len(profiles) != 0 {
				t.Fatal("late response recreated a profile")
			}
		})
	}
}

func TestArchiveOffAndFailureIsolation(t *testing.T) {
	s, db := archiveServer(t, responder(archiveWire))
	prefs := s.Settings()
	prefs.DisableArchive = true
	callArchive(t, s, "settings", api.Input{Settings: prefs})
	me := callArchive(t, s, "profile", api.Input{Self: true}).(*dashen.Profile)
	if profiles := callArchive(t, s, "archives", api.Input{}).([]archive.Summary); len(profiles) != 0 {
		t.Fatal("disabled but recorded")
	}
	if err := s.SaveArchive(t.Context(), *me, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	callArchive(t, s, "archives-clear", api.Input{Confirm: true})
	if lib := callArchive(t, s, "library", api.Input{}).(store.Library); len(lib.History) == 0 {
		t.Fatal("archive clear affected index")
	}
	prefs.DisableArchive = false
	callArchive(t, s, "settings", api.Input{Settings: prefs})
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	callArchive(t, s, "profile", api.Input{Self: true})
	if s.ArchiveIssue() == "" || s.Session()["archiveIssue"] != s.ArchiveIssue() || strings.Contains(s.ArchiveIssue(), "sql:") {
		t.Fatal("missing or unsafe write status")
	}
	s.SetArchive(nil)
	callArchive(t, s, "profile", api.Input{Self: true})
	if _, err := s.Call(t.Context(), "archives", api.Input{}); err == nil || s.ArchiveIssue() == "" {
		t.Fatal("missing database presented as an empty archive")
	}
}
