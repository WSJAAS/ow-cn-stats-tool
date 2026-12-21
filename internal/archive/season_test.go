// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

func TestArchiveSeasonsAndPrivacy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.db")
	db := openTest(t, path)
	p := fixture("me")
	p.Season, p.Games, p.Win = "25", "8", "75"
	p.Roles[0].Current, p.Heroes[0].Name = "白金 2", "卢西奥"
	check(t, db.SaveSnapshot(p, "sport", []dashen.Match{{ID: "m", Season: "25"}}, map[string]dashen.RowStats{
		"m": {PartyNames: []string{"do-not-store-teammate"}, FinalHit: "0"},
	}))
	blank, err := db.Read("me", "", "", "", 1)
	check(t, err)
	if blank.Profile.Games != "" || blank.Profile.Win != "" || len(blank.Profile.Roles)+len(blank.Profile.Heroes) != 0 {
		t.Fatalf("first historical card polluted default statistics: %+v", blank)
	}
	// Partial historical replies preserve only that season's last complete card.
	p.Warning, p.Games, p.Win, p.Heroes, p.Roles = "do-not-store-warning", "", "", nil, nil
	check(t, db.SaveProfile(p))
	check(t, db.SaveProfile(fixture("me")))
	other := fixture("me")
	other.Season, other.Games = "100", "900"
	check(t, db.SaveProfile(other))
	check(t, db.SaveMatches("me", "leisure", []dashen.Match{{ID: "only-row", Season: "23"}, {ID: "current"}}))
	check(t, db.Close())
	raw, err := os.ReadFile(path)
	check(t, err)
	if bytes.Contains(raw, []byte("do-not-store")) {
		t.Fatal("private field in numbered season")
	}
	reader, err := OpenReadOnly(path)
	check(t, err)
	defer reader.Close()
	all, err := reader.Read("me", "", "", "", 1)
	check(t, err)
	if all.Total != 3 || all.Profile.Games != "21" || all.Profile.Season != "" || len(all.Profile.Roles) != 1 ||
		all.Profile.Roles[0].Current != "钻石 1" || !slices.Equal(all.Seasons, []string{"100", "25", "23"}) {
		t.Fatalf("wrong all-season page: %+v", all)
	}
	history, err := reader.ReadSeason("me", "sport", "", "", 1, "25")
	check(t, err)
	got := history.Profile
	if got.Season != "25" || got.Games != "8" || got.Win != "75" || len(got.Roles) != 1 || got.Roles[0].Current != "白金 2" ||
		len(got.Heroes) != 2 || got.Heroes[0].Name != "卢西奥" || history.Total != 1 || history.Matches[0].Season != "25" ||
		history.Matches[0].FinalHit != "0" || history.Matches[0].PartyCount == nil || *history.Matches[0].PartyCount != 1 {
		t.Fatalf("wrong ranked snapshot: %+v", history)
	}
	for season, total := range map[string]int{"23": 1, "24": 0} {
		page, err := reader.ReadSeason("me", "", "", "", 1, season)
		check(t, err)
		p := page.Profile
		if page.Total != total || p.Player.ID != "me" || p.Player.Name == "" || p.Season != season || p.Win != "" || p.Games != "" || len(p.Roles)+len(p.Heroes) != 0 {
			t.Fatalf("missing card reused another season: %+v", page)
		}
	}
	if err := reader.SaveProfile(other); err == nil {
		t.Fatal("read-only connection wrote historical data")
	}
}

func TestMatchSeenInBothLists(t *testing.T) {
	db := openTest(t, ":memory:")
	check(t, db.SaveProfile(fixture("me")))
	for i, rows := range [][]dashen.Match{
		{{ID: "a"}, {ID: "b", Season: "26"}, {ID: "default"}, {ID: "numbered", Season: "26"}},
		{{ID: "a", Season: "26"}, {ID: "b"}},
		{{ID: "a"}, {ID: "b", Season: "26"}},
	} {
		check(t, db.SaveMatches("me", "sport", rows))
		if i == 0 {
			check(t, db.SaveRow("me", "a", dashen.RowStats{FinalHit: "3"}))
		}
	}
	all, err := db.Read("me", "", "", "", 1)
	check(t, err)
	if all.Total != 4 || len(all.Seasons) != 1 {
		t.Fatal("duplicates", all)
	}
	for _, m := range all.Matches {
		if m.ID != "default" && m.Season != "26" {
			t.Fatal("lost explicit season", m)
		}
	}
	for season, excluded := range map[string]string{"": "numbered", "26": "default"} {
		page, err := db.ReadSeason("me", "", "", "", 1, season)
		check(t, err)
		if page.Total != 3 {
			t.Fatalf("bad membership for %q: %+v", season, page)
		}
		for _, m := range page.Matches {
			if m.ID == excluded || m.Season != season || m.ID == "a" && m.FinalHit != "3" {
				t.Fatal("mixed scope", m)
			}
		}
	}
}

func TestSeasonFilteringAndRollback(t *testing.T) {
	db := openTest(t, ":memory:")
	p := fixture("me")
	p.Season = "25"
	check(t, db.SaveProfile(p))
	var rows []dashen.Match
	for i := range PageSize + 1 {
		rows = append(rows, dashen.Match{ID: fmt.Sprint(i), Season: "25", RoleType: "tank", Map: "花村", Begin: fmt.Sprint(i + 1)})
	}
	rows = append(rows, dashen.Match{ID: "other", Season: "24", RoleType: "tank", Map: "花村"})
	check(t, db.SaveMatches("me", "sport", rows))
	page, err := db.ReadSeason("me", "sport", "tank", "花", 2, "25")
	check(t, err)
	if page.Total != PageSize+1 || len(page.Matches) != 1 || page.Matches[0].ID != "0" || !slices.Equal(page.Seasons, []string{"25", "24"}) {
		t.Fatal(page)
	}
	p.Games = "77"
	if err := db.SaveSnapshot(p, "sport", []dashen.Match{{ID: "new", Season: "25"}, {ID: "bad", Season: "025"}}, nil); err == nil {
		t.Fatal("invalid row season")
	}
	page, err = db.ReadSeason("me", "", "", "", 1, "25")
	check(t, err)
	if page.Profile.Games != "21" || page.Total != PageSize+1 {
		t.Fatal("partial snapshot committed", page)
	}
	p.Season = "25?"
	if db.SaveProfile(p) == nil {
		t.Fatal("invalid card season")
	}
	if _, err := db.ReadSeason("me", "", "", "", 1, "025"); err == nil {
		t.Fatal("invalid season filter")
	}
}

func TestDeleteSeasonData(t *testing.T) {
	db := openTest(t, ":memory:")
	for _, id := range []string{"a", "b"} {
		p := fixture(id)
		p.Season = "25"
		check(t, db.SaveSnapshot(p, "sport", []dashen.Match{{ID: "shared", Season: "25"}}, nil))
	}
	check(t, db.Delete("a"))
	if _, err := db.ReadSeason("a", "", "", "", 1, "25"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	b, err := db.ReadSeason("b", "", "", "", 1, "25")
	check(t, err)
	if b.Total != 1 || b.Profile.Games != "21" {
		t.Fatal("deleted another player", b)
	}
	check(t, db.Clear())
	for _, table := range archiveTables {
		var count int
		check(t, db.conn.QueryRow("SELECT count(*) FROM "+table.name).Scan(&count))
		if count != 0 {
			t.Fatal("retained data", table.name, count)
		}
	}
}

// Create a v1 file with the original schema, never copy a user's database.
func legacyFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profiles.db")
	damageFile(t, path, schemaV1+`
 INSERT INTO profiles VALUES('me','测试','先锋','1','100','8','75',100);
 INSERT INTO roles VALUES('me',0,'tank','白金','大师','8','75','1');
 INSERT INTO heroes VALUES('me',0,'天使','1','0');
 INSERT INTO matches VALUES('me','old','sport',1,'1','0','tank','花村','天使','白金','胜','1','0',
 '3','4','5','0','6','7','8','9','10',2);`)
	return path
}

func TestSeasonMigration(t *testing.T) {
	path := legacyFixture(t)
	before, err := os.ReadFile(path)
	check(t, err)
	reader, err := OpenReadOnly(path)
	check(t, err)
	defer reader.Close()
	checkLegacy := func(db *DB) {
		t.Helper()
		def, err := db.ReadSeason("me", "", "", "", 1, "")
		check(t, err)
		if def.Total != 1 || def.Profile.Games != "8" || len(def.Profile.Roles) != 1 || len(def.Profile.Heroes) != 1 || def.Matches[0].FinalHit != "0" ||
			def.Matches[0].Season != "" || def.Matches[0].PartyCount == nil || *def.Matches[0].PartyCount != 2 {
			t.Fatal("v1 data loss", def)
		}
		old, err := db.ReadSeason("me", "", "", "", 1, "25")
		check(t, err)
		if old.Total != 0 || old.Profile.Games != "" || len(old.Seasons) != 0 || len(old.Profile.Roles) != 0 {
			t.Fatal("guessed a season", old)
		}
	}
	checkLegacy(reader)
	after, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("read-only open migrated the file")
	}
	db := openTest(t, path)
	checkLegacy(db)
	check(t, db.SaveMatches("me", "sport", []dashen.Match{{ID: "new", Season: "25"}}))
	page, err := reader.ReadSeason("me", "", "", "", 1, "25")
	check(t, err)
	if page.Total != 1 || page.Matches[0].ID != "new" {
		t.Fatal("reader missed v2 changes", page)
	}
}

func TestSeasonMigrationFailureLeavesV1Intact(t *testing.T) {
	for _, damage := range []string{"DROP TABLE heroes", "DELETE FROM profiles", "CREATE TABLE season_stats(note TEXT)"} {
		path := legacyFixture(t)
		damageFile(t, path, damage)
		before, err := os.ReadFile(path)
		check(t, err)
		if db, err := Open(path); err == nil {
			db.Close()
			t.Fatal("accepted invalid v1", damage)
		}
		after, err := os.ReadFile(path)
		check(t, err)
		if !bytes.Equal(before, after) {
			t.Fatal("modified invalid v1", damage)
		}
	}
}
