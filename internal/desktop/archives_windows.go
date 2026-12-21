// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
)

// Browsing snapshots has its own navigation and never triggers an online
// player lookup, even if a session expires while the archive is open.
type archiveView struct {
	people                                []archive.Summary
	data                                  archive.Page
	id, name, query, mode, role, expanded string
	season                                string // Empty includes older matches without a recorded season.
	page, listScroll                      int
	read                                  reportRequest
	fromPrivacy                           *config.Settings
	confirming, deleting                  bool
}

func (v *archiveView) editID() string {
	if v.id == "" {
		return "archiveName"
	}
	return "archiveMatch"
}

func (u *nativeUI) openArchives() {
	var origin *config.Settings
	if u.panel == "privacy" {
		saved := u.draft
		origin = &saved
	}
	u.openPanel("archives")
	u.records.fromPrivacy = origin
	u.loadArchive(1)
}
func (u *nativeUI) archiveBack() {
	v := &u.records
	if v.deleting {
		return
	}
	if v.confirming {
		v.confirming = false
		u.redraw()
		return
	}
	if v.id != "" {
		v.id, v.mode, v.role, v.query, v.season = "", "", "", "", ""
		v.data = archive.Page{}
		u.loadArchive(1)
		return
	}
	if v.fromPrivacy != nil {
		u.returnPrivacy(*v.fromPrivacy)
		return
	}
	u.closePanels()
}

func (u *nativeUI) searchArchives() {
	v := &u.records
	if v.deleting || v.confirming {
		return
	}
	text := u.value(v.editID())
	if v.id == "" {
		v.name = text
		v.listScroll = 0
	} else {
		v.query = text
	}
	u.loadArchive(1)
}

func (u *nativeUI) loadArchive(page int) {
	v := &u.records
	if v.deleting {
		return
	}
	u.timer(archiveTimer, 0)
	u.scrollPanel = 0
	v.page, v.expanded = page, ""
	action := "archives"
	input := api.Input{Name: v.name}
	if v.id != "" {
		action = "archive-read"
		input = api.Input{ID: v.id, Name: v.query, Mode: v.mode, Role: v.role, Season: v.season, Page: page}
	}
	u.panelBusy = true
	u.panelFeedback("", false)
	// The search, filter and page buttons all replace the same pending read.
	u.fetchReport(&v.read, action, input, func(result any, err error) {
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		if action == "archives" {
			v.people = result.([]archive.Summary)
			u.scrollPanel = v.listScroll
		} else {
			v.data = result.(archive.Page)
		}
		u.redraw()
	})
}

func (u *nativeUI) saveCurrentArchive() {
	if u.savingArchive || u.profile == nil || u.profileBusy || u.listBusy {
		return
	}
	// Copy only the displayed player's typed card and the loaded page. Never
	// retain a reference to a live row that could be changed by enrichment.
	card, mode := *u.profile, u.mode
	rows := make([]dashen.Match, 0, len(u.rows))
	extras := map[string]dashen.RowStats{}
	for _, row := range u.rows {
		if row.ID == "" {
			continue
		}
		rows = append(rows, row.Match)
		if !row.pending && !row.failed && row.party != nil {
			extras[row.ID] = dashen.RowStats{FinalHit: row.FinalHit, PartyNames: make([]string, len(row.party))}
		}
	}
	a := u.a
	ctx := a.backend.ArchiveContext(u.ctx)
	u.savingArchive = true
	u.redraw()
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		err := a.backend.SaveArchive(ctx, card, mode, rows, extras)
		a.post(func() {
			u.savingArchive = false
			if err != nil {
				u.toast(err.Error())
				return
			}
			if u.panel == "archives" && !u.records.confirming {
				u.loadArchive(u.records.page)
			}
			u.toast(fmt.Sprintf("%s 已存档 · 本页 %d 场", card.Player.Name, len(rows)))
		})
	}()
}

func (u *nativeUI) deleteArchive() {
	v := &u.records
	if v.id == "" || v.data.Profile.Player.ID != v.id || !v.confirming || v.deleting {
		return
	}
	v.deleting = true
	id := u.panelID
	u.fetch(u.ctx, "archive-delete", api.Input{ID: v.id, Confirm: true}, func(_ any, err error) {
		if u.panelID != id {
			return
		}
		v.deleting, v.confirming = false, false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		u.archiveBack()
		u.toast("已删除该玩家的本机档案")
	})
}
func (u *nativeUI) clearArchives() {
	if u.panelBusy || !u.confirm("清空全部战绩档案", "将永久删除本机所有玩家档案和已保存对局。收藏、备注、登录状态和服务器数据不受影响。确定清空？") {
		return
	}
	id := u.panelID
	u.panelBusy = true
	u.fetch(u.ctx, "archives-clear", api.Input{Confirm: true}, func(_ any, err error) {
		if u.panelID != id {
			return
		}
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		u.panelFeedback("已清空本机全部战绩档案", false)
	})
}

func archiveUpdated(at int64) string {
	if at == 0 {
		return "—"
	}
	return time.UnixMilli(at).Format("2006/01/02 15:04")
}
func (u *nativeUI) drawArchives(w, h int) {
	u.hit("windowDrag", "", 0, 0, w, 60, nil)
	v := &u.records
	width := min(1080, w-32)
	x := (w - width) / 2
	if v.confirming {
		u.confirmArchiveDeletion(w, h)
		return
	}
	u.box(0, 0, w, 64, 0, u.c.chrome)
	if u.useD2D() {
		glow := float32(0.45)
		if u.c.dark {
			glow = 0.65
		}
		u.d2d.drawTopGlow(12, 0, float32(w-24), 1.5, u.c.accent, u.c.cyan, glow)
	}
	u.hairline(0, 63, w, 1, u.c.edge)
	right := headingRight(w, x+width, 15)
	id := "panelClose"
	if v.fromPrivacy != nil || v.id != "" {
		id = "archiveBack"
	}
	u.backButton(id, 16, 16)
	left := max(x, 102)
	if v.id == "" {
		u.box(left, 24, 3, 16, 2, u.c.accent)
		u.text(left+10, 0, 140, 64, -19, u.c.ink, "个人档案")
		u.text(left+108, 0, right-left-112, 64, 12, u.c.muted, "本机 SQLite 离线保存 · 随时可查")
		u.edit("archiveName", v.name, "战网名、昵称或玩家 ID", x, 77, width-156, 34, false)
		u.button("archiveSearch", "查询", x+width-148, 77, 70, 34, "primary", u.searchArchives)
		u.button("archiveReset", "全部", x+width-70, 77, 70, 34, "soft", func() { u.setValue("archiveName", ""); u.searchArchives() })
		u.drawArchiveList(x, 124, width, h-136)
		return
	}
	card := v.data.Profile
	if card.Player.ID != v.id {
		u.archiveNotice(x, 78, width, 100)
		return
	}
	u.text(left, 7, right-left-218, 28, -17, u.c.ink, card.Player.Name)
	ready := !u.panelBusy && !u.panelIssue
	sub := "ID " + v.id
	if ready {
		sub += "  ·  更新于 " + archiveUpdated(v.data.Updated)
	}
	u.monoText(left, 34, right-left-218, 22, 11, u.c.muted, sub)
	u.drawArchiveSeason(right-208, 15)
	u.drawArchiveFilters(x, 202, width)
	if !ready {
		// Keep the native search edit and season picker usable during a read.
		// The previous season's stats must not appear under the new label.
		u.archiveNotice(x, 74, width, 116)
		return
	}
	u.button("archiveDelete", "删除档案", right-90, 15, 90, 34, "danger", func() {
		u.timer(archiveTimer, 0)
		v.confirming = true
		u.redraw()
	})
	u.drawArchiveCard(x, 74, width, card)
	u.drawArchiveRows(x, 247, width, h-300)
}

func archiveSeasonName(season string) string {
	if season == "" {
		return "未标赛季"
	}
	return dashen.SeasonLabel(season)
}

func (u *nativeUI) drawArchiveSeason(x, y int) {
	v := &u.records
	if len(v.data.Seasons) == 0 && v.season == "" {
		u.button("archiveSeason", "全部赛季", x, y, 108, 34, "soft", nil)
		return
	}
	label := "全部赛季"
	if v.season != "" {
		label = "赛季 " + dashen.SeasonLabel(v.season)
	}
	u.button("archiveSeason", label+"  ▾", x, y, 108, 34, "active", func() {
		panel, player := u.panelID, v.id
		ids := append([]string{""}, v.data.Seasons...)
		options := make([]string, len(ids))
		for i, season := range ids {
			options[i] = "全部赛季"
			if season != "" {
				options[i] = dashen.SeasonLabel(season)
			}
			if season == v.season {
				options[i] += "  ✓"
			}
		}
		u.popup(options, func(i int) {
			if u.panelID == panel && v.id == player && i >= 0 && i < len(ids) {
				u.selectArchiveSeason(ids[i])
			}
		})
	})
}

func (u *nativeUI) selectArchiveSeason(season string) {
	v := &u.records
	if v.season == season || v.confirming || v.deleting || (season != "" && !slices.Contains(v.data.Seasons, season)) {
		return
	}
	v.season = season
	u.searchArchives()
}

func (u *nativeUI) archiveNotice(x, y, w, h int) {
	message := "正在读取本机档案…"
	if u.panelIssue {
		message = u.panelMessage
		u.button("archiveRetry", "重试", x+w/2-40, y+h/2+6, 80, 30, "active", func() { u.loadArchive(u.records.page) })
	}
	u.center(x, y+h/2-32, w, 28, 14, u.c.muted, message)
}

func (u *nativeUI) drawArchiveList(x, y, w, h int) {
	v := &u.records
	if u.panelBusy || u.panelIssue {
		u.archiveNotice(x, y, w, h)
		return
	}
	if len(v.people) == 0 {
		message := "暂无档案"
		sub := "读取本人战绩后会自动建档，也可在玩家页点“存入档案”。"
		if u.a.prefs.DisableArchive {
			sub = "已关闭自动保存，可在玩家页手动存入档案。"
		}
		if v.name != "" {
			message = "未找到匹配的玩家"
			sub = "换个关键词，或点“全部”查看所有档案。"
		}
		u.center(x, y+h/3, w, 36, -19, u.c.ink, message)
		u.center(x, y+h/3+38, w, 28, 14, u.c.muted, sub)
		return
	}
	u.text(x+12, y, 200, 28, -13, u.c.muted, fmt.Sprintf("已保存 %d 位玩家", len(v.people)))
	u.right(x+w-405, y, 112, 28, 13, u.c.muted, "已存对局")
	u.right(x+w-276, y, 198, 28, 13, u.c.muted, "上次更新")
	y, h = y+32, h-32
	const rh = 66
	u.maxScroll = max(0, len(v.people)*rh-h)
	u.scrollPanel = min(u.scrollPanel, u.maxScroll)
	done := u.clip(x, y, w, h)
	for i, p := range v.people {
		yy := y + rh*i - u.scrollPanel
		if yy+rh < y || yy >= y+h {
			continue
		}
		hot := u.hit("archive-"+p.ID, p.Name, x, yy, w-10, rh-6, func() {
			v.listScroll = u.scrollPanel
			v.id = p.ID
			u.loadArchive(1)
		})
		bg, edge := u.c.surface, u.c.edge
		if hot {
			bg, edge = u.c.elevated, u.c.accentRing
		}
		u.borderBox(x, yy, w-10, rh-6, 9, bg, edge)
		if u.useD2D() {
			u.d2d.fillEllipse(float32(x+33), float32(yy+30), 18, 18, u.c.tint, 1)
			u.d2d.strokeCircle(float32(x+33), float32(yy+30), 18, 1.25, u.c.accent, 0.7)
		} else {
			u.box(x+14, yy+11, 38, 38, 19, u.c.tint)
		}
		initial := "?"
		if p.Name != "" {
			initial = string([]rune(p.Name)[0])
		}
		u.center(x+15, yy+12, 36, 36, -15, u.c.accent, initial)
		u.text(x+66, yy+7, w-455, 25, -15, u.c.ink, p.Name)
		u.monoText(x+66, yy+32, w-455, 20, 11, u.c.muted, "ID "+p.ID)
		u.monoRight(x+w-405, yy, 112, 60, -14, u.c.cyan, fmt.Sprintf("%d 场", p.Count))
		u.monoRight(x+w-276, yy, 198, 60, 12, u.c.muted, archiveUpdated(p.Updated))
		u.vectorIcon("chevronRight", x+w-46, yy+23, 14, u.c.accent)
	}
	done()
	u.scrollbar(x+w-4, y, h, len(v.people)*rh, u.scrollPanel)
}

func (u *nativeUI) drawArchiveCard(x, y, w int, p dashen.Profile) {
	u.card(x, y, w, 116, 10, true)
	u.box(x+14, y+11, 3, 13, 2, u.c.accent)
	title := "上次默认查询的竞技统计"
	if u.records.season != "" {
		title = dashen.SeasonLabel(u.records.season) + " · 竞技资料"
	}
	u.text(x+23, y+4, 186, 28, -14, u.c.ink, title)
	if p.Season != u.records.season || (p.Games == "" && p.Win == "" && len(p.Roles) == 0 && len(p.Heroes) == 0) {
		message := "尚未保存默认查询的竞技统计"
		if u.records.season != "" {
			message = dashen.SeasonLabel(u.records.season) + " 暂无已存竞技统计"
		}
		u.center(x+14, y+36, w-28, 48, 14, u.c.muted, message)
		return
	}
	meta := []string{}
	if p.Title != "" {
		meta = append(meta, p.Title)
	}
	if p.Level != "" {
		meta = append(meta, "等级 "+p.Level)
	}
	if p.Hours != "" {
		meta = append(meta, p.Hours+" 小时")
	}
	meta = append(meta, fmtInt(p.Games)+" 场", "胜率 "+fmtPct(p.Win))
	u.monoRight(x+214, y+4, w-230, 28, 12, u.c.muted, strings.Join(meta, " · "))
	gap := 8
	cw := (w - 28 - 2*gap) / 3
	for i, r := range rolesOf(&p) {
		xx := x + 14 + i*(cw+gap)
		u.borderBox(xx, y+34, cw, 44, 7, u.c.soft, u.c.edge)
		if tier := rankIndex(r.Current); tier >= 0 {
			if tierCol, ok := tiers[rankNames[tier]]; ok {
				strength := float32(0.14)
				if u.c.dark {
					strength = 0.22
				}
				u.rankGlow(xx+1, y+35, cw-2, 42, 6, tierCol, float32(xx+cw-24), float32(y+56), 44, 30, strength)
			}
		}
		u.drawIconAsset(roleKeys[i], xx+8, y+42, 28, u.c.ink)
		u.text(xx+42, y+36, cw-88, 21, -14, u.c.ink, r.Current)
		u.monoText(xx+42, y+57, cw-90, 18, 11, u.c.muted, "最高 "+dash(r.Peak)+" · "+fmtPct(r.Win))
		if tier := rankIndex(r.Current); tier >= 0 {
			u.rankArt(tier, xx+cw-40, y+39, 34)
		}
		u.hit("archiveRank-"+roleKeys[i], roleNames[i]+" · "+fmtInt(r.Games)+" 场  KDA "+dash(r.KDA), xx, y+34, cw, 44, nil)
	}
	heroes := []string{}
	for _, r := range p.Heroes {
		heroes = append(heroes, r.Name+" "+fmtInt(r.Games)+" 场")
	}
	line := "常用英雄   " + strings.Join(heroes, "   ·   ")
	if len(heroes) == 0 {
		line = "暂无常用英雄数据"
	}
	u.text(x+16, y+84, w-32, 26, 12, u.c.muted, line)
	u.hit("archiveHeroes", line, x+16, y+84, w-32, 26, nil)
}

func (u *nativeUI) drawArchiveFilters(x, y, w int) {
	v := &u.records
	u.edit("archiveMatch", v.query, "搜索地图、英雄或对局编号", x, y, w-404, 34, false)
	u.button("archiveSearch", "查询", x+w-398, y, 56, 34, "primary", u.searchArchives)
	for i, m := range []string{"", "sport", "leisure"} {
		style := "soft"
		if v.mode == m {
			style = "active"
		}
		u.button("archiveMode-"+m, []string{"全部", "竞技", "休闲"}[i], x+w-330+i*53, y, 50, 34, style, func() { v.mode = m; u.searchArchives() })
	}
	for i, k := range roleKeys {
		xx := x + w - 164 + i*38
		active := v.role == k
		hot := u.hit("archiveRole-"+k, roleNames[i], xx, y, 36, 34, func() {
			if v.role == k {
				v.role = ""
			} else {
				v.role = k
			}
			u.searchArchives()
		})
		if active {
			u.borderBox(xx, y, 36, 34, 6, u.c.tint, u.c.accentRing)
			u.drawRoleTinted(k, xx+4, y+3, 28, u.c.accent)
			u.box(xx+6, y+31, 24, 2, 1, u.c.accent)
		} else {
			if hot {
				u.borderBox(xx, y, 36, 34, 6, u.c.soft, u.c.edgeStrong)
			} else {
				u.borderBox(xx, y, 36, 34, 6, u.c.surface, u.c.edge)
			}
			u.drawRole(k, xx+4, y+3, 28)
		}
	}
	u.button("archiveReset", "重置", x+w-50, y, 50, 34, "link", func() {
		v.mode, v.role, v.season = "", "", ""
		u.setValue("archiveMatch", "")
		u.searchArchives()
	})
}

func (u *nativeUI) drawArchiveRows(x, y, w, h int) {
	v := &u.records
	page := v.data
	col := [...]int{0, 112, 216 + (w-640)/4, w - 388, w - 290, w - 211, w - 138, w - 68, w}
	headers := []string{"时间 / 赛季 / 模式", "地图 / 英雄", "", "击 / 助 / 死", "最后一击", "伤害", "治疗", "抵挡"}
	u.borderBox(x, y, w-6, 26, 6, u.c.soft, u.c.divider)
	for i, label := range headers {
		if i < 3 {
			u.text(x+10+col[i], y, col[i+1]-col[i]-8, 26, -11, u.c.muted, label)
		} else {
			u.right(x+col[i], y, col[i+1]-col[i]-12, 26, -11, u.c.muted, label)
		}
	}
	extra := col[3] - col[2] - 36
	if extra >= 54 {
		u.center(x+col[2]+36, y, min(84, extra), 26, -11, u.c.muted, "比分")
	}
	if extra >= 150 {
		u.center(x+col[2]+120, y, extra-84, 26, -11, u.c.muted, "时长")
	}
	y, h = y+28, h-28
	if len(page.Matches) == 0 {
		message := "没有匹配的已存对局"
		if v.season != "" {
			message = dashen.SeasonLabel(v.season) + " 没有符合条件的已存对局"
		}
		u.center(x, y, w, h, 14, u.c.muted, message)
	}
	const rh = 48
	total := len(page.Matches) * rh
	if v.expanded != "" {
		total += 44
	}
	u.maxScroll = max(0, total-h)
	u.scrollPanel = min(u.scrollPanel, u.maxScroll)
	done := u.clip(x, y, w, h)
	yy := y - u.scrollPanel
	for _, m := range page.Matches {
		rowY := yy
		open := v.expanded == m.ID
		season := archiveSeasonName(m.Season)
		hint := season + " · " + miniMatchHint(m.Match, m.Mode)
		hot := u.hit("savedMatch-"+m.ID, hint, x, yy, w-6, rh, func() {
			if v.expanded == m.ID {
				v.expanded = ""
			} else {
				v.expanded = m.ID
				u.scrollPanel += max(0, rowY+rh+44-y-h)
			}
			u.redraw()
		})
		u.outcomeRow(x, yy, w-6, rh, m.Result, hot || open)
		u.monoText(x+11, yy+4, 100, 20, 11, u.c.ink, matchDate(m.Begin))
		u.text(x+11, yy+24, 100, 19, 11, u.c.muted, season+" · "+modeLabel(m.Mode))
		u.text(x+120, yy+4, col[2]-124, 20, -13, u.c.ink, dash(m.Map))
		u.text(x+120, yy+24, col[2]-124, 19, 11, u.c.muted, dash(m.Hero))
		u.drawRole(m.RoleType, x+col[2], yy+9, 27)
		if extra >= 54 {
			u.monoCenter(x+col[2]+36, yy-1, min(84, extra), rh, 12, u.c.ink, matchScore(m.Match))
		}
		if extra >= 150 {
			u.monoCenter(x+col[2]+120, yy-1, extra-84, rh, 12, u.c.muted, dash(matchDuration(m.Duration)))
		}
		for i, n := range []string{kdaText(m.Stats), fmtInt(m.FinalHit), fmtInt(m.Damage), fmtInt(m.Heal), fmtInt(m.Resist)} {
			size, ink := 12, u.c.sub
			if i <= 1 {
				size, ink = -12, u.c.ink
			}
			u.monoRight(x+col[i+3], yy-1, col[i+4]-col[i+3]-12, rh, size, ink, n)
		}
		yy += rh
		if open {
			party := "—"
			if m.PartyCount != nil {
				party = strconv.Itoa(*m.PartyCount)
			}
			label := fmt.Sprintf("比分 %s  ·  时长 %s  ·  承伤 %s  ·  受疗 %s  ·  开黑队友 %s", matchScore(m.Match), matchDuration(m.Duration), fmtInt(m.Taken), fmtInt(m.Received), party)
			if m.Mode == "sport" && m.Rank != "" {
				label += "  ·  当场 " + m.Rank
			}
			u.borderBox(x, yy, w-6, 40, 6, u.c.elevated, u.c.edge)
			u.monoText(x+12, yy, w-30, 40, 12, u.c.sub, label)
			u.hit("archiveStats", label+"\n"+m.ID, x, yy, w-6, 40, nil)
			yy += 44
		}
	}
	done()
	u.scrollbar(x+w-4, y, h, total, u.scrollPanel)
	bottom := y + h + 9
	pages := max(1, (page.Total+archive.PageSize-1)/archive.PageSize)
	var prev, next func()
	if v.page > 1 {
		prev = func() { u.loadArchive(v.page - 1) }
	}
	if v.page < pages {
		next = func() { u.loadArchive(v.page + 1) }
	}
	u.text(x, bottom, w-260, 34, 13, u.c.muted, fmt.Sprintf("已存 %d 场  ·  点击一行查看个人明细", page.Total))
	u.button("archivePrev", "上一页", x+w-236, bottom, 74, 34, "soft", prev)
	u.center(x+w-162, bottom, 88, 34, 13, u.c.ink, fmt.Sprintf("%d / %d", v.page, pages))
	u.button("archiveNext", "下一页", x+w-74, bottom, 74, 34, "soft", next)
}

func (u *nativeUI) confirmArchiveDeletion(w, h int) {
	x, y := (w-494)/2, (h-214)/2
	u.elevatedCard(x, y, 494, 214, 12, true)
	u.text(x+24, y+18, 448, 34, -19, u.c.ink, "删除这份个人档案？")
	u.text(x+24, y+61, 448, 26, -15, u.c.bad, u.records.data.Profile.Player.Name)
	u.text(x+24, y+91, 448, 24, 13, u.c.sub, "本机保存的该玩家资料和全部对局将被删除，操作无法撤销。")
	u.text(x+24, y+115, 448, 24, 13, u.c.muted, "收藏和备注保留。自动保存开启时，再查本人会重新建档。")
	if u.records.deleting {
		u.center(x, y+160, 494, 32, 14, u.c.muted, "正在删除…")
		return
	}
	u.button("archiveCancel", "取消", x+260, y+159, 84, 34, "soft", u.goBack)
	u.button("archiveConfirm", "确认删除", x+355, y+159, 112, 34, "danger", u.deleteArchive)
}
