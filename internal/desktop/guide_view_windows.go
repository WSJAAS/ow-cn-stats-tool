// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ow-cn-stats-tool/internal/knowledge"
	"ow-cn-stats-tool/internal/patchnotes"
)

var guideRoleKeys = []string{"", "tank", "damage", "support"}
var guideLabels = map[string]string{
	"": "全部", "tank": "重装", "damage": "输出", "support": "支援",
	"bruiser": "斗士", "initiator": "先锋", "stalwart": "铁壁",
	"flanker": "奇袭", "recon": "侦察", "sharpshooter": "神准", "specialist": "专业",
	"medic": "医疗", "survivor": "生存", "tactician": "战术",
}

func guideIcon(role string) string {
	i := slices.Index(guideRoleKeys, role)
	if i <= 0 {
		return ""
	}
	return roleKeys[i-1]
}

func (u *nativeUI) drawGuide(w, h int) {
	v := &u.guide
	width := min(1120, w-32)
	x := (w - width) / 2
	right := headingRight(w, x+width, 13)
	u.hit("windowDrag", "", 0, 0, w, 58, nil)
	u.box(0, 0, w, 58, 0, u.c.chrome)
	u.hairline(0, 57, w, 1, u.c.divider)
	u.backButton("guideBack", x, 13)
	u.text(x+86, 0, 104, 57, -18, u.c.ink, "游戏百科")
	if u.a.debug {
		u.button("guideExitDebug", "退出调试", right-78, 13, 78, 32, "soft", u.disableDebug)
		right -= 86
	}
	if v.hero.Key == "" {
		p := &v.cache.portraits
		state, label := fmt.Sprintf("%d 项技能", knowledge.AbilityCount()), "刷新头像"
		action := u.refreshPortraits
		if len(p.pending) > 0 {
			state, action = "加载头像中…", nil
		} else if !p.retry.IsZero() {
			state, label = "头像未更新", "重试头像"
		} else if p.hasFailedImages() {
			state, label = "部分头像未更新", "重试头像"
		} else if right-x > 490 && !p.indexed.IsZero() {
			state += "  ·  头像检查 " + checkedTime(p.indexed)
		}
		u.right(x+178, 0, right-x-274, 57, 13, u.c.muted, state)
		u.button("guideRefreshPortraits", label, right-84, 13, 84, 32, "soft", action)
		u.drawGuideList(x, 72, width, h-84)
		return
	}
	hist := &v.history
	refresh := func() { u.loadGuide(true) }
	state, label := "", "刷新资料"
	ink := u.c.sub
	if v.tab == "changes" {
		refresh = func() { u.guideMonth(hist.month, true) }
		label = "刷新改动"
		switch {
		case hist.loading:
			refresh, state = nil, "正在检查补丁…"
		case hist.problem != "":
			state, ink, label = hist.problem, u.c.bad, "重试"
			if u.patches.cache.limited(hist) {
				refresh, label = nil, "稍后重试"
			}
		case hist.current != nil:
			state = hist.checkStatus()
		}
	} else if v.busy != 0 {
		refresh = nil
		state = fmt.Sprintf("正在更新资料  %d/%d", v.total-v.busy, v.total)
	} else if v.partial {
		state, ink, label = "部分资料未更新", u.c.bad, "重试失败项"
		in := v.cache.inputs[v.hero.Key]
		if in.StatsAt.IsZero() && in.EntityAt.IsZero() && in.WorkshopAt.IsZero() {
			state = "在线资料暂不可用"
		}
	} else if at := v.cache.inputs[v.hero.Key].StatsAt; !at.IsZero() {
		state = "在线资料 " + checkedTime(at)
	}
	u.right(x+172, 0, right-x-277, 57, 13, ink, state)
	u.button("guideRefresh", label, right-94, 13, 94, 32, "soft", refresh)
	u.drawGuideSummary(x, 72, width)
	u.drawGuideBody(x, 182, width, h-196)
}

func (u *nativeUI) drawGuideList(x, y, w, h int) {
	v := &u.guide
	items := v.filtered()
	for i, key := range guideRoleKeys {
		style := "plain"
		if key == v.role {
			style = "active"
		}
		u.button("guideRole-"+key, guideLabels[key], x+62*i, y, 58, 32, style, func() { v.role = key; u.scrollPanel = 0; u.redraw() })
	}
	u.text(x+260, y, 100, 32, 13, u.c.sub, fmt.Sprintf("共 %d 位", len(items)))
	searchW := min(300, w-404)
	u.edit("guideSearch", v.query, "搜索英雄、技能或效果", x+w-searchW, y, searchW, 32, false)
	if v.query != "" {
		u.button("guideClear", "清空", x+w-searchW-54, y, 48, 32, "link", func() { u.setValue("guideSearch", "") })
	}
	y += 46
	h -= 46
	cols := max(2, (w-4)/184)
	step := (w - 2) / cols
	total := ((len(items) + cols - 1) / cols) * 76
	u.maxScroll = max(0, total-h)
	u.scrollPanel = min(u.scrollPanel, u.maxScroll)
	if len(items) == 0 {
		u.center(x, y, w, h, 15, u.c.muted, "没有匹配的英雄或技能，试试“禁疗”或选择全部职责")
		return
	}
	done := u.clip(x, y, w, h)
	for i, hero := range items {
		top := y + i/cols*76 - u.scrollPanel
		if top+66 <= y || top >= y+h {
			continue
		}
		left, cw := x+i%cols*step, step-10
		hot := u.hit("guideHero-"+hero.Key, "", left, top, cw, 66, func() { u.chooseGuide(hero) })
		fill, stroke := u.c.surface, u.c.edge
		if hot {
			fill, stroke = u.c.tint, u.c.accentRing
		}
		u.borderBox(left, top, cw, 66, 9, fill, stroke)
		u.guidePortrait(hero.Key, hero.Role, left+11, top+12, 42)
		u.text(left+60, top+8, cw-69, 26, -16, u.c.ink, hero.Name)
		subtitle := hero.English
		if strings.EqualFold(hero.Name, subtitle) {
			subtitle = guideLabels[hero.Role]
		}
		if label := hero.SearchLabel(v.query); label != "" {
			subtitle = label
		}
		u.text(left+60, top+34, cw-69, 21, 13, u.c.sub, subtitle)
	}
	done()
	u.scrollbar(x+w-8, y, h, total, u.scrollPanel)
}

func (u *nativeUI) drawGuideSummary(x, y, w int) {
	p := u.guide.profile
	u.borderBox(x, y, w, 98, 10, u.c.surface, u.c.edge)
	u.guidePortrait(u.guide.hero.Key, p.Role, x+15, y+12, 50)
	mid := x + w/2
	title := p.Name
	if !strings.EqualFold(title, p.English) {
		title += "  " + p.English
	}
	u.text(x+74, y+10, w/2-92, 30, -21, u.c.ink, title)
	role := guideLabels[p.Role]
	subrole := p.Subrole
	if subrole == "" && p.Role == u.guide.hero.Role {
		subrole = u.guide.hero.BaseSubrole()
	}
	if sub := guideLabels[subrole]; subrole != "" && sub != "" {
		role += "  ·  " + sub
	}
	if p.Age != nil {
		role += fmt.Sprintf("  ·  %d 岁", *p.Age)
	}
	u.text(x+75, y+41, w/2-88, 21, 13, u.c.sub, role)
	var details []string
	if p.Birthday != "" {
		details = append(details, "生日 "+p.Birthday)
	}
	if p.Release != "" {
		details = append(details, "上线 "+p.Release)
	}
	u.text(x+17, y+65, w/2-33, 24, 13, u.c.sub, strings.Join(details, "    "))
	u.hairline(mid, y+14, 1, 70, u.c.divider)
	num := func(n *int) string {
		if n == nil {
			return "—"
		}
		return strconv.Itoa(*n)
	}
	left, length := mid+20, x+w-mid-40
	u.text(left, y+8, length, 29, -16, u.c.ink, "总生命值   "+num(p.Total))
	if p.Total != nil && *p.Total > 0 && p.Health != nil && p.Armor != nil && p.Shields != nil {
		pos, acc := 0, 0
		for i, n := range []*int{p.Health, p.Armor, p.Shields} {
			acc += *n
			end := int(float64(length) * float64(acc) / float64(*p.Total))
			if end > pos {
				u.box(left+pos, y+40, end-pos, 5, 0, []colorRef{u.c.accent, rgb(0xD9A133), u.c.cyan}[i])
			}
			pos = end
		}
	}
	u.text(left, y+47, length, 22, 13, u.c.ink, "生命 "+num(p.Health)+"     护甲 "+num(p.Armor)+"     护盾 "+num(p.Shields))
	u.text(left, y+69, length, 21, 12, u.c.muted, "基础数值未区分模式，实战以游戏内为准")
}

func (u *nativeUI) drawGuideBody(x, y, w, h int) {
	v := &u.guide
	u.borderBox(x, y, w, h, 10, u.c.surface, u.c.edge)
	left := x + 14
	for _, tab := range []struct{ id, title string }{{"book", "技能百科"}, {"skills", "在线介绍"}, {"perks", "威能"}, {"stadium", "角斗领域"}, {"changes", "版本改动"}, {"trace", "数据溯源"}} {
		if tab.id == "trace" && !u.a.debug {
			continue
		}
		style := "plain"
		if tab.id == v.tab {
			style = "active"
		}
		size := len([]rune(tab.title))*14 + 28
		u.button("guideTab-"+tab.id, tab.title, left, y+10, size, 31, style, func() { u.guideTab(tab.id) })
		left += size + 6
	}
	x, w = x+16, w-32
	y, h = y+49, h-49
	if v.tab == "book" {
		u.hairline(x, y, w, 1, u.c.divider)
		u.drawAbilityBook(x, y+12, w, h-24)
		return
	}
	if v.tab == "changes" {
		u.drawGuideMonths(x, y, w)
		y, h = y+38, h-38
	} else if v.tab == "trace" && u.a.debug {
		u.drawGuideLinks(x, y)
		y, h = y+38, h-38
	}
	u.hairline(x, y, w, 1, u.c.divider)
	label := "暂无相关资料"
	switch v.tab {
	case "changes":
		label = "本月未匹配到这位英雄的改动，可切换月份查看"
		if v.book.filter != "" {
			label = "本月未匹配到该技能的改动，可切换月份或查看全部技能"
		}
		if v.history.loading {
			label = "正在读取补丁…"
		} else if v.history.problem != "" {
			label = v.history.problem
		}
	default:
		if v.busy > 0 {
			label = "正在读取英雄资料…"
		} else if v.partial {
			label = "资料暂时不可用，请稍后刷新"
		} else if v.tab == "stadium" && v.profile.Stadium != nil && !*v.profile.Stadium {
			label = "这位英雄暂未加入角斗领域"
		}
	}
	l := &v.layout
	if l.width != w || l.dpi != u.dpi || l.mode != v.history.mode || l.query != v.tab {
		*l = patchLayout{width: w, dpi: u.dpi, mode: v.history.mode, query: v.tab}
		u.guideRows(l)
		l.total += 14
	}
	u.drawPatchRows(x, y+3, w, h-13, l, label)
}

func (u *nativeUI) drawGuideMonths(x, y, w int) {
	v := &u.guide
	m := v.history.visibleMonth()
	choose := func(month string) { u.guideMonth(month, false) }
	d, _ := time.Parse("2006-01", m)
	var prev, next func()
	if m > patchnotes.FirstMonth(patchnotes.CN) {
		prev = func() { choose(d.AddDate(0, -1, 0).Format("2006-01")) }
	}
	if m < patchNow() {
		next = func() { choose(d.AddDate(0, 1, 0).Format("2006-01")) }
	}
	u.button("guidePrev", "‹", x, y, 31, 28, "plain", prev)
	u.button("guideYear", m[:4]+" 年 ▾", x+34, y, 82, 28, "soft", func() { u.pickMonth(patchnotes.CN, m, true, choose) })
	u.button("guideMonth", strings.TrimLeft(m[5:], "0")+" 月 ▾", x+120, y, 68, 28, "soft", func() { u.pickMonth(patchnotes.CN, m, false, choose) })
	u.button("guideNext", "›", x+192, y, 31, 28, "plain", next)
	u.button("guideLatest", "最新", x+228, y, 58, 28, "link", func() { choose("") })
	mode := v.history.mode
	if mode == "" {
		mode = "全部模式"
	}
	u.drawAbilityFilter(x+298, y, w-298-124)
	u.button("guideModes", mode+"  ▾", x+w-116, y, 116, 28, "soft", func() {
		modes := v.modes()
		labels := slices.Clone(modes)
		labels[0] = "全部模式"
		page, id := v.history.current, u.panelID
		u.popup(labels, func(i int) {
			if id == u.panelID && page == v.history.current && i >= 0 && i < len(modes) {
				v.history.mode = modes[i]
				u.scrollPanel = 0
				u.redraw()
			}
		})
	})
}

func (u *nativeUI) guideRows(l *patchLayout) {
	v := &u.guide
	add := func(text, kind string) {
		if text != "" {
			l.add(u, text, kind, "")
		}
	}
	group := func(title string, items []knowledge.Skill) {
		if len(items) > 0 {
			add(title, "hero")
		}
		for _, s := range items {
			add(s.Name, "ability")
			add(s.Description, "text")
		}
	}
	switch v.tab {
	case "skills":
		group("", v.profile.Abilities)
	case "perks":
		group("次级威能", v.profile.Minor)
		group("主要威能", v.profile.Major)
	case "stadium":
		group("", v.profile.Powers)
	case "changes":
		if v.history.current == nil {
			u.offlineGuideRows(l)
			return
		}
		last, mode, skill := -1, "", ""
		for _, c := range v.changes {
			if !v.matchesSkill(c) || v.history.mode != "" && v.history.mode != c.Mode {
				continue
			}
			if last != c.NoteIndex || mode != c.Mode {
				n := v.history.current.Notes[c.NoteIndex]
				l.add(u, guidePatchTitle(n), "section", c.Mode)
				last, mode, skill = c.NoteIndex, c.Mode, ""
			}
			if c.Ability != skill {
				skill = c.Ability
				add(skill, "ability")
			}
			add(c.Text, "bullet")
		}
	case "trace":
		if !u.a.debug {
			return
		}
		for _, row := range v.trace {
			add(row.Source+"  ·  "+row.Field, "hero")
			if slices.Contains(v.failedSources, row.Source) {
				add("本次未取得有效数据，以下仅列出已有记录。", "dev")
			}
			add(row.Method, "text")
		}
		add("网易大神  ·  官方英雄头像", "hero")
		portraits := &v.cache.portraits
		entry, photo := portraits.index[v.hero.Key], portraits.images[v.hero.Key]
		if photo.bitmap != nil {
			field := "icon"
			if photo.link != photo.entry.Icon {
				field = "smallIconUrl"
			}
			if !photo.retry.IsZero() || photo.entry != entry {
				add("新头像暂未取得，仍显示上次成功读取的图片。", "dev")
			}
			add(fmt.Sprintf("%s 按英雄名称匹配 GUID %s，%s 读取 %s。", portraits.indexed.Local().Format(time.DateTime), entry.GUID, photo.loaded.Local().Format(time.DateTime), field), "text")
		} else if len(portraits.pending) > 0 {
			add("正在读取头像。", "text")
		} else {
			add("未取得可用头像，显示职责图标。", "text")
		}
		add("暴雪国服  ·  版本改动", "hero")
		p := v.history.current
		if p == nil {
			if v.history.loading {
				add("正在读取补丁。", "text")
			} else if v.history.problem != "" {
				add(v.history.problem, "text")
			} else {
				add("打开版本改动后按所选月份读取。", "text")
			}
			return
		}
		add(fmt.Sprintf("%s 读取 %s。按英雄标题或正文首个明确的英雄名匹配，通用小节内另查单条的模式标记。同一公告内按模式、技能和正文去重，共 %d 条。", p.loaded.Local().Format("2006-01-02 15:04:05"), p.Month, len(v.changes)), "text")
		for _, c := range v.changes {
			add(fmt.Sprintf("%s  %s  %s  ·  第 %d 篇 / 第 %d 节 / 第 %d 行", c.Date, c.Mode, c.Ability, c.NoteIndex+1, c.SectionIndex+1, c.LineIndex+1), "bullet")
		}
	}
}

func guidePatchTitle(n patchnotes.Note) string {
	title := strings.TrimSpace(n.Title)
	if date, err := time.Parse(time.DateOnly, n.Date); err == nil {
		for _, layout := range []string{time.DateOnly, "2006年1月2日", "2006年01月02日", "2006年01月2日", "2006年1月02日"} {
			if strings.Contains(title, date.Format(layout)) {
				return title
			}
		}
	}
	return strings.TrimSpace(n.Date + "  " + title)
}

func (u *nativeUI) drawGuideLinks(x, y int) {
	v := &u.guide
	if !u.a.debug || v.tab != "trace" {
		return
	}
	button := func(title, link string, w int) {
		u.button("guideSource-"+title, title, x, y, w, 28, "soft", func() { u.openEvidence(link) })
		x += w + 6
	}
	button("国服英雄", v.hero.CNHeroURL(), 74)
	button("Wikidata", knowledge.EntityURL(v.hero.QID), 76)
	button("Workshop.codes", knowledge.WorkshopURL, 122)
	button("OverFast", knowledge.StatsURL(v.hero.Key), 78)
	button("头像索引", knowledge.PortraitIndexURL, 72)
	if photo := v.cache.portraits.images[v.hero.Key]; photo.link != "" {
		button("原图", photo.link, 50)
	}
	if v.history.current != nil {
		button("国服补丁", v.history.current.URL, 78)
	}
}
