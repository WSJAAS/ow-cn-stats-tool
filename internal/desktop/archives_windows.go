// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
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
		v.id, v.mode, v.role, v.query = "", "", "", ""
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
		input = api.Input{ID: v.id, Name: v.query, Mode: v.mode, Role: v.role, Page: page}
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
	u.box(0, 0, w, 64, 0, u.c.surface)
	right := headingRight(w, x+width, 15)
	u.button("panelClose", "返回", right-64, 15, 64, 34, "soft", u.closePanels)
	if v.id == "" {
		left := x
		if v.fromPrivacy != nil {
			u.button("archiveBack", "‹ 返回", x, 15, 66, 34, "soft", u.archiveBack)
			left += 78
		}
		u.text(left, 0, 150, 64, -20, u.c.ink, "个人档案")
		u.text(left+100, 0, right-left-190, 64, 13, u.c.muted, "本机保存  ·  可离线查看")
		u.edit("archiveName", v.name, "战网名、昵称或玩家 ID", x, 77, width-156, 34, false)
		u.button("archiveSearch", "查询", x+width-148, 77, 70, 34, "primary", u.searchArchives)
		u.button("archiveReset", "全部", x+width-70, 77, 70, 34, "soft", func() { u.setValue("archiveName", ""); u.searchArchives() })
		u.drawArchiveList(x, 124, width, h-136)
		return
	}
	u.button("archiveBack", "‹ 全部档案", x, 15, 96, 34, "soft", u.archiveBack)
	card := v.data.Profile
	if card.Player.ID != v.id {
		u.archiveNotice(x, 78, width, 100)
		return
	}
	u.text(x+110, 5, right-x-302, 30, -18, u.c.ink, card.Player.Name)
	u.text(x+110, 32, right-x-302, 24, 12, u.c.muted, "ID "+v.id+"   ·   更新于 "+archiveUpdated(v.data.Updated))
	if !u.panelBusy {
		u.button("archiveDelete", "删除档案", right-164, 15, 90, 34, "danger", func() {
			u.timer(archiveTimer, 0)
			v.confirming = true
			u.redraw()
		})
	}
	u.drawArchiveCard(x, 74, width, card)
	u.drawArchiveFilters(x, 202, width)
	u.drawArchiveRows(x, 247, width, h-300)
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
		bg := u.c.surface
		if u.hit("archive-"+p.ID, p.Name, x, yy, w-10, rh-6, func() {
			v.listScroll = u.scrollPanel
			v.id = p.ID
			u.loadArchive(1)
		}) {
			bg = u.c.tint
		}
		u.box(x, yy, w-10, rh-6, 10, bg)
		u.box(x+14, yy+11, 38, 38, 19, u.c.tint)
		initial := "?"
		if p.Name != "" {
			initial = string([]rune(p.Name)[0])
		}
		u.center(x+14, yy+11, 38, 38, -16, u.c.accent, initial)
		u.text(x+66, yy+6, w-455, 26, -15, u.c.ink, p.Name)
		u.text(x+66, yy+31, w-455, 21, 12, u.c.muted, "ID  "+p.ID)
		u.right(x+w-405, yy, 112, 60, -15, u.c.ink, fmt.Sprintf("%d 场", p.Count))
		u.right(x+w-276, yy, 198, 60, 13, u.c.muted, archiveUpdated(p.Updated))
		u.center(x+w-57, yy, 36, 60, 19, u.c.accent, "›")
	}
	done()
	u.scrollbar(x+w-4, y, h, len(v.people)*rh, u.scrollPanel)
}

func (u *nativeUI) drawArchiveCard(x, y, w int, p dashen.Profile) {
	u.box(x, y, w, 116, 12, u.c.surface)
	u.text(x+14, y+4, 144, 28, -14, u.c.ink, "已存竞技资料")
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
	u.right(x+156, y+4, w-172, 28, 13, u.c.muted, strings.Join(meta, "   ·   "))
	for i, r := range rolesOf(&p) {
		cw := (w - 20) / 3
		xx := x + 10 + i*cw
		if i > 0 {
			u.box(xx-6, y+36, 1, 40, 0, u.c.edge)
		}
		u.roleIcon(i, xx, y+37)
		u.text(xx+42, y+32, cw-88, 23, -15, u.c.ink, r.Current)
		u.text(xx+42, y+55, cw-90, 20, 12, u.c.muted, "最高 "+dash(r.Peak)+"  ·  "+fmtPct(r.Win))
		if tier := rankIndex(r.Current); tier >= 0 {
			u.rankArt(tier, xx+cw-43, y+33, 36)
		}
		u.hit("archiveRank-"+roleKeys[i], roleNames[i]+" · "+fmtInt(r.Games)+" 场  KDA "+dash(r.KDA), xx, y+32, cw-6, 44, nil)
	}
	heroes := []string{}
	for _, r := range p.Heroes {
		heroes = append(heroes, r.Name+" "+fmtInt(r.Games)+" 场")
	}
	line := "常用英雄    " + strings.Join(heroes, "    ")
	if len(heroes) == 0 {
		line = "暂无常用英雄数据"
	}
	u.text(x+16, y+82, w-32, 26, 13, u.c.muted, line)
	u.hit("archiveHeroes", line, x+16, y+82, w-32, 26, nil)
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
		if u.hit("archiveRole-"+k, roleNames[i], xx, y, 36, 34, func() {
			if v.role == k {
				v.role = ""
			} else {
				v.role = k
			}
			u.searchArchives()
		}) || active {
			u.box(xx, y, 36, 34, 6, u.c.tint)
		}
		u.drawRole(k, xx+3, y+2, 30)
		if active {
			u.box(xx+3, y+33, 30, 2, 0, u.c.accent)
		}
	}
	u.button("archiveReset", "重置", x+w-50, y, 50, 34, "link", func() {
		v.mode, v.role = "", ""
		u.setValue("archiveMatch", "")
		u.searchArchives()
	})
}

func (u *nativeUI) drawArchiveRows(x, y, w, h int) {
	v := &u.records
	if u.panelBusy || u.panelIssue {
		u.archiveNotice(x, y, w, h)
		return
	}
	page := v.data
	col := [...]int{0, 112, 216 + (w-640)/4, w - 388, w - 290, w - 211, w - 138, w - 68, w}
	headers := []string{"时间 / 模式", "地图 / 英雄", "", "击 / 助 / 死", "最后一击", "伤害", "治疗", "抵挡"}
	for i, label := range headers {
		if i < 3 {
			u.text(x+8+col[i], y, col[i+1]-col[i]-8, 26, 12, u.c.muted, label)
		} else {
			u.right(x+col[i], y, col[i+1]-col[i]-12, 26, 12, u.c.muted, label)
		}
	}
	extra := col[3] - col[2] - 36
	if extra >= 54 {
		u.center(x+col[2]+36, y, min(84, extra), 26, 12, u.c.muted, "比分")
	}
	if extra >= 150 {
		u.center(x+col[2]+120, y, extra-84, 26, 12, u.c.muted, "时长")
	}
	y, h = y+28, h-28
	if len(page.Matches) == 0 {
		u.center(x, y, w, h, 14, u.c.muted, "没有匹配的已存对局")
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
		hint := miniMatchHint(m.Match, m.Mode)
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
		u.text(x+9, yy+3, 100, 21, 12, u.c.ink, matchDate(m.Begin))
		u.text(x+9, yy+23, 100, 20, 12, u.c.muted, modeLabel(m.Mode))
		u.text(x+120, yy+3, col[2]-124, 21, -13, u.c.ink, dash(m.Map))
		u.text(x+120, yy+23, col[2]-124, 20, 12, u.c.muted, dash(m.Hero))
		u.drawRole(m.RoleType, x+col[2], yy+9, 29)
		if extra >= 54 {
			u.center(x+col[2]+36, yy, min(84, extra), rh, 13, u.c.ink, matchScore(m.Match))
		}
		if extra >= 150 {
			u.center(x+col[2]+120, yy, extra-84, rh, 13, u.c.muted, dash(matchDuration(m.Duration)))
		}
		for i, n := range []string{kdaText(m.Stats), fmtInt(m.FinalHit), fmtInt(m.Damage), fmtInt(m.Heal), fmtInt(m.Resist)} {
			u.right(x+col[i+3], yy, col[i+4]-col[i+3]-12, rh, 13, u.c.ink, n)
		}
		yy += rh
		if open {
			party := "—"
			if m.PartyCount != nil {
				party = strconv.Itoa(*m.PartyCount)
			}
			label := fmt.Sprintf("比分 %s   ·   时长 %s   ·   承伤 %s   ·   受疗 %s   ·   开黑队友 %s", matchScore(m.Match), matchDuration(m.Duration), fmtInt(m.Taken), fmtInt(m.Received), party)
			if m.Mode == "sport" && m.Rank != "" {
				label += "   ·   当场 " + m.Rank
			}
			u.box(x, yy, w-6, 42, 5, u.c.surface)
			u.text(x+10, yy, w-28, 42, 13, u.c.ink, label)
			u.hit("archiveStats", label+"\n"+m.ID, x, yy, w-6, 42, nil)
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
	u.box(x, y, 494, 214, 14, u.c.surface)
	u.text(x+24, y+18, 448, 34, -19, u.c.ink, "删除这份个人档案？")
	u.text(x+24, y+61, 448, 26, -15, u.c.bad, u.records.data.Profile.Player.Name)
	u.text(x+24, y+91, 448, 24, 13, u.c.ink, "本机保存的该玩家资料和全部对局将被删除，操作无法撤销。")
	u.text(x+24, y+115, 448, 24, 13, u.c.muted, "收藏和备注保留。自动保存开启时，再查本人会重新建档。")
	if u.records.deleting {
		u.center(x, y+160, 494, 32, 14, u.c.muted, "正在删除…")
		return
	}
	u.button("archiveCancel", "取消", x+260, y+159, 84, 34, "soft", func() { u.records.confirming = false; u.redraw() })
	u.button("archiveConfirm", "确认删除", x+355, y+159, 112, 34, "danger", u.deleteArchive)
}
