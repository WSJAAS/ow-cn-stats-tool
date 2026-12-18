// Package store keeps a local index. It never receives login or customer tokens.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

type Player struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Note     string `json:"note"`
	Favorite bool   `json:"favorite"`
	Last     int64  `json:"last"`
}
type Library struct {
	Favorites []Player `json:"favorites"`
	History   []Player `json:"history"`
}
type DB struct{ conn *sql.DB }

// OpenDesktop tries the persistent index first. Never truncate or replace an
// inaccessible or unrecognised database. Keep lookups available for this run.
func OpenDesktop(dir string) (*DB, string, error) {
	path := filepath.Join(dir, "stats.db")
	db, err := Open(path)
	if err == nil {
		return db, "", nil
	}
	code := indexError(err)
	if code == "sqlite-14" {
		// Some Windows file systems permit ordinary creation but reject
		// SQLite's open-and-create operation. O_EXCL protects existing data.
		if f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600); e == nil {
			f.Close()
			if db, err = Open(path); err == nil {
				return db, "", nil
			}
			code = indexError(err)
		}
	}
	db, err = Open(":memory:")
	return db, code, err
}

func indexError(err error) string {
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		return fmt.Sprintf("sqlite-%d", coded.Code())
	}
	if errors.Is(err, os.ErrPermission) {
		return "access-denied"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "path-unavailable"
	}
	return "index-open"
}

func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
 PRAGMA busy_timeout=3000;
 PRAGMA secure_delete=ON;
 CREATE TABLE IF NOT EXISTS players(
 id TEXT PRIMARY KEY, name TEXT NOT NULL,
 note TEXT NOT NULL DEFAULT '', favorite INTEGER NOT NULL DEFAULT 0,
 last_query INTEGER NOT NULL DEFAULT 0, seen INTEGER NOT NULL);
 CREATE INDEX IF NOT EXISTS recent ON players(last_query DESC);
 CREATE TABLE IF NOT EXISTS shared_matches(
 owner TEXT NOT NULL, player TEXT NOT NULL, match_id TEXT NOT NULL,
 PRIMARY KEY(owner,player));
 CREATE INDEX IF NOT EXISTS favorites ON players(favorite,last_query DESC);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db}, nil
}

func (d *DB) Close() error { return d.conn.Close() }

// Remember indexes match participants without making them explicit history entries.
func (d *DB) Remember(players []Player, queried bool) error {
	tx, e := d.conn.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	var last int64
	if queried {
		last = now
	}
	for _, p := range players {
		if p.ID == "" || p.Name == "" || len(p.Name) > 256 || len(p.ID) > 64 {
			continue
		}
		_, e = tx.Exec(`INSERT INTO players(id,name,last_query,seen) VALUES (?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=CASE WHEN instr(excluded.name,'#')>0 OR instr(players.name,'#')=0 THEN excluded.name ELSE players.name END,
 seen=excluded.seen,last_query=max(players.last_query,excluded.last_query)`, p.ID, p.Name, last, now)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (d *DB) Annotate(id, note string, favorite bool) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 64 {
		return errors.New("备注最多 64 个字")
	}
	r, e := d.conn.Exec("UPDATE players SET note=?,favorite=? WHERE id=?", note, favorite, id)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e == nil && n == 0 {
		return errors.New("未找到本地玩家")
	}
	return e
}

func (d *DB) list(filter string, args ...any) ([]Player, error) {
	rows, e := d.conn.Query("SELECT id,name,note,favorite,last_query FROM players "+filter, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []Player{}
	for rows.Next() {
		var p Player
		if err := rows.Scan(&p.ID, &p.Name, &p.Note, &p.Favorite, &p.Last); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (d *DB) Find(q string) ([]Player, error) {
	q = strings.TrimSpace(q)
	return d.list(`WHERE id=?1 OR instr(lower(name),lower(?1))>0 OR instr(lower(note),lower(?1))>0
 ORDER BY id=?1 DESC,lower(name)=lower(?1) DESC,favorite DESC,last_query DESC,seen DESC,id LIMIT 25`, q)
}
func (d *DB) Get(id string) (Player, error) {
	p, e := d.list("WHERE id=?", id)
	if e != nil {
		return Player{}, e
	}
	if len(p) == 0 {
		return Player{}, sql.ErrNoRows
	}
	return p[0], nil
}
func (d *DB) Library() (Library, error) {
	var lib Library
	var err error
	lib.Favorites, err = d.list("WHERE favorite=1 ORDER BY last_query DESC, name")
	if err == nil {
		lib.History, err = d.list("WHERE last_query>0 ORDER BY last_query DESC LIMIT 80")
	}
	return lib, err
}
func (d *DB) ClearHistory(id string) error {
	_, err := d.conn.Exec("UPDATE players SET last_query=0 WHERE ?1='' OR id=?1", id)
	return err
}
func (d *DB) ClearAll() error {
	_, err := d.conn.Exec("DELETE FROM shared_matches; DELETE FROM players")
	return err
}

// RememberMatch stores only the last shared match ID. On a new session the
// upstream rechecks access to that match and issues fresh participant handles.
func (d *DB) RememberMatch(owner, match string, players []Player) error {
	if owner == "" || match == "" {
		return nil
	}
	tx, e := d.conn.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, p := range players {
		if p.ID == "" || p.ID == owner {
			continue
		}
		if _, e = tx.Exec(`INSERT INTO shared_matches(owner,player,match_id) VALUES (?,?,?) ON CONFLICT(owner,player) DO UPDATE SET match_id=excluded.match_id`, owner, p.ID, match); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (d *DB) SharedMatch(owner, id string) string {
	var match string
	_ = d.conn.QueryRow("SELECT match_id FROM shared_matches WHERE owner=? AND player=?", owner, id).Scan(&match)
	return match
}
func (d *DB) ExactID(name string) string {
	var id string
	_ = d.conn.QueryRow("SELECT id FROM players WHERE name=? COLLATE NOCASE ORDER BY seen DESC LIMIT 1", name).Scan(&id)
	return id
}
