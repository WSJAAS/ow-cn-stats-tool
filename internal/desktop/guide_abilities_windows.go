// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ow-cn-stats-tool/internal/knowledge"
)

// Keep the selected entry independent of the online profile. A response or
// failed refresh must not reorder the list, clear a search hit or switch tabs.
type abilityBook struct {
	skills  []knowledge.Ability
	index   int
	facts   []knowledge.Adjustment
	filter  string
	drilled bool
	scroll  int
}

func (b *abilityBook) selectSkill(h knowledge.Hero, name string) {
	for i, skill := range b.skills {
		if skill.Name == name {
			b.index = i
			b.facts = h.AbilityChanges(name)
			return
		}
	}
}

func (u *nativeUI) selectAbility(i int) {
	v := &u.guide
	if u.panel != "guide" || v.tab != "book" || i < 0 || i >= len(v.book.skills) {
		return
	}
	v.book.selectSkill(v.hero, v.book.skills[i].Name)
	v.layout = patchLayout{}
	u.scrollPanel = 0
	u.redraw()
}

// A dated row jumps to its actual month. The header action always asks for
// the latest CN bulletin. Back restores both the entry and the scroll offset.
func (u *nativeUI) abilityHistory(month, mode string) {
	v := &u.guide
	b := &v.book
	if u.panel != "guide" || v.tab != "book" || len(b.skills) == 0 {
		return
	}
	b.filter, b.drilled, b.scroll = b.skills[b.index].Name, true, u.scrollPanel
	v.tab = "changes"
	u.readGuideMonth(month, false, mode)
}

func (v *guideView) matchesSkill(c knowledge.Change) bool {
	return v.book.filter == "" || v.hero.ChangedAbility(c) == v.book.filter
}

type savedAdjustment struct {
	knowledge.Adjustment
	skill string
}

// A valid online month (including an empty match) always wins. Keep these
// local facts separate from live Change indexes and their source timestamps.
func (v *guideView) offlineAdjustments() []savedAdjustment {
	if v.history.current != nil || v.history.problem == "" {
		return nil
	}
	month := v.history.visibleMonth()
	var out []savedAdjustment
	for _, s := range v.book.skills {
		if v.book.filter != "" && v.book.filter != s.Name {
			continue
		}
		for _, a := range v.hero.AbilityChanges(s.Name) {
			if strings.HasPrefix(a.Date, month+"-") {
				out = append(out, savedAdjustment{a, s.Name})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b savedAdjustment) int {
		if a.Date != b.Date {
			return strings.Compare(b.Date, a.Date)
		}
		return strings.Compare(a.Mode, b.Mode)
	})
	return out
}

func (u *nativeUI) offlineGuideRows(l *patchLayout) {
	v := &u.guide
	date, mode, skill := "", "", ""
	for _, a := range v.offlineAdjustments() {
		if v.history.mode != "" && v.history.mode != a.Mode {
			continue
		}
		if date == "" {
			l.add(u, "离线节选，仅显示本月已收录的技能调整。", "dev", "")
		}
		if date != a.Date || mode != a.Mode {
			date, mode, skill = a.Date, a.Mode, ""
			l.add(u, date, "section", mode)
		}
		if skill != a.skill {
			skill = a.skill
			l.add(u, skill, "ability", "")
		}
		text := a.Field + "  " + a.Before + a.Unit + " → " + a.After + a.Unit
		if diff := a.Delta(); diff != "" {
			text += "（" + diff + "）"
		}
		l.add(u, text, "bullet", "")
	}
}

func (u *nativeUI) drawAbilityFilter(x, y, width int) {
	v := &u.guide
	label := v.book.filter
	if label == "" {
		label = "全部技能"
	}
	width = min(width, 192)
	u.button("guideSkillFilter", label+"  ▾", x, y, width, 28, "soft", func() {
		options := []string{"全部技能"}
		for _, skill := range v.book.skills {
			options = append(options, skill.Name)
		}
		hero, seq := v.hero.Key, u.panelID
		u.popup(options, func(i int) {
			if seq != u.panelID || hero != v.hero.Key || v.tab != "changes" || i < 0 || i >= len(options) {
				return
			}
			v.book.filter = ""
			if i > 0 {
				v.book.filter = options[i]
			}
			if !slices.Contains(v.modes(), v.history.mode) {
				v.history.mode = ""
			}
			v.layout = patchLayout{}
			u.scrollPanel = 0
			u.redraw()
		})
	})
}

func (u *nativeUI) drawAbilityBook(x, y, w, h int) {
	v := &u.guide
	b := &v.book
	if len(b.skills) == 0 {
		u.maxScroll, u.scrollPanel = 0, 0
		u.center(x, y, w, h, 14, u.c.muted, "暂无离线技能说明，可查看在线介绍")
		return
	}
	s := b.skills[b.index]
	side := min(226, w/4)
	// Short windows use a menu so that every entry, including both pilot
	// forms, stays reachable without competing scroll areas.
	if w-side-34 >= 600 && h >= len(b.skills)*34 {
		row := min(47, h/len(b.skills))
		for i, skill := range b.skills {
			top := y + i*row
			hot := u.hit("guideAbility-"+strconv.Itoa(i), skill.Name, x, top, side, row-4, func() { u.selectAbility(i) })
			ink, sub, weight := u.c.ink, u.c.muted, 14
			if b.index == i {
				u.borderBox(x, top, side, row-4, 7, u.c.tint, u.c.accentRing)
				ink, sub, weight = u.c.accent, u.c.accent, -14
			} else if hot {
				u.box(x, top, side, row-4, 7, u.c.soft)
			}
			u.text(x+12, top, side-61, row-4, weight, ink, skill.Name)
			u.right(x+side-52, top, 40, row-4, 12, sub, skill.Kind)
		}
		u.hairline(x+side+14, y, 1, h, u.c.divider)
		x, w = x+side+34, w-side-34
		u.text(x, y, w-130, 32, -20, u.c.ink, s.Name)
	} else {
		var prev, next func()
		if b.index > 0 {
			prev = func() { u.selectAbility(b.index - 1) }
		}
		if b.index+1 < len(b.skills) {
			next = func() { u.selectAbility(b.index + 1) }
		}
		u.button("guideAbilityPrev", "‹", x, y, 30, 31, "soft", prev)
		u.button("guideAbilityMenu", s.Name+"  ▾", x+36, y, 186, 31, "active", func() {
			var options []string
			for _, item := range b.skills {
				options = append(options, item.Name+"  ·  "+item.Kind)
			}
			hero, seq := v.hero.Key, u.panelID
			u.popup(options, func(i int) {
				if seq == u.panelID && hero == v.hero.Key {
					u.selectAbility(i)
				}
			})
		})
		u.button("guideAbilityNext", "›", x+228, y, 30, 31, "soft", next)
		u.text(x+272, y, 80, 31, 13, u.c.sub, fmt.Sprintf("%d / %d", b.index+1, len(b.skills)))
	}
	u.button("guideAbilityHistory", "查本技能改动", x+w-114, y, 108, 31, "soft", func() { u.abilityHistory("", "") })
	u.pill(x, y+39, 50, 23, 5, u.c.cyanBg, u.c.cyanBg, u.c.cyan, -12, false, s.Kind)
	u.text(x+61, y+38, w-244, 24, 13, u.c.sub, strings.Join(strings.Fields(s.Effects), "  ·  "))
	u.right(x+w-180, y+38, 174, 24, 12, u.c.muted, "内置说明  "+knowledge.AbilityReviewDate)
	y, h = y+70, h-70
	l := &v.layout
	if l.width != w || l.dpi != u.dpi || l.query != s.Name {
		*l = patchLayout{width: w, dpi: u.dpi, query: s.Name}
		l.add(u, s.Description, "text", "")
	}
	total := l.total + 60
	if len(b.facts) > 0 {
		total += 32 + len(b.facts)*36
	} else {
		total += 24
	}
	u.maxScroll = max(0, total-h)
	u.scrollPanel = min(u.scrollPanel, u.maxScroll)
	done := u.clip(x, y, w, h)
	top := y - u.scrollPanel
	for _, row := range l.rows {
		u.text(x, top+row.top, w-6, row.height, row.size, u.c.ink, row.text)
	}
	u.drawAbilityFacts(x, top+l.total+17, w-6, y, y+h, b.facts)
	done()
	u.scrollbar(x+w+6, y, h, total, u.scrollPanel)
}

func (u *nativeUI) drawAbilityFacts(x, y, w, clipTop, bottom int, facts []knowledge.Adjustment) {
	u.hairline(x, y, w, 1, u.c.divider)
	u.text(x, y+7, 140, 30, -15, u.c.ink, "国服改动节选")
	if len(facts) == 0 {
		u.text(x, y+39, w, 24, 14, u.c.sub, "暂未收录这项技能的调整，可点“查本技能改动”按月查阅。")
		return
	}
	u.right(x+145, y+7, w-145, 30, 12, u.c.muted, "点一行查看当月补丁  ·  “通用”表示公告未区分模式")
	y += 42
	header := max(y, clipTop)
	if header >= bottom {
		return
	}
	u.box(x, header, w, 30, 5, u.c.soft)
	// Reserve space for multi-hit sequences and percentage-point differences.
	before := w - 312
	cell := func(top, height, size int, ink colorRef, date, mode, field, prior, after, diff string) {
		u.text(x+8, top, 80, height, size, ink, date)
		u.center(x+88, top, 48, height, size, ink, mode)
		u.text(x+144, top, before-148, height, size, ink, field)
		u.right(x+before, top, 96, height, size, ink, prior)
		u.right(x+before+102, top, 96, height, size, ink, after)
		u.right(x+before+204, top, 100, height, size, ink, diff)
	}
	cell(header, 30, -12, u.c.muted, "日期", "模式", "属性", "调整前", "调整后", "变化量")
	// Keep the header visible after the explanation scrolls off screen.
	// Clipping the hit regions too prevents clicks through the sticky row.
	if header+31 >= bottom {
		return
	}
	defer u.clip(x, header+31, w, bottom-header-31)()
	y += 32
	for i, a := range facts {
		if y >= bottom {
			break
		}
		if y+35 <= header+31 {
			y += 36
			continue
		}
		hot := u.hit("guideFact-"+strconv.Itoa(i), "查看 "+a.Date+" 的"+a.Mode+"改动", x, y, w, 35, func() {
			u.abilityHistory(a.Date[:7], a.Mode)
		})
		if hot {
			u.box(x, y, w, 35, 5, u.c.tint)
		}
		cell(y, 35, 13, u.c.sub, a.Date, a.Mode, a.Field, a.Before+a.Unit, a.After+a.Unit, a.Delta())
		u.hairline(x+5, y+35, w-10, 1, u.c.divider)
		y += 36
	}
}
