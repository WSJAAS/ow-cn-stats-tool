// SPDX-License-Identifier: GPL-3.0-only

package api_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func TestReportPreviewIdentityAndRestore(t *testing.T) {
	dir := t.TempDir()
	db, err := archive.Open(filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// A matching name and a pasted ID do not establish a verified owner.
	const pasted = `{"role_id":"107","token":"fixture","nick":"北岸#1234","verified_owner":"200"}`
	s := server(t, dir, responder(archiveWire))
	s.SetArchive(db)
	callArchive(t, s, "login", api.Input{Token: pasted})
	for _, id := range []string{"100", "200"} {
		p := dashen.Profile{Player: store.Player{ID: id, Name: "北岸#1234"}}
		if err := s.SaveArchive(t.Context(), p, "sport", []dashen.Match{{ID: "m" + id}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"", "100", "200"} {
		if _, ok := s.ReportPreview(t.Context(), id, "sport"); ok {
			t.Fatal("unverified player selected from an archive")
		}
	}
	callArchive(t, s, "profile", api.Input{Self: true})
	callArchive(t, s, "matches", api.Input{ID: "100", Mode: "leisure", Page: 1})
	callArchive(t, s, "match-row", api.Input{ID: "100", Match: "a"})
	p, ok := s.ReportPreview(t.Context(), "100", "leisure")
	i := slices.IndexFunc(p.Matches, func(m archive.Match) bool { return m.ID == "a" })
	if !ok || p.Profile.Player.ID != "100" || len(p.Matches) != 2 || i < 0 || p.Matches[i].FinalHit != "0" ||
		p.Matches[i].PartyCount == nil || *p.Matches[i].PartyCount != 1 {
		t.Fatalf("preview lost the owner's row data: %+v", p)
	}
	if _, ok = s.ReportPreview(t.Context(), "200", "sport"); ok {
		t.Fatal("manual peer archive returned as self")
	}
	if _, ok = s.ReportPreview(t.Context(), "", ""); ok {
		t.Fatal("preview mixed queues")
	}
	offline := server(t, dir, responder(func(*http.Request) (*http.Response, error) {
		t.Error("preview performed a network call")
		return nil, errors.New("no network")
	}))
	offline.SetArchive(db)
	p, ok = offline.ReportPreview(t.Context(), "", "sport")
	if !ok || p.Profile.Player.ID != "100" || len(p.Matches) != 1 || p.Matches[0].ID != "m100" {
		t.Fatalf("restored the wrong owner or queue: %+v", p)
	}
	if _, ok = offline.ReportPreview(t.Context(), "100", "sport"); ok {
		t.Fatal("stored owner was promoted to live identity")
	}
}

func TestReportPreviewBoundaries(t *testing.T) {
	s, _ := archiveServer(t, responder(archiveWire))
	call := func(route string, p api.Input) { callArchive(t, s, route, p) }
	call("profile", api.Input{Self: true})
	check := func(ctx context.Context, want bool) {
		t.Helper()
		p, got := s.ReportPreview(ctx, "", "sport")
		if got != want || (!want && p.Profile.Player.ID != "") {
			t.Fatalf("preview available = %t, expected %t", got, want)
		}
	}
	stamp := s.ArchiveContext(t.Context())
	check(stamp, true)
	if !s.ReportPreviewCurrent(stamp) {
		t.Fatal("fresh preview rejected")
	}
	ctx, cancel := context.WithCancel(stamp)
	cancel()
	check(ctx, false)
	if s.ReportPreviewCurrent(ctx) {
		t.Fatal("canceled preview accepted")
	}
	settings := s.Settings()
	settings.DisableArchive = true
	call("settings", api.Input{Settings: settings})
	check(t.Context(), false)
	settings.DisableArchive = false
	call("settings", api.Input{Settings: settings})
	check(stamp, false)
	check(t.Context(), true)
	stamp = s.ArchiveContext(t.Context())
	call("archive-delete", api.Input{ID: "100", Confirm: true})
	check(t.Context(), false)
	call("profile", api.Input{Self: true})
	check(stamp, false)
	if s.ReportPreviewCurrent(stamp) {
		t.Fatal("queued preview crossed deletion")
	}
	check(t.Context(), true)
	stamp = s.ArchiveContext(t.Context())
	call("login", api.Input{Role: "888", Token: "replacement"})
	check(t.Context(), false)
	check(stamp, false)
	call("profile", api.Input{Self: true})
	check(t.Context(), true)
	call("logout", api.Input{})
	check(t.Context(), false)
}

func TestReportPreviewCannotOverwriteReplacedVault(t *testing.T) {
	dir := t.TempDir()
	s := server(t, dir, responder(archiveWire))
	callArchive(t, s, "login", api.Input{Role: "107", Token: "fixture"})
	path := filepath.Join(dir, "credential.dat")
	callArchive(t, s, "profile", api.Input{Self: true})
	if _, owner, err := auth.LoadWithOwner(path); err != nil || owner != "" {
		t.Fatal("owner persisted without an available archive")
	}
	db, err := archive.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s.SetArchive(db)
	other := auth.Credential{Role: "888", Token: "replacement"}
	if err := auth.Save(path, other); err != nil {
		t.Fatal(err)
	}
	callArchive(t, s, "profile", api.Input{Self: true})
	if saved, owner, err := auth.LoadWithOwner(path); err != nil || saved != other || owner != "" {
		t.Fatal("the old session changed a replacement vault")
	}
}
