// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"database/sql"
	"errors"
)

// Children precede the parent for explicit deletion. The archive owns these
// tables. SQL identifiers are never derived from database contents or input.
type archiveTable struct{ name, columns, key string }

var (
	roleTable     = archiveTable{"roles", "player_id,slot,role,current_rank,peak,games,win,kda", "player_id,slot"}
	heroTable     = archiveTable{"heroes", "player_id,slot,name,games,win", "player_id,slot"}
	profileTable  = archiveTable{"profiles", "player_id,name,title,level,hours,games,win,updated", "player_id"}
	legacyMatches = archiveTable{"matches", "player_id,match_id,mode,started_ms," + matchStats + ",party_count", "player_id,match_id"}
	v1Tables      = []archiveTable{roleTable, heroTable, legacyMatches, profileTable}
)

var archiveTables = []archiveTable{
	{"season_roles", "player_id,season,slot,role,current_rank,peak,games,win,kda", "player_id,season,slot"},
	{"season_heroes", "player_id,season,slot,name,games,win", "player_id,season,slot"},
	{"season_stats", "player_id,season,games,win", "player_id,season"},
	roleTable, heroTable,
	{"matches", legacyMatches.columns + ",season,seen_default", legacyMatches.key},
	profileTable,
}

// Validate the structural features relied upon by readers, inserts and
// deletes. A correct application_id and version alone do not imply these.
func verifyArchive(tx *sql.Tx, tables []archiveTable) error {
	for _, table := range tables {
		var columns, key string
		var strict, cascade bool
		err := tx.QueryRow(`SELECT
    group_concat(name,',' ORDER BY cid), group_concat(name,',' ORDER BY pk) FILTER (WHERE pk>0),
    EXISTS(SELECT 1 FROM pragma_table_list WHERE schema='main' AND name=?1 AND type='table' AND strict=1),
    EXISTS(SELECT 1 FROM pragma_foreign_key_list(?1) WHERE "table"='profiles' AND "from"='player_id'
           AND coalesce("to",'player_id')='player_id' AND on_delete='CASCADE')
   FROM pragma_table_xinfo(?1)`, table.name).Scan(&columns, &key, &strict, &cascade)
		if err != nil {
			return err
		}
		if !strict || columns != table.columns || key != table.key || table.name != "profiles" && !cascade {
			return errors.New("档案表结构不兼容")
		}
	}
	for _, table := range tables {
		if table.name == "profiles" {
			continue
		}
		var orphan bool
		if err := tx.QueryRow(orphanQuery(table.name)).Scan(&orphan); err != nil {
			return err
		}
		if orphan {
			return errors.New("档案存在缺少所属玩家的记录")
		}
	}
	return nil
}

// Each child primary key starts with player_id. Seek directly to the next
// owner instead of scanning the entire match history for every startup.
func orphanQuery(table string) string {
	return `WITH RECURSIVE owners(id) AS (
   SELECT min(player_id) FROM ` + table + `
   UNION ALL
   SELECT (SELECT min(player_id) FROM ` + table + ` WHERE player_id > owners.id)
   FROM owners WHERE id IS NOT NULL
 )
 SELECT EXISTS(SELECT 1 FROM owners WHERE id IS NOT NULL
    AND NOT EXISTS(SELECT 1 FROM profiles WHERE player_id=owners.id))`
}
