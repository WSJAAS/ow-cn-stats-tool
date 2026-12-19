// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func fixture(id string) dashen.Profile {
	return dashen.Profile{
		Player: store.Player{ID: id, Name: "测试昵称#12567", Note: "do-not-store-note", Favorite: true, Last: 123},
		Title:  "先锋", Level: "0", Hours: "1.5", Games: "21", Win: "51.22", Icon: "https://example.invalid/do-not-store-icon",
		Roles:  []dashen.Role{{Key: "tank", Current: "钻石 1", Peak: "大师 5", Win: "0", Games: "12", KDA: "3.2"}},
		Heroes: []dashen.Hero{{Name: "天使", Games: "15", Win: "60.1"}, {Name: "猎空", Games: "6"}},
	}
}

func openTest(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotPersistenceAndPrivacy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文 档案.db")
	db := openTest(t, path)
	const id = "9007199254740993"
	p := fixture(id)
	m := dashen.Match{ID: "match%_1", RoleType: "tank", Map: "国王大道", Result: "胜", Home: "0", Away: "0", Begin: "1797603300000", Duration: "0",
		Stats: dashen.Stats{Hero: "Alpha", Rank: "钻石 1", Kill: "0", Assist: "", Death: "1", Damage: "150", Heal: "8", Resist: "11", Taken: "19", Received: "3"}}
	check(t, db.SaveSnapshot(p, "sport", []dashen.Match{m, m, {}}, map[string]dashen.RowStats{m.ID: {FinalHit: "0", PartyNames: []string{"do-not-store-teammate"}}}))
	check(t, db.SaveMatches(id, "sport", []dashen.Match{m}))
	check(t, db.SaveRow(id, m.ID, dashen.RowStats{}))
	check(t, db.SaveRow(id, m.ID, dashen.RowStats{FinalHit: "0"}))
	check(t, db.Close())
	raw, err := os.ReadFile(path)
	check(t, err)
	if bytes.Contains(raw, []byte("do-not-store")) {
		t.Fatal("sensitive field found on disk")
	}
	db = openTest(t, path)
	page, err := db.Read(id, "", "", "", 1)
	check(t, err)
	p.Icon = ""
	p.Player = store.Player{ID: id, Name: p.Player.Name}
	if !reflect.DeepEqual(p, page.Profile) || page.Updated <= 0 || page.Total != 1 || len(page.Matches) != 1 {
		t.Fatalf("invalid snapshot: %+v", page)
	}
	got := page.Matches[0]
	m.FinalHit = "0"
	if got.Match != m || got.Mode != "sport" || got.PartyCount == nil || *got.PartyCount != 1 {
		t.Fatalf("missing fields, duplicate or lost supplemental data: %+v", got)
	}
	for _, q := range []string{"昵称", "54740993", "12567"} {
		rows, err := db.List(q)
		check(t, err)
		if len(rows) != 1 || rows[0].ID != id || rows[0].Count != 1 || rows[0].Updated != page.Updated {
			t.Fatal(q, rows)
		}
	}
	for _, q := range []string{"国王", "alpha", "%_", "MATCH%_1"} {
		page, err := db.Read(id, "sport", "tank", q, 1)
		check(t, err)
		if page.Total != 1 {
			t.Fatal(q, page.Total)
		}
	}
	for _, q := range []string{"' OR 1=1 --", "%__"} {
		page, err := db.Read(id, "", "", q, 1)
		check(t, err)
		if page.Total != 0 {
			t.Fatal(q, page.Total)
		}
	}
}

func TestArchiveDeleteIsolationAndNoResurrection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.db")
	db := openTest(t, path)
	for i := range 2 {
		if i > 0 {
			check(t, db.Close())
			db = openTest(t, path)
		}
		for key, want := range map[string]int{"foreign_keys": 1, "busy_timeout": 3000, "secure_delete": 1, "user_version": 1} {
			var got int
			check(t, db.conn.QueryRow("PRAGMA "+key).Scan(&got))
			if got != want {
				t.Fatalf("%s=%d, want %d", key, got, want)
			}
		}
	}
	m := dashen.Match{ID: "same", Map: "花村", RoleType: "dps"}
	for _, id := range []string{"a", "b"} {
		check(t, db.SaveProfile(fixture(id)))
		check(t, db.SaveMatches(id, "leisure", []dashen.Match{m}))
	}
	check(t, db.SaveRow("a", m.ID, dashen.RowStats{FinalHit: "3", PartyNames: []string{}}))
	a, err := db.Read("a", "", "", "", 1)
	check(t, err)
	if a.Matches[0].PartyCount == nil || *a.Matches[0].PartyCount != 0 {
		t.Fatal("expected a known zero")
	}
	check(t, db.Delete("a"))
	check(t, db.Close())
	db = openTest(t, path)
	for _, table := range []string{"roles", "heroes", "matches"} {
		var rows int
		check(t, db.conn.QueryRow("SELECT count(*) FROM "+table+" WHERE player_id=?", "a").Scan(&rows))
		if rows != 0 {
			t.Fatalf("deleted %s remain: %d", table, rows)
		}
	}
	check(t, db.SaveMatches("a", "leisure", []dashen.Match{m}))
	check(t, db.SaveRow("a", m.ID, dashen.RowStats{FinalHit: "99"}))
	if _, err = db.Read("a", "", "", "", 1); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("late write recreated a deleted player", err)
	}
	b, err := db.Read("b", "leisure", "dps", "", 1)
	check(t, err)
	if len(b.Matches) != 1 || b.Matches[0].FinalHit != "" || b.Matches[0].PartyCount != nil {
		t.Fatal("mixed two players in the same match")
	}
	check(t, db.SaveProfile(fixture("a")))
	a, err = db.Read("a", "", "", "", 1)
	check(t, err)
	if a.Total != 0 {
		t.Fatal("recreating a card revived deleted matches")
	}
	check(t, db.Clear())
	for _, table := range []string{"profiles", "roles", "heroes", "matches"} {
		var n int
		check(t, db.conn.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if n != 0 {
			t.Fatal(table, n)
		}
	}
}

func TestArchiveFiltersAndTimeOrdering(t *testing.T) {
	db := openTest(t, ":memory:")
	check(t, db.SaveProfile(fixture("p")))
	var matches []dashen.Match
	for i := range PageSize + 1 {
		matches = append(matches, dashen.Match{ID: fmt.Sprint(i), RoleType: "healer", Begin: fmt.Sprint(1700000000 + i), Stats: dashen.Stats{Hero: "天使"}})
	}
	check(t, db.SaveMatches("p", "sport", matches))
	check(t, db.SaveMatches("p", "leisure", []dashen.Match{{ID: "old", Begin: "1600000000000", RoleType: "tank"}, {ID: "latest", Begin: "2026-01-01T01:00:00Z"}}))
	for _, tc := range []struct {
		mode, role        string
		num, total, count int
		first             string
	}{
		{"", "", 1, 23, 20, "latest"}, {"", "", 2, 23, 3, "1"}, {"sport", "healer", 2, 21, 1, "0"}, {"leisure", "tank", 1, 1, 1, "old"}, {"leisure", "healer", 1, 0, 0, ""}, {"", "", math.MaxInt, 23, 0, ""}, {"", "", 0, 23, 0, ""},
	} {
		page, err := db.Read("p", tc.mode, tc.role, "", tc.num)
		check(t, err)
		if page.Total != tc.total || len(page.Matches) != tc.count || page.Matches == nil || (tc.count > 0 && page.Matches[0].ID != tc.first) {
			t.Errorf("bad page for %+v: %+v", tc, page)
		}
	}
}

func TestSnapshotTransactionAndPartialProfile(t *testing.T) {
	db := openTest(t, ":memory:")
	p := fixture("1")
	check(t, db.SaveProfile(p))
	p.Player.Name = "新名字"
	p.Roles = nil
	p.Heroes = nil
	p.Win = ""
	if err := db.SaveSnapshot(p, "invalid", []dashen.Match{{ID: "1"}}, nil); err == nil {
		t.Fatal("invalid queue accepted")
	}
	page, err := db.Read("1", "", "", "", 1)
	check(t, err)
	if page.Profile.Player.Name == p.Player.Name || page.Total != 0 || len(page.Profile.Roles) != 1 {
		t.Fatal("partial transaction committed")
	}
	p.Warning = "summary unavailable"
	check(t, db.SaveProfile(p))
	page, err = db.Read("1", "", "", "", 1)
	check(t, err)
	if page.Profile.Player.Name != p.Player.Name || page.Profile.Win != "51.22" || len(page.Profile.Heroes) != 2 || page.Profile.Warning != "" {
		t.Fatal("partial response lost prior summary")
	}
	p.Warning = ""
	check(t, db.SaveProfile(p))
	page, err = db.Read("1", "", "", "", 1)
	check(t, err)
	if len(page.Profile.Roles)+len(page.Profile.Heroes) > 0 {
		t.Fatal("old season was not replaced")
	}
}

func TestRejectUnrelatedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	db, err := sql.Open("sqlite", path)
	check(t, err)
	_, err = db.Exec("CREATE TABLE original(value TEXT); INSERT INTO original VALUES('keep')")
	check(t, err)
	check(t, db.Close())
	before, err := os.ReadFile(path)
	check(t, err)
	if d, err := Open(path); err == nil {
		d.Close()
		t.Fatal("accepted unrelated database")
	}
	after, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("modified unrelated file")
	}
}
