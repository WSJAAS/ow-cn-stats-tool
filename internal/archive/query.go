// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"database/sql"
	"errors"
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
	return d.read(id, mode, role, query, page, "", false)
}

// ReadSeason returns one numbered season, or only matches seen in the
// default list (including legacy v1 records) when season is empty.
func (d *DB) ReadSeason(id, mode, role, query string, page int, season string) (Page, error) {
	if !dashen.ValidSeason(season) {
		return Page{}, errors.New("无效的赛季编号")
	}
	return d.read(id, mode, role, query, page, season, true)
}

func (d *DB) read(id, mode, role, query string, page int, season string, filterSeason bool) (Page, error) {
	result := Page{Matches: []Match{}, Seasons: []string{}}
	err := d.transaction(func(tx *sql.Tx) error {
		// A read-only connection may have been opened before the writer
		// upgraded a v1 archive. Check within the same snapshot as the data.
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version != 1 && version != 2 {
			return errors.New("档案数据库版本不兼容")
		}
		if err := readProfile(tx, id, season, version, &result); err != nil {
			return err
		}
		where := " FROM matches WHERE player_id=?"
		args := []any{id}
		seasonColumn := "season"
		switch {
		case version == 1 && season != "":
			return nil
		case version == 1:
			seasonColumn = "''"
		default:
			if err := readSeasons(tx, id, &result.Seasons); err != nil {
				return err
			}
			if season != "" {
				where += " AND season=?"
				args = append(args, season)
			} else if filterSeason {
				where += " AND seen_default=1"
				// Mirror the server's empty default selector in a live preview
				// without erasing the known season of a shared match on disk.
				seasonColumn = "''"
			}
		}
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
		rows, err := tx.Query("SELECT "+matchColumns+",party_count,"+seasonColumn+where+" ORDER BY started_ms DESC,match_id DESC LIMIT ? OFFSET ?", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m Match
			if err := rows.Scan(&m.ID, &m.Mode, &m.Begin, &m.Duration, &m.RoleType, &m.Map, &m.Hero, &m.Rank, &m.Result, &m.Home, &m.Away,
				&m.Kill, &m.Assist, &m.Death, &m.FinalHit, &m.Damage, &m.Heal, &m.Resist, &m.Taken, &m.Received, &m.PartyCount, &m.Season); err != nil {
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

func readSeasons(tx *sql.Tx, id string, seasons *[]string) error {
	rows, err := tx.Query(`SELECT season FROM (
 SELECT season FROM season_stats WHERE player_id=?1
 UNION SELECT season FROM matches WHERE player_id=?1 AND season<>''
) ORDER BY CAST(season AS INTEGER) DESC`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		if s == "" || !dashen.ValidSeason(s) {
			return errors.New("档案包含无效的赛季编号")
		}
		*seasons = append(*seasons, s)
	}
	return rows.Err()
}

func readProfile(tx *sql.Tx, id, season string, version int, out *Page) error {
	p := &out.Profile
	p.Player.ID = id
	p.Season = season
	err := tx.QueryRow("SELECT name,title,level,hours,games,win,updated FROM profiles WHERE player_id=?", id).
		Scan(&p.Player.Name, &p.Title, &p.Level, &p.Hours, &p.Games, &p.Win, &out.Updated)
	if err != nil {
		return err
	}
	prefix, filter, key := statScope(id, season)
	if season != "" {
		p.Games, p.Win = "", ""
		if version == 1 {
			return nil
		}
		err = tx.QueryRow("SELECT games,win FROM season_stats"+filter, key...).Scan(&p.Games, &p.Win)
		if errors.Is(err, sql.ErrNoRows) {
			return nil // Match-only season, no ranked card saved.
		}
		if err != nil {
			return err
		}
	}
	roles, err := tx.Query("SELECT role,current_rank,peak,games,win,kda FROM "+prefix+"roles"+filter+" ORDER BY slot", key...)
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
	heroes, err := tx.Query("SELECT name,games,win FROM "+prefix+"heroes"+filter+" ORDER BY slot", key...)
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
