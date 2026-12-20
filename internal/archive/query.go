// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"database/sql"
	"strings"

	"ow-cn-stats-tool/internal/dashen"
)

func (d *DB) List(query string) ([]Summary, error) {
	return d.summaries(query, `WHERE instr(lower(player_id),lower(?1))>0 OR instr(lower(name),lower(?1))>0
   ORDER BY updated DESC,player_id`)
}

// FindExact bounds the opt-in external lookup to an ID or full BattleTag.
func (d *DB) FindExact(query string) ([]Summary, error) {
	if strings.TrimSpace(query) == "" {
		return []Summary{}, nil
	}
	return d.summaries(query, `WHERE player_id=?1 OR name=?1 COLLATE NOCASE
   ORDER BY updated DESC,player_id LIMIT 5`)
}

func (d *DB) summaries(query, filter string) ([]Summary, error) {
	rows, err := d.conn.Query(`SELECT player_id,name,updated,
    (SELECT count(*) FROM matches m WHERE m.player_id=p.player_id)
   FROM profiles p `+filter, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Summary{}
	for rows.Next() {
		var s Summary
		if err := rows.Scan(&s.ID, &s.Name, &s.Updated, &s.Count); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// Read returns the card and the filtered page from the same database snapshot.
func (d *DB) Read(id, mode, role, query string, page int) (Page, error) {
	result := Page{Matches: []Match{}}
	err := d.transaction(func(tx *sql.Tx) error {
		if err := readProfile(tx, id, &result); err != nil {
			return err
		}
		where := " FROM matches WHERE player_id=?"
		args := []any{id}
		if mode != "" {
			where += " AND mode=?"
			args = append(args, mode)
		}
		if role != "" {
			where += " AND role=?"
			args = append(args, role)
		}
		if q := strings.TrimSpace(query); q != "" {
			where += " AND (instr(lower(map),lower(?))>0 OR instr(lower(hero),lower(?))>0 OR instr(lower(match_id),lower(?))>0)"
			args = append(args, q, q, q)
		}
		if err := tx.QueryRow("SELECT count(*)"+where, args...).Scan(&result.Total); err != nil {
			return err
		}
		if page < 1 || page > (result.Total+PageSize-1)/PageSize {
			return nil
		}
		args = append(args, PageSize, (page-1)*PageSize)
		rows, err := tx.Query("SELECT "+matchColumns+",party_count"+where+" ORDER BY started_ms DESC,match_id DESC LIMIT ? OFFSET ?", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m Match
			if err := rows.Scan(&m.ID, &m.Mode, &m.Begin, &m.Duration, &m.RoleType, &m.Map, &m.Hero, &m.Rank, &m.Result, &m.Home, &m.Away,
				&m.Kill, &m.Assist, &m.Death, &m.FinalHit, &m.Damage, &m.Heal, &m.Resist, &m.Taken, &m.Received, &m.PartyCount); err != nil {
				return err
			}
			result.Matches = append(result.Matches, m)
		}
		return rows.Err()
	})
	if err != nil {
		return Page{}, err
	}
	return result, nil
}

func readProfile(tx *sql.Tx, id string, out *Page) error {
	p := &out.Profile
	p.Player.ID = id
	err := tx.QueryRow("SELECT name,title,level,hours,games,win,updated FROM profiles WHERE player_id=?", id).
		Scan(&p.Player.Name, &p.Title, &p.Level, &p.Hours, &p.Games, &p.Win, &out.Updated)
	if err != nil {
		return err
	}
	roles, err := tx.Query("SELECT role,current_rank,peak,games,win,kda FROM roles WHERE player_id=? ORDER BY slot", id)
	if err != nil {
		return err
	}
	defer roles.Close()
	for roles.Next() {
		var r dashen.Role
		if err := roles.Scan(&r.Key, &r.Current, &r.Peak, &r.Games, &r.Win, &r.KDA); err != nil {
			return err
		}
		p.Roles = append(p.Roles, r)
	}
	if err := roles.Err(); err != nil {
		return err
	}
	heroes, err := tx.Query("SELECT name,games,win FROM heroes WHERE player_id=? ORDER BY slot", id)
	if err != nil {
		return err
	}
	defer heroes.Close()
	for heroes.Next() {
		var h dashen.Hero
		if err := heroes.Scan(&h.Name, &h.Games, &h.Win); err != nil {
			return err
		}
		p.Heroes = append(p.Heroes, h)
	}
	return heroes.Err()
}
