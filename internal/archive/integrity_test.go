// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

// These fixtures simulate damage from outside the application. Opening a
// bad file must not migrate it or silently turn it into an empty archive.
func TestArchiveRejectsDamagedFiles(t *testing.T) {
	for name, damage := range map[string]string{
		"plain-text":      "",
		"truncated":       "",
		"future":          "PRAGMA user_version=3",
		"missing-table":   "DROP TABLE roles",
		"missing-season":  "DROP TABLE season_stats",
		"orphan-season":   "INSERT INTO season_stats VALUES('missing','25','0','0')",
		"missing-scope":   "ALTER TABLE matches DROP COLUMN seen_default",
		"missing-column":  "ALTER TABLE matches DROP COLUMN received",
		"missing-cascade": "DROP TABLE heroes; CREATE TABLE heroes(player_id TEXT NOT NULL,slot INTEGER NOT NULL,name TEXT NOT NULL,games TEXT NOT NULL,win TEXT NOT NULL, PRIMARY KEY(player_id,slot)) STRICT",
		"orphan-role":     "DELETE FROM heroes; DELETE FROM matches; DELETE FROM profiles WHERE player_id='me'",
		"orphan-hero":     "DELETE FROM roles; DELETE FROM matches; DELETE FROM profiles WHERE player_id='me'",
		"orphan-match":    "DELETE FROM roles; DELETE FROM heroes; DELETE FROM profiles WHERE player_id='me'",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "profiles.db")
			d := openTest(t, path)
			for _, id := range []string{"aaa", "me", "zzz"} {
				check(t, d.SaveSnapshot(fixture(id), "sport", []dashen.Match{{ID: "old"}}, nil))
			}
			check(t, d.Close())
			switch name {
			case "plain-text":
				check(t, os.WriteFile(path, []byte("not an archive"), 0600))
			case "truncated":
				check(t, os.Truncate(path, 256))
			default:
				damageFile(t, path, damage)
			}
			before, err := os.ReadFile(path)
			check(t, err)
			if reopened, err := Open(path); err == nil {
				reopened.Close()
				t.Fatal("invalid archive accepted")
			}
			after, err := os.ReadFile(path)
			check(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("damaged archive modified on open")
			}
		})
	}
}

func damageFile(t *testing.T, path, sqlText string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	check(t, err)
	defer db.Close()
	_, err = db.Exec("PRAGMA foreign_keys=OFF; " + sqlText)
	check(t, err)
}

func TestArchiveDeleteOrphansWhileOpen(t *testing.T) {
	for _, all := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "profiles.db")
		db := openTest(t, path)
		for _, id := range []string{"me", "other"} {
			check(t, db.SaveSnapshot(fixture(id), "sport", []dashen.Match{{ID: "old"}}, nil))
		}
		damageFile(t, path, "DELETE FROM profiles WHERE player_id='me'")
		if all {
			check(t, db.Clear())
		} else {
			check(t, db.Delete("me"))
		}
		check(t, db.Close())
		db = openTest(t, path)
		for _, table := range []string{"roles", "heroes", "matches"} {
			var n int
			check(t, db.conn.QueryRow("SELECT count(*) FROM "+table+" WHERE player_id='me'").Scan(&n))
			if n != 0 {
				t.Fatalf("clearAll=%v: %s retains %d orphans", all, table, n)
			}
		}
		profiles, err := db.List("")
		check(t, err)
		if all && len(profiles) != 0 || !all && (len(profiles) != 1 || profiles[0].ID != "other" || profiles[0].Count != 1) {
			t.Fatal("wrong scope", profiles)
		}
		check(t, db.SaveProfile(fixture("me")))
		page, err := db.Read("me", "", "", "", 1)
		check(t, err)
		if page.Total != 0 {
			t.Fatal("deleted matches reappeared")
		}
	}
}

func TestArchiveIntegritySeeksByPlayer(t *testing.T) {
	db := openTest(t, ":memory:")
	for _, table := range []string{"roles", "heroes", "matches", "season_stats", "season_roles", "season_heroes"} {
		rows, err := db.conn.Query("EXPLAIN QUERY PLAN " + orphanQuery(table))
		check(t, err)
		defer rows.Close()
		var seek bool
		for rows.Next() {
			var id, parent, index int
			var step string
			check(t, rows.Scan(&id, &parent, &index, &step))
			if strings.Contains(step, "SCAN "+table) {
				t.Fatalf("full scan on open: %s", step)
			}
			if strings.Contains(step, "SEARCH "+table) && strings.Contains(step, "player_id>?") {
				seek = true
				t.Log(step)
			}
		}
		check(t, rows.Err())
		if !seek {
			t.Fatalf("missing indexed next-player lookup for %s", table)
		}
	}
}

func TestArchiveDeleteRollback(t *testing.T) {
	db := openTest(t, ":memory:")
	check(t, db.SaveSnapshot(fixture("me"), "sport", []dashen.Match{{ID: "a"}}, nil))
	_, err := db.conn.Exec("CREATE TRIGGER fail_delete BEFORE DELETE ON profiles BEGIN SELECT RAISE(ABORT,'test failure'); END")
	check(t, err)
	for _, remove := range []func() error{func() error { return db.Delete("me") }, db.Clear} {
		if err = remove(); err == nil {
			t.Fatal("forced delete unexpectedly succeeded")
		}
		page, err := db.Read("me", "", "", "", 1)
		check(t, err)
		if len(page.Profile.Roles) != 1 || len(page.Profile.Heroes) != 2 || page.Total != 1 {
			t.Fatal("partial delete after failure", page)
		}
	}
}
