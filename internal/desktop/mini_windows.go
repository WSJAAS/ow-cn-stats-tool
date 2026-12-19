// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

// Keep the controls and their hit rectangles fixed while the data changes.
// At the minimum size all three match links still have their own row.
func (u *nativeUI) drawMini(w, h int) {
	u.box(0, 0, w, 36, 0, u.c.surface)
	u.hit("drag", "拖动小窗", 0, 0, 26, 36, func() {})
	for i := 0; i < 6; i++ {
		u.box(9+5*(i%2), 11+6*(i/2), 3, 3, 1, u.c.muted)
	}
	u.edit("query", "", "战网名#编号 / 本地昵称", 26, 4, w-156, 28, false)
	u.button("search", "查", w-126, 4, 27, 28, "active", u.focusQuery)
	u.button("quick", "常用", w-97, 4, 36, 28, "plain", u.quick)
	u.button("main", "展开", w-60, 4, 36, 28, "plain", func() { u.a.show(false) })
	u.button("hide", "×", w-24, 4, 24, 28, "plain", u.a.hide)
	if u.profile == nil {
		u.stopMotion()
		u.drawMiniEmpty(w, h)
	} else {
		matches := u.miniMatches()
		scene := miniScene{mode: u.targetMode(), role: u.miniRole, player: u.profile.Player.ID}
		for i, m := range matches {
			scene.matches[i] = m.ID
		}
		f := u.miniFrameFor(scene)
		top := u.drawMiniPlayer(w, h, f)
		roleHeight := min(54, 40+max(0, h-225)/4)
		u.drawMiniRoles(w, top, roleHeight, f)
		top += roleHeight + 2
		u.drawMiniRecent(w, top, h-29-top, matches, f)
	}
	u.drawMiniTools(w, h)
}

func (u *nativeUI) drawMiniEmpty(w, h int) {
	label, action := "扫码登录", u.openScan
	if !supportsScan {
		label = "手动登录"
	}
	if u.signedIn {
		label, action = "查询玩家", func() { u.focus("query") }
	}
	if u.profileBusy {
		label, action = "正在读取…", nil
	}
	u.drawProductIcon(w/2-25, h/2-50, 50)
	u.button("login", label, w/2-60, h/2+16, 120, 34, "primary", action)
}

func (u *nativeUI) drawMiniPlayer(w, h int, f miniFrame) int {
	p := u.profile.Player
	height := 36
	if h >= 282 && p.Note != "" {
		height = 48
	}
	center := 36 + height/2
	nameH := height
	if p.Note != "" {
		nameH = height/2 + 2
		u.text(10, 36+nameH, w-198, height-nameH, 12, u.c.muted, p.Note)
	}
	u.text(10, 36, w-198, nameH, -15, u.c.ink, p.Name)
	u.hit("miniPlayer", strings.TrimSpace(p.Name+"\n"+p.Note), 8, 36, w-196, height, nil)
	star := "☆"
	if p.Favorite {
		star = "★"
	}
	u.button("favorite", star, w-187, center-13, 26, 26, "plain", u.favorite)
	u.button("refresh", "刷新", w-160, center-13, 40, 26, "plain", u.refresh)
	// An opaque track with one moving thumb makes both modes discoverable.
	x, y := w-114, center-14
	u.box(x, y, 106, 28, 8, u.c.surface)
	u.box(x+2+int(math.Round(f.slider*51)), y+2, 51, 24, 7, u.c.tint)
	for i, mode := range []string{"sport", "leisure"} {
		xx := x + 2 + i*51
		active := u.targetMode() == mode
		hot := u.hit("miniMode-"+mode, "", xx, y, 51, 28, func() {
			if mode != u.targetMode() {
				u.loadMatches(mode, 1, false)
			}
		})
		ink, size := u.c.muted, 13
		if active {
			ink, size = u.c.accent, -13
		} else if hot {
			ink = u.c.ink
		}
		u.center(xx, y, 51, 28, size, ink, modeLabel(mode))
	}
	return 36 + height
}

func miniRoleName(role string) string {
	for i, key := range roleKeys {
		if key == role {
			return roleNames[i]
		}
	}
	return "全部"
}

func (u *nativeUI) selectMiniRole(role string) {
	if u.miniRole == role {
		role = ""
	}
	u.miniRole = role
	u.fillMiniMatches()
}

// The profile contains competitive season ranks only. In leisure mode
// derive each card solely from matches in that mode, never from the profile.
func (u *nativeUI) miniRoleText(i int) (value, hint string) {
	key, name := roleKeys[i], roleNames[i]
	if u.targetMode() == "sport" {
		for _, r := range u.profile.Roles {
			if r.Key != key {
				continue
			}
			return dash(r.Current), fmt.Sprintf("竞技 · %s  %s  最高 %s\n赛季 %s 场  胜率 %s  KDA %s", name, dash(r.Current), dash(r.Peak), fmtInt(r.Games), fmtPct(r.Win), dash(r.KDA))
		}
		return "—", "暂无" + name + "竞技段位"
	}
	rows := u.miniRoleMatches(key)
	if len(rows) == 0 {
		return "—", "已读取的休闲对局中暂无" + name + "记录"
	}
	sum := summarize(rows)
	value = fmt.Sprintf("%d胜 %d负", sum.wins, sum.losses)
	if sum.draws != 0 || sum.wins+sum.losses != len(rows) {
		value = "胜率 " + sum.winRate
	}
	return value, fmt.Sprintf("休闲 · %s近 %d 场\n胜率 %s  KDA %s", name, len(rows), sum.winRate, sum.kda)
}

func (u *nativeUI) drawMiniRoles(w, y, h int, f miniFrame) {
	for i, key := range roleKeys {
		x := 8 + i*(w-10)/3
		width := 8 + (i+1)*(w-10)/3 - x - 6
		value, hint := u.miniRoleText(i)
		selected := key == u.miniRole
		action := "筛选" + roleNames[i]
		if selected {
			action = "恢复全部位置"
		}
		hint += fmt.Sprintf("\n点击或按 Alt+%d %s", i+1, action)
		hot := u.hit("miniRole-"+key, hint, x, y, width, h, func() { u.selectMiniRole(key) })
		amount := f.highlight[i]
		if hot && !selected {
			amount = max(amount, 0.45)
		}
		bg := mixMiniColor(u.c.surface, u.c.tint, amount)
		u.box(x, y, width, h, 8, bg)
		if amount > 0 {
			u.box(x+6, y+h-3, width-12, 2, 1, mixMiniColor(bg, u.c.accent, amount))
		}
		ink := u.c.muted
		if selected {
			ink = u.c.accent
		}
		cy := y + h/2
		if u.targetMode() == "sport" {
			u.emblem(x+2, cy-20, value)
			u.text(x+39, cy-19, width-41, 18, 12, ink, roleNames[i])
			u.text(x+39, cy-2, width-41, 20, -14, u.c.ink, value)
		} else {
			u.center(x, cy-19, width, 18, 12, ink, roleNames[i])
			u.center(x, cy-2, width, 20, -14, u.c.ink, value)
		}
	}
}

func (u *nativeUI) drawMiniRecent(w, y, h int, rows []dashen.Match, f miniFrame) {
	head := min(30, max(23, h-66))
	scope := miniRoleName(u.miniRole)
	busy := u.listBusy || u.profileBusy
	label := scope + " · 近况"
	if len(rows) > 0 {
		label = fmt.Sprintf("%s · 近%d场", scope, len(rows))
	}
	if u.miniRole != "" {
		u.hit("miniAll", "清除位置筛选 · Alt+0", 8, y, 93, head, func() { u.selectMiniRole("") })
		label += " ×"
	}
	if busy {
		label = "正在更新…"
	} else if u.miniSearching {
		label = scope + " · 补读中"
	}
	u.text(10, y, 100, head, -12, u.c.accent, label)
	if len(rows) > 0 {
		sum := summarize(rows)
		u.center(101, y, w-204, head, 12, u.c.muted, "胜率 "+sum.winRate+"   KDA "+sum.kda)
		u.right(w-112, y, 91, head, 12, u.c.muted, "击 / 助 / 死")
	}
	y, h = y+head, h-head
	rowH := h / miniMatchCount
	u.box(8, y, w-16, h, 8, u.c.surface)
	for i, m := range rows {
		u.drawMiniRow(w, y+i*rowH, rowH, m, f.reveal, busy)
	}
	if len(rows) == miniMatchCount {
		return
	}
	text := "暂无" + modeLabel(u.targetMode()) + "对局"
	switch {
	case busy || u.miniSearching:
		text = "正在读取" + modeLabel(u.targetMode()) + "对局…"
	case u.reportError != "" || u.miniMoreError != "":
		text = "暂时无法加载更多对局"
	case u.miniLimited:
		text = "已读对局中没有更多" + miniRoleName(u.miniRole) + "记录"
	case u.miniRole != "" && len(rows) == 0:
		text = "暂无" + miniRoleName(u.miniRole) + "对局，点选中位置返回全部"
	case len(rows) > 0:
		text = fmt.Sprintf("仅有 %d 场可用记录", len(rows))
	}
	u.center(12, y+len(rows)*rowH, w-24, h-len(rows)*rowH, 12, u.c.muted, text)
}

func miniMatchHint(m dashen.Match, mode string) string {
	label := modeLabel(mode)
	if m.RoleType != "" {
		label += " · " + miniRoleName(m.RoleType)
	}
	if mode == "sport" && m.Rank != "" {
		label += " · 当场 " + m.Rank
	}
	return fmt.Sprintf("%s  %s\n%s · %s  %s  %s\n伤害 %s  治疗 %s  抵挡 %s", label, matchDate(m.Begin), dash(m.Map), dash(m.Hero), matchScore(m), matchDuration(m.Duration), fmtInt(m.Damage), fmtInt(m.Heal), fmtInt(m.Resist))
}

func (u *nativeUI) drawMiniRow(w, y, h int, m dashen.Match, p float64, busy bool) {
	var open func()
	if m.ID != "" && !busy {
		open = func() { u.openMiniMatch(m.ID) }
	}
	hot := u.hit("miniMatch-"+m.ID, miniMatchHint(m, u.recentMode), 8, y, w-16, h, open)
	bg := u.c.surface
	if hot && open != nil {
		bg = u.c.tint
		u.box(8, y, w-16, h, 6, bg)
	}
	// Ease the text into the new row, leaving the hit region stationary.
	if h >= 42 {
		line := y + h/2 + 1
		u.text(41, line, 84, 18, 11, u.c.muted, matchDate(m.Begin))
		u.text(129, line, 80, 18, 11, u.c.muted, "伤害 "+fmtInt(m.Damage))
		if w >= 400 {
			u.text(216, line, w-316, 18, 11, u.c.muted, "抵挡 "+fmtInt(m.Resist))
		}
		u.right(w-96, line, 73, 18, 11, u.c.muted, "治疗 "+fmtInt(m.Heal))
		y += (h - 42) / 2
		h = 22
	}
	offset := int(math.Round((1 - p) * float64(min(4, (h-18)/2))))
	y += offset
	fade := func(fg colorRef) colorRef { return mixMiniColor(bg, fg, 0.35+0.65*p) }
	pill, ink := u.c.soft, u.c.muted
	switch m.Result {
	case "胜":
		pill, ink = u.c.goodBg, u.c.good
	case "负":
		pill, ink = u.c.badBg, u.c.bad
	case "平":
		pill, ink = u.c.tint, u.c.accent
	}
	u.box(13, y+(h-18)/2, 22, 18, 5, pill)
	u.center(13, y, 22, h, -12, fade(ink), dash(m.Result))
	heroW := min(94, (w-40)/5)
	u.text(41, y, heroW-2, h, -13, fade(u.c.ink), dash(m.Hero))
	remaining := w - 41 - heroW - 114
	scoreW := min(65, max(38, remaining/3))
	u.text(41+heroW, y, remaining-scoreW, h, 12, fade(u.c.muted), dash(m.Map))
	u.center(w-114-scoreW, y, scoreW, h, 12, fade(u.c.muted), matchScore(m))
	kda := kdaText(m.Stats)
	if len([]rune(kda)) > 12 {
		kda = strings.ReplaceAll(kda, " ", "")
	}
	u.right(w-114, y, 91, h, 13, fade(u.c.ink), kda)
	if open != nil {
		u.center(w-23, y, 14, h, 14, fade(u.c.muted), "›")
	}
}

func (u *nativeUI) miniSummary() string {
	rows := u.miniMatches()
	if u.profile == nil || len(rows) == 0 || u.profileBusy || u.listBusy || u.miniSearching {
		return ""
	}
	sum := summarize(rows)
	scope := miniRoleName(u.miniRole)
	if u.miniRole == "" {
		scope = "全部位置"
	}
	parts := []string{u.profile.Player.Name + " · " + modeLabel(u.mode) + " · " + scope}
	if u.mode == "sport" {
		var ranks []string
		for i, key := range roleKeys {
			if u.miniRole != "" && u.miniRole != key {
				continue
			}
			rank, _ := u.miniRoleText(i)
			ranks = append(ranks, roleNames[i]+" "+rank)
		}
		parts = append(parts, strings.Join(ranks, " / "))
	}
	parts = append(parts, fmt.Sprintf("近%d场  胜率 %s  KDA %s", len(rows), sum.winRate, sum.kda))
	for _, m := range rows {
		parts = append(parts, fmt.Sprintf("%s  %s · %s  %s  击/助/死 %s", dash(m.Result), dash(m.Hero), dash(m.Map), matchScore(m), kdaText(m.Stats)))
	}
	return strings.Join(parts, "\r\n")
}

func (u *nativeUI) drawMiniTools(w, h int) {
	y := h - 28
	message, retry := u.reportError, u.retry
	if u.miniMoreError != "" {
		message, retry = u.miniMoreError, u.fillMiniMatches
	}
	if message != "" && retry != nil {
		u.text(9, y, w-96, 28, 12, u.c.bad, message)
		u.hit("miniError", message, 8, y, w-96, 28, nil)
		u.button("retry", "重试", w-80, y+2, 56, 24, "danger", retry)
	} else {
		var own, copyRecent func()
		if u.signedIn {
			own = func() { u.loadPlayer(api.Input{Self: true}, false, false) }
		}
		if u.profile != nil && !u.listBusy && !u.profileBusy && !u.miniSearching && len(u.miniMatches()) > 0 {
			copyRecent = func() {
				if text := u.miniSummary(); text != "" && u.copyText(text) {
					u.toast("已复制近期战绩")
				} else {
					u.toast("未能复制近期战绩")
				}
			}
		}
		u.button("miniSelf", "本人", 4, y+2, 40, 24, "plain", own)
		u.button("miniCopy", "复制", 45, y+2, 40, 24, "plain", copyRecent)
		u.button("settings", "设置", 86, y+2, 40, 24, "plain", u.openSettings)
		u.text(w-197, y, 45, 28, 12, u.c.muted, "透明度")
		alpha := u.a.prefs.Opacity
		if u.alpha != 0 {
			alpha = u.alpha
		}
		u.hit("alpha", "小窗不透明度", w-151, y, 88, 28, func() {})
		dx := (alpha - 70) * 80 / 30
		u.box(w-147, y+12, 80, 4, 2, u.c.edge)
		u.box(w-147, y+12, dx, 4, 2, u.c.accent)
		u.box(w-153+dx, y+8, 12, 12, 6, u.c.accent)
		u.right(w-62, y, 40, 28, 12, u.c.muted, strconv.Itoa(alpha)+"%")
	}
	u.hit("resize", "调整小窗大小", w-20, h-24, 20, 24, func() {})
	for i := 0; i < 3; i++ {
		u.box(w-6-i*4, h-6, 2+i*4, 2, 0, u.c.muted)
		h -= 4
	}
}
