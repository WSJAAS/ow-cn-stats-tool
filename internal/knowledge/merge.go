// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"ow-cn-stats-tool/internal/patchnotes"
)

// Normalize known variants, but never use substring matches for identity.
func canonical(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'é':
			return 'e'
		case 'ú':
			return 'u'
		case 'ö':
			return 'o'
		case '：', ':', ' ', '-', '.', '·':
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(name)))
}

var byName = sync.OnceValue(func() map[string]Hero {
	index := make(map[string]Hero)
	for _, h := range roster() {
		for _, alias := range []string{h.Name, h.English, h.Key} {
			key := canonical(alias)
			if key == "" {
				continue
			}
			if other, ok := index[key]; ok && other.Key != h.Key {
				index[key] = Hero{}
				continue
			}
			index[key] = h
		}
	}
	return index
})

func Find(name string) (Hero, bool) {
	match := byName()[canonical(name)]
	return match, match.Key != ""
}

func Matches(h Hero, query string) bool {
	key := canonical(query)
	return strings.Contains(canonical(h.Name), key) || strings.Contains(canonical(h.English), key) ||
		strings.Contains(canonical(h.Key), key) || h.SearchLabel(query) != ""
}

func WorkshopMatch(h Hero, rows []WorkshopHero) (WorkshopHero, bool) {
	var match WorkshopHero
	key := canonical(h.English)
	if key == "" {
		return match, false
	}
	for _, entry := range rows {
		if canonical(entry.English) != key {
			continue
		}
		if match.English != "" {
			return WorkshopHero{}, false
		}
		match = entry
	}
	return match, match.English != ""
}

// Inputs contain public facts only. Time is recorded independently so a
// failed refresh never makes an older value appear newly fetched.
type Inputs struct {
	Entity                        Hero
	Stats                         Stats
	Workshop                      WorkshopHero
	EntityAt, StatsAt, WorkshopAt time.Time
}

type Profile struct {
	Name, English, Role, Subrole, Birthday, Release string
	Age                                             *int
	Stadium                                         *bool
	Health, Armor, Shields, Total                   *int
	Abilities, Minor, Major, Powers                 []Skill
}

// Evidence exists only in the session's optional debug projection. Do not
// store transport errors, response bodies or player-supplied text here.
type Evidence struct {
	Source, Field, Method, Link string
}

func compactSkills(rows []Skill, simplify func(string) string) []Skill {
	seen := map[Skill]bool{}
	var out []Skill
	for _, s := range rows {
		clean := func(text string) string {
			if !strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				if name, ok := patchnotes.LocalChinese(text); ok {
					return name
				}
			}
			if simplify != nil {
				return simplify(text)
			}
			return text
		}
		line := Skill{clean(s.Name), clean(s.Description)}
		if line.Name != "" && !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

func stamp(at time.Time) string {
	if at.IsZero() {
		return "未取得"
	}
	return at.Local().Format("2006-01-02 15:04:05")
}

func Present(seed Hero, in Inputs, localID string, debug bool, simplify func(string) string) (Profile, []Evidence) {
	p := Profile{Name: seed.Name, English: seed.English, Role: seed.Role, Birthday: seed.Birthday}
	var trace []Evidence
	add := func(source, field, method, link string) {
		if debug {
			trace = append(trace, Evidence{source, field, method, link})
		}
	}
	if debug {
		if localID == "" {
			localID = "未匹配"
		}
		add("飞天小鱿", "中文名称与本机字典", fmt.Sprintf("英文名 %s 按本地术语表归一为 %s，英雄 GUID %s。离线职责 %s。", seed.English, seed.Name, localID, seed.Role), "")
		if link := seed.CNHeroURL(); link != "" {
			add("飞天小鱿", "技能百科", fmt.Sprintf("%s 核对国服英雄页和历史补丁。%d 项基础技能按英雄标识 %s 和技能全名关联，效果说明为本地整理。历史表只列选定的改动，按公告日期和模式保存，比例差值用百分点表示。", AbilityReviewDate, len(kits[seed.Key].skills), seed.Key), link)
		}
	}
	w, stats, ent := in.Workshop, in.Stats, in.Entity
	birthdayOrigin := "离线快照"
	if ent.QID != "" && ent.QID == seed.QID && ent.Revision != "" && canonical(seed.English) != "" && canonical(ent.English) == canonical(seed.English) {
		p.Birthday = ent.Birthday
		birthdayOrigin = "在线实体"
	} else {
		ent = Hero{}
	}
	if canonical(w.English) != "" && canonical(w.English) == canonical(seed.English) {
		p.Age, p.Release, p.Stadium = w.Age, w.Release, w.Stadium
		if w.Role != "" {
			p.Role = w.Role
		}
		p.Subrole = w.Subrole
		if p.Birthday == "" && w.Birthday != "" {
			p.Birthday = w.Birthday
			birthdayOrigin = "工坊补缺"
		}
	} else {
		w = WorkshopHero{}
	}
	p.Health, p.Armor, p.Shields, p.Total = stats.Health, stats.Armor, stats.Shields, stats.Total
	hpRule := "按原字段保留，缺项不作零值"
	if p.Health != nil && p.Armor != nil && p.Shields != nil {
		sum := *p.Health + *p.Armor + *p.Shields
		if p.Total == nil {
			p.Total = &sum
			hpRule = "三项齐全，合计由本地相加"
		} else if *p.Total != sum {
			p.Total = nil
			hpRule = "返回合计与分项之和冲突，未展示总数"
		} else {
			hpRule = "合计与三项之和一致"
		}
	}
	if stats.Role != "" {
		p.Role = stats.Role
	}
	if stats.Subrole != "" {
		p.Subrole = stats.Subrole
	}
	p.Abilities = compactSkills(stats.Abilities, simplify)
	p.Minor = compactSkills(stats.Minor, simplify)
	p.Major = compactSkills(stats.Major, simplify)
	p.Powers = compactSkills(stats.Powers, simplify)
	if len(p.Powers) > 0 {
		available := true
		p.Stadium = &available
	}
	if !debug {
		return p, nil
	}
	show := func(s string) string {
		if s == "" {
			return "缺失"
		}
		return s
	}
	val := func(v *int) string {
		if v == nil {
			return "缺失"
		}
		return strconv.Itoa(*v)
	}
	add("Wikidata", "实体与生日", fmt.Sprintf("%s，CC0 快照 %s，修订 %s，生日 %s。在线修订 %s，生日 %s，读取时间 %s。采用%s。", seed.QID, SnapshotDate, seed.Revision, show(seed.Birthday), show(ent.Revision), show(ent.Birthday), stamp(in.EntityAt), birthdayOrigin), EntityURL(seed.QID))
	flags := "缺失"
	if w.Stadium != nil {
		flags = strconv.FormatBool(*w.Stadium)
	}
	add("Workshop.codes", "上线日期、年龄、生日补缺和角斗标记", fmt.Sprintf("%s，英文标签 %s，上线 %s，年龄 %s，生日 %s，职责 %s / %s，stadium=%s。按完整英文名匹配，生日仅在缺失时补入。", stamp(in.WorkshopAt), show(w.English), show(w.Release), val(w.Age), show(w.Birthday), show(w.Role), show(w.Subrole), flags), WorkshopURL)
	add("OverFast", "基础属性与职责", fmt.Sprintf("%s，%s，职责 %s / %s 优先于工坊和离线分组。生命 %s、护甲 %s、护盾 %s、总计 %s，%s。未提供玩法与版本维度。", stamp(in.StatsAt), seed.Key, show(stats.Role), show(stats.Subrole), val(stats.Health), val(stats.Armor), val(stats.Shields), val(stats.Total), hpRule), StatsURL(seed.Key))
	add("OverFast", "技能、威能与角斗领域", fmt.Sprintf("zh-tw 字段清理后转为简体，按组内名称和说明去重。技能 %d → %d，次级 %d → %d，主要 %d → %d，异能 %d → %d。已取得异能列表时优先于角斗标记。", len(stats.Abilities), len(p.Abilities), len(stats.Minor), len(p.Minor), len(stats.Major), len(p.Major), len(stats.Powers), len(p.Powers)), StatsURL(seed.Key))
	return p, trace
}
