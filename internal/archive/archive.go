// SPDX-License-Identifier: GPL-3.0-only

// Package archive stores offline player snapshots, separately from the search
// index. Only the columns listed here can reach disk. Never serialize API data.
package archive

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	"ow-cn-stats-tool/internal/dashen"
)

const PageSize = 20

type DB struct{ conn *sql.DB }

type Summary struct {
	ID, Name string
	Updated  int64 // Unix milliseconds
	Count    int
}

type Page struct {
	Profile dashen.Profile
	Seasons []string
	Updated int64
	Matches []Match
	Total   int
}

type Match struct {
	dashen.Match
	Mode       string
	PartyCount *int
}

const schemaV1 = `
CREATE TABLE profiles(
 player_id TEXT PRIMARY KEY, name TEXT NOT NULL, title TEXT NOT NULL,
 level TEXT NOT NULL, hours TEXT NOT NULL, games TEXT NOT NULL, win TEXT NOT NULL,
 updated INTEGER NOT NULL
) STRICT;
CREATE TABLE roles(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 slot INTEGER NOT NULL, role TEXT NOT NULL, current_rank TEXT NOT NULL, peak TEXT NOT NULL,
 games TEXT NOT NULL, win TEXT NOT NULL, kda TEXT NOT NULL,
 PRIMARY KEY(player_id,slot)
) STRICT;
CREATE TABLE heroes(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 slot INTEGER NOT NULL, name TEXT NOT NULL, games TEXT NOT NULL, win TEXT NOT NULL,
 PRIMARY KEY(player_id,slot)
) STRICT;
CREATE TABLE matches(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 match_id TEXT NOT NULL, mode TEXT NOT NULL CHECK(mode IN ('sport','leisure')),
 started_ms INTEGER NOT NULL, started TEXT NOT NULL, duration TEXT NOT NULL,
 role TEXT NOT NULL, map TEXT NOT NULL, hero TEXT NOT NULL, rank TEXT NOT NULL,
 result TEXT NOT NULL, home TEXT NOT NULL, away TEXT NOT NULL,
 kills TEXT NOT NULL, assists TEXT NOT NULL, deaths TEXT NOT NULL, final_hit TEXT NOT NULL,
 damage TEXT NOT NULL, heal TEXT NOT NULL, resist TEXT NOT NULL,
 taken TEXT NOT NULL, received TEXT NOT NULL, party_count INTEGER,
 PRIMARY KEY(player_id,match_id)
) STRICT;
CREATE INDEX archive_time ON matches(player_id,started_ms DESC,match_id DESC);
CREATE INDEX archive_mode_role ON matches(player_id,mode,role,started_ms DESC,match_id DESC);
CREATE INDEX archive_role ON matches(player_id,role,started_ms DESC,match_id DESC);
CREATE INDEX archive_hero_map ON matches(player_id,hero,map);
PRAGMA application_id=0x4F575041;
PRAGMA user_version=1;`

// Additive only. A match can appear under both the server default and a
// numbered season. Keep one copy of the match and its supplemental stats.
// A v1 match has no known number, even if its timestamp looks recent.
const seasonSchema = `
ALTER TABLE matches ADD COLUMN season TEXT NOT NULL DEFAULT '';
ALTER TABLE matches ADD COLUMN seen_default INTEGER NOT NULL DEFAULT 1 CHECK(seen_default IN (0,1));
CREATE INDEX archive_season ON matches(player_id,season,started_ms DESC,match_id DESC);
CREATE TABLE season_stats(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 season TEXT NOT NULL, games TEXT NOT NULL, win TEXT NOT NULL,
 PRIMARY KEY(player_id,season)
) STRICT;
CREATE TABLE season_roles(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 season TEXT NOT NULL, slot INTEGER NOT NULL, role TEXT NOT NULL,
 current_rank TEXT NOT NULL, peak TEXT NOT NULL, games TEXT NOT NULL, win TEXT NOT NULL, kda TEXT NOT NULL,
 PRIMARY KEY(player_id,season,slot)
) STRICT;
CREATE TABLE season_heroes(
 player_id TEXT NOT NULL REFERENCES profiles ON DELETE CASCADE,
 season TEXT NOT NULL, slot INTEGER NOT NULL, name TEXT NOT NULL, games TEXT NOT NULL, win TEXT NOT NULL,
 PRIMARY KEY(player_id,season,slot)
) STRICT;
PRAGMA user_version=2;`

func Open(path string) (*DB, error) {
	if path == "" || strings.ContainsAny(path, "?\x00") {
		return nil, errors.New("无效的档案路径")
	}
	// Match the desktop index's compatibility with Windows filesystems where
	// SQLite can open an existing file but fails to create one. Never truncate.
	if path != ":memory:" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err == nil {
			if err = f.Close(); err != nil {
				return nil, err
			}
		} else if !os.IsExist(err) {
			return nil, err
		}
	}
	return openDB(path+"?_busy_timeout=3000&_foreign_keys=on&_pragma=secure_delete(ON)", true)
}

// OpenReadOnly permits queries against an existing archive while the desktop
// may be writing. Keep SQLite's normal locking and skip schema initialization.
func OpenReadOnly(path string) (*DB, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("无效的档案文件")
	}
	// SQLite honors mode=ro only for file: URIs. Escape literal # and %.
	uri := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(path), RawQuery: "mode=ro&_query_only=1&_busy_timeout=3000"}
	return openDB(uri.String(), false)
}

func openDB(dsn string, initialize bool) (*DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	d := &DB{conn}
	if err := d.transaction(func(tx *sql.Tx) error { return checkSchema(tx, initialize) }); err != nil {
		conn.Close()
		return nil, err
	}
	return d, nil
}

func checkSchema(tx *sql.Tx, initialize bool) error {
	var app, version, objects int
	err := tx.QueryRow(`SELECT application_id,user_version,(SELECT count(*) FROM sqlite_schema)
 FROM pragma_application_id,pragma_user_version`).Scan(&app, &version, &objects)
	if err != nil {
		return err
	}
	if initialize && app == 0 && version == 0 && objects == 0 {
		_, err = tx.Exec(schemaV1 + seasonSchema)
		return err
	}
	if app != 0x4F575041 || version != 1 && version != 2 {
		return errors.New("档案数据库格式或版本不兼容")
	}
	if version == 1 {
		if err := verifyArchive(tx, v1Tables); err != nil || !initialize {
			return err
		}
		// checkSchema runs inside a transaction. Any failure, including a
		// name collision, must roll back both ALTERs and the version marker.
		if _, err := tx.Exec(seasonSchema); err != nil {
			return err
		}
	}
	return verifyArchive(tx, archiveTables)
}

func (d *DB) Close() error { return d.conn.Close() }

func (d *DB) transaction(f func(*sql.Tx) error) error {
	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// The default summary continues to use the v1 tables. Numbered seasons
// share only the player's identity, never their games, roles or heroes.
func statScope(id, season string) (prefix, filter string, args []any) {
	if season == "" {
		return "", " WHERE player_id=?", []any{id}
	}
	return "season_", " WHERE player_id=? AND season=?", []any{id, season}
}

func saveProfile(tx *sql.Tx, p dashen.Profile) error {
	id := p.Player.ID
	if id == "" || p.Player.Name == "" {
		return errors.New("缺少玩家编号或名称")
	}
	if !dashen.ValidSeason(p.Season) {
		return errors.New("无效的赛季编号")
	}
	// A partial card must not destroy the last complete ranked summary.
	keepDefault := p.Warning != "" || p.Season != ""
	games, win := p.Games, p.Win
	if keepDefault {
		games, win = "", ""
	}
	_, err := tx.Exec(`INSERT INTO profiles (player_id,name,title,level,hours,games,win,updated)
   VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(player_id) DO UPDATE SET
   name=excluded.name,title=excluded.title,level=excluded.level,hours=excluded.hours,
   games=CASE WHEN ? THEN profiles.games ELSE excluded.games END,
   win=CASE WHEN ? THEN profiles.win ELSE excluded.win END,updated=excluded.updated`,
		id, p.Player.Name, p.Title, p.Level, p.Hours, games, win, time.Now().UnixMilli(), keepDefault, keepDefault)
	if err != nil || p.Warning != "" {
		return err
	}
	if p.Season != "" {
		if _, err = tx.Exec(`INSERT INTO season_stats VALUES(?,?,?,?) ON CONFLICT(player_id,season)
 DO UPDATE SET games=excluded.games,win=excluded.win`, id, p.Season, p.Games, p.Win); err != nil {
			return err
		}
	}
	prefix, filter, key := statScope(id, p.Season)
	for _, table := range []string{"roles", "heroes"} {
		if _, err = tx.Exec("DELETE FROM "+prefix+table+filter, key...); err != nil {
			return err
		}
	}
	bind := strings.Repeat("?,", len(key))
	for i, r := range p.Roles {
		if _, err = tx.Exec("INSERT INTO "+prefix+"roles VALUES("+bind+"?,?,?,?,?,?,?)",
			append(key, i, r.Key, r.Current, r.Peak, r.Games, r.Win, r.KDA)...); err != nil {
			return err
		}
	}
	for i, h := range p.Heroes {
		if _, err = tx.Exec("INSERT INTO "+prefix+"heroes VALUES("+bind+"?,?,?,?)", append(key, i, h.Name, h.Games, h.Win)...); err != nil {
			return err
		}
	}
	return nil
}

func startedMillis(s string) int64 {
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 && n <= 8.64e15 {
		if n < 1e11 {
			return int64(n * 1000)
		}
		return int64(n)
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if ts, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return ts.UnixMilli()
		}
	}
	return 0
}

// Keep all identifiers and display values as text. A missing statistic is
// distinct from "0". List refreshes generally omit final blows and parties.
const matchStats = "started,duration,role,map,hero,rank,result,home,away," +
	"kills,assists,deaths,final_hit,damage,heal,resist,taken,received"
const matchColumns = "match_id,mode," + matchStats

const saveMatch = `INSERT INTO matches (player_id,started_ms,` + matchColumns + `,season,seen_default)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(player_id,match_id) DO UPDATE SET
 season=coalesce(nullif(excluded.season,''),matches.season),
 seen_default=max(matches.seen_default,excluded.seen_default),
 mode=excluded.mode,started_ms=excluded.started_ms,started=excluded.started,duration=excluded.duration,
 role=excluded.role,map=excluded.map,hero=excluded.hero,rank=excluded.rank,result=excluded.result,
 home=excluded.home,away=excluded.away,kills=excluded.kills,assists=excluded.assists,deaths=excluded.deaths,
 final_hit=coalesce(nullif(excluded.final_hit,''),matches.final_hit),
 damage=excluded.damage,heal=excluded.heal,resist=excluded.resist,taken=excluded.taken,received=excluded.received`

func (d *DB) SaveProfile(p dashen.Profile) error {
	return d.SaveSnapshot(p, "", nil, nil)
}

// SaveSnapshot commits a manually selected card and its displayed matches as
// a unit. Only extras belonging to those rows are eligible for persistence.
func (d *DB) SaveSnapshot(p dashen.Profile, mode string, rows []dashen.Match, extras map[string]dashen.RowStats) error {
	return d.transaction(func(tx *sql.Tx) error {
		if err := saveProfile(tx, p); err != nil {
			return err
		}
		return saveMatches(tx, p.Player.ID, mode, rows, extras)
	})
}

func (d *DB) SaveMatches(id, mode string, rows []dashen.Match) error {
	if len(rows) == 0 {
		return nil
	}
	return d.transaction(func(tx *sql.Tx) error {
		updated, err := tx.Exec("UPDATE profiles SET updated=? WHERE player_id=?", time.Now().UnixMilli(), id)
		if err != nil {
			return err
		}
		if n, err := updated.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return saveMatches(tx, id, mode, rows, nil)
	})
}

func saveMatches(tx *sql.Tx, id, mode string, rows []dashen.Match, extras map[string]dashen.RowStats) error {
	if len(rows) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(saveMatch)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, m := range rows {
		if m.ID == "" {
			continue
		}
		if !dashen.ValidSeason(m.Season) {
			return errors.New("无效的赛季编号")
		}
		if _, err = stmt.Exec(id, startedMillis(m.Begin), m.ID, mode, m.Begin, m.Duration, m.RoleType, m.Map, m.Hero, m.Rank, m.Result, m.Home, m.Away,
			m.Kill, m.Assist, m.Death, m.FinalHit, m.Damage, m.Heal, m.Resist, m.Taken, m.Received, m.Season, m.Season == ""); err != nil {
			return err
		}
		if stats, ok := extras[m.ID]; ok {
			if err := saveRow(tx, id, m.ID, stats); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *DB) SaveRow(id, match string, stats dashen.RowStats) error {
	return d.transaction(func(tx *sql.Tx) error { return saveRow(tx, id, match, stats) })
}

func saveRow(tx *sql.Tx, id, match string, stats dashen.RowStats) error {
	if stats.FinalHit == "" && stats.PartyNames == nil {
		return nil
	}
	// nil means no information, while an explicitly empty roster means zero.
	var partyCount *int
	if stats.PartyNames != nil {
		count := len(stats.PartyNames)
		partyCount = &count
	}
	res, err := tx.Exec(`UPDATE matches SET final_hit=coalesce(nullif(?,''),final_hit),party_count=coalesce(?,party_count)
    WHERE player_id=? AND match_id=?`, stats.FinalHit, partyCount, id, match)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec("UPDATE profiles SET updated=? WHERE player_id=?", time.Now().UnixMilli(), id)
	return err
}

func (d *DB) Delete(id string) error {
	return d.remove(" WHERE player_id=?", id)
}

func (d *DB) Clear() error { return d.remove("") }

// Parent-only deletion cannot cascade to orphan rows if another connection
// removed their profile after Open. Keep the whole operation atomic.
func (d *DB) remove(filter string, args ...any) error {
	return d.transaction(func(tx *sql.Tx) error {
		for _, table := range archiveTables {
			if _, err := tx.Exec("DELETE FROM "+table.name+filter, args...); err != nil {
				return err
			}
		}
		return nil
	})
}
