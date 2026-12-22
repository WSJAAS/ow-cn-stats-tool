// SPDX-License-Identifier: GPL-3.0-only

package aimcp

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
)

const maxPage = 100000

var playerID = regexp.MustCompile(`^[0-9]{1,32}$`)

func tool(name, description, required string, properties object) object {
	return object{
		"name": name, "description": description,
		"inputSchema": object{"type": "object", "properties": properties, "required": []string{required}, "additionalProperties": false},
		"annotations": object{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
	}
}

var tools = []object{
	tool("search_players", "按完整战网名或数字玩家 ID 精确查询本机已保存的档案，最多 5 条。", "query", object{
		"query": object{"type": "string", "minLength": 1, "maxLength": 128},
	}),
	tool("read_matches", "按玩家 ID 查询本机档案，每页 20 场，最新的在前。seasons 列出已保存的赛季编号。指定 season 可读取对应的竞技资料和对局，省略时返回默认竞技资料和所有赛季的对局。其他筛选只影响对局。对局的 season 为空表示编号未知。", "playerId", object{
		"playerId": object{"type": "string", "pattern": playerID.String()},
		"page":     object{"type": "integer", "minimum": 1, "maximum": maxPage, "default": 1},
		"season":   object{"type": "string", "pattern": "^(1[5-9]|[2-9][0-9]|[1-9][0-9]{2})$", "description": "赛季编号字符串，如 \"25\"。省略可查看全部对局。"},
		"mode":     object{"type": "string", "enum": []string{"sport", "leisure"}, "description": "竞技 sport，休闲 leisure。省略表示全部。"},
		"role":     object{"type": "string", "enum": []string{"tank", "dps", "healer"}, "description": "重装 tank，输出 dps，支援 healer。省略表示全部。"},
		"query":    object{"type": "string", "minLength": 1, "maxLength": 128, "description": "地图、英雄或对局编号关键词"},
	}),
}

func toolResult(text string, failed bool) object {
	return object{"content": []object{{"type": "text", "text": text}}, "isError": failed}
}

func (s *session) call(name string, args object) object {
	settings := filepath.Join(s.dir, "settings.json")
	const disabled = "未授权。请在飞天小鱿中选择“设置 → AI 战绩助手 → 开启查询”。"
	if !config.Load(settings).AllowAI {
		return toolResult(disabled, true)
	}
	a, ok := parseArgs(name, args)
	if !ok {
		return toolResult("参数无效，请检查工具所需字段、编号和筛选条件。", true)
	}
	db, err := archive.OpenReadOnly(filepath.Join(s.dir, "profiles.db"))
	if err != nil {
		return toolResult("本机档案不可用。", true)
	}
	defer db.Close()
	data, err := a.read(db)
	if errors.Is(err, sql.ErrNoRows) {
		return toolResult("本机没有该玩家的档案。", true)
	}
	if err != nil {
		return toolResult("无法读取本机档案。", true)
	}
	text, err := json.Marshal(data)
	if err != nil || len(text) > 48<<10 {
		return toolResult("结果过大，请缩小查询范围。", true)
	}
	// A concurrent desktop update may revoke access while SQLite is busy.
	if !config.Load(settings).AllowAI {
		return toolResult(disabled, true)
	}
	return toolResult(string(text), false)
}

type arguments struct {
	id, mode, role, query, season string
	page                          int
}

func parseArgs(name string, args object) (arguments, bool) {
	a := arguments{page: 1}
	for key, value := range args {
		if name == "search_players" && key != "query" {
			return a, false
		}
		v, _ := value.(string)
		switch key {
		case "query":
			a.query = strings.TrimSpace(v)
			if a.query == "" || utf8.RuneCountInString(v) > 128 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
				return a, false
			}
		case "playerId":
			if !playerID.MatchString(v) {
				return a, false
			}
			a.id = v
		case "season":
			if v == "" || !dashen.ValidSeason(v) {
				return a, false
			}
			a.season = v
		case "role":
			if v != "tank" && v != "dps" && v != "healer" {
				return a, false
			}
			a.role = v
		case "mode":
			if v != "sport" && v != "leisure" {
				return a, false
			}
			a.mode = v
		case "page":
			n, _ := value.(float64)
			if n < 1 || n > maxPage || n != float64(int(n)) {
				return a, false
			}
			a.page = int(n)
		default:
			return a, false
		}
	}
	return a, (name == "search_players" && a.query != "") || (name == "read_matches" && a.id != "")
}

// Project the stored fields explicitly. In particular, never marshal a
// desktop player, which can also carry private notes and favorite status.
func (a arguments) read(db *archive.DB) (object, error) {
	if a.id == "" {
		found, err := db.FindExact(a.query)
		if err != nil {
			return nil, err
		}
		players := make([]object, 0, len(found))
		for _, p := range found {
			players = append(players, object{"playerId": p.ID, "name": p.Name, "updatedMs": p.Updated, "matchCount": p.Count})
		}
		return object{"players": players}, nil
	}
	var page archive.Page
	var err error
	if a.season == "" {
		page, err = db.Read(a.id, a.mode, a.role, a.query, a.page)
	} else {
		page, err = db.ReadSeason(a.id, a.mode, a.role, a.query, a.page, a.season)
	}
	if err != nil {
		return nil, err
	}
	p := page.Profile
	card := object{"playerId": p.Player.ID, "name": p.Player.Name, "season": p.Season, "title": p.Title, "level": p.Level,
		"hours": p.Hours, "games": p.Games, "win": p.Win, "roles": p.Roles, "heroes": p.Heroes}
	rows := make([]object, 0, len(page.Matches))
	for _, m := range page.Matches {
		rows = append(rows, object{"id": m.ID, "season": m.Season, "mode": m.Mode, "role": m.RoleType, "begin": m.Begin, "duration": m.Duration,
			"map": m.Map, "hero": m.Hero, "rank": m.Rank, "result": m.Result, "home": m.Home, "away": m.Away,
			"kill": m.Kill, "assist": m.Assist, "death": m.Death, "finalHit": m.FinalHit, "damage": m.Damage,
			"heal": m.Heal, "resist": m.Resist, "taken": m.Taken, "received": m.Received, "partyCount": m.PartyCount})
	}
	return object{"profile": card, "season": a.season, "seasons": page.Seasons, "updatedMs": page.Updated,
		"page": a.page, "pageSize": archive.PageSize, "total": page.Total, "matches": rows}, nil
}
