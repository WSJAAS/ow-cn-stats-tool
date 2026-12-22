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

func miniAlphaTrack(w int) (x, width int) {
	width = min(72, max(54, w/5))
	x = w - 22 - 34 - width
	return x, width
}

// Keep the controls and their hit rectangles fixed while the data changes.
// Minimalist chrome keeps the visual center firmly on rank cards and recent matches.
func (u *nativeUI) drawMini(w, h int) {
	const headH = 34
	u.box(0, 0, w, headH, 0, u.c.chrome)
	if u.useD2D() {
		glow := float32(0.5)
		if u.c.dark {
			glow = 0.72
		}
		u.d2d.drawTopGlow(10, 0, float32(w-20), 1.4, u.c.accent, u.c.cyan, glow)
	}
	u.hairline(0, headH-1, w, 1, u.c.edge)

	// Minimalist drag grip dots.
	u.hit("drag", "拖动小窗", 0, 0, 22, headH, func() {})
	gripCol := u.c.muted
	if u.hover == "drag" {
		gripCol = u.c.ink
	}
	u.vectorIcon("grip", 4, 10, 14, gripCol)

	// Clean blank search box (no placeholder text) + minimalist right-hand vector icons.
	const btnSize, btnGap = 24, 3
	rightBlock := 5*btnSize + 4*btnGap + 8
	searchW := max(72, w-24-rightBlock-6)
	u.edit("query", "", "", 22, 5, searchW, 24, false)

	rx := 22 + searchW + 5
	u.iconButton("search", "search", "查询玩家", rx, 5, btnSize, btnSize, "active", 13, u.focusQuery)
	rx += btnSize + btnGap
	u.iconButton("quick", "quick", "收藏与历史", rx, 5, btnSize, btnSize, "plain", 13, u.quick)
	rx += btnSize + btnGap
	u.iconButton("main", "expand", "展开主窗口", rx, 5, btnSize, btnSize, "plain", 13, func() { u.a.show(false) })
	rx += btnSize + btnGap
	u.iconButton("miniMin", "minimize", "最小化", rx, 5, btnSize, btnSize, "plain", 12, u.a.minimize)
	rx += btnSize + btnGap
	u.iconButton("miniClose", "close", "关闭并退出", rx, 5, btnSize, btnSize, "close", 12, u.a.requestClose)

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
		top += roleHeight + 4
		u.drawMiniRecent(w, top, h-28-top, matches, f)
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
	u.drawProductIcon(w/2-24, h/2-46, 48)
	u.button("login", label, w/2-58, h/2+14, 116, 32, "primary", action)
}

func (u *nativeUI) drawMiniPlayer(w, h int, f miniFrame) int {
	p := u.profile.Player
	const topY = 34
	height := 34
	if h >= 282 && p.Note != "" {
		height = 44
	}
	center := topY + height/2
	nameW := w - 230
	var selectSeason func()
	if !u.previewing {
		selectSeason = u.openSeasons
	}
	u.button("miniSeason", dashen.SeasonLabel(u.season())+" ▾", w-216, center-12, 66, 24, "active", selectSeason)
	nameH := height
	if p.Note != "" {
		nameH = height/2 + 2
		u.text(10, topY+nameH-2, nameW, height-nameH+2, 11, u.c.muted, p.Note)
	}
	u.text(10, topY, nameW, nameH, -14, u.c.ink, p.Name)
	u.hit("miniPlayer", strings.TrimSpace(p.Name+"\n"+p.Note), 8, topY, nameW+2, height, nil)

	if u.previewing {
		u.text(w-150, center-12, 54, 24, 11, u.c.muted, "本机记录")
	} else {
		starIcon, starHint, starStyle := "star", "收藏玩家", "plain"
		if p.Favorite {
			starIcon, starHint, starStyle = "starFill", "取消收藏", "active"
		}
		u.iconButton("favorite", starIcon, starHint, w-148, center-12, 24, 24, starStyle, 13, u.favorite)
		u.iconButton("refresh", "refresh", "刷新战绩", w-122, center-12, 24, 24, "plain", 13, u.refresh)
	}

	// Compact tactical mode pill switcher.
	sx, sy := w-94, center-12
	u.borderBox(sx, sy, 86, 24, 6, u.c.inputBg, u.c.edge)
	thumbX := sx + 2 + int(math.Round(f.slider*41))
	u.box(thumbX, sy+2, 41, 20, 5, u.c.accent)
	for i, mode := range []string{"sport", "leisure"} {
		xx := sx + 2 + i*41
		active := u.targetMode() == mode
		hot := u.hit("miniMode-"+mode, "", xx, sy, 41, 24, func() {
			if mode != u.targetMode() {
				u.loadMatches(mode, 1, false)
			}
		})
		ink, size := u.c.muted, 12
		if active {
			ink, size = rgb(0xffffff), -12
		} else if hot {
			ink = u.c.ink
		}
		u.center(xx, sy, 41, 24, size, ink, modeLabel(mode))
	}
	return topY + height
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
	value = sum.winRate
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
		hint += "\n点击" + action
		hot := u.hit("miniRole-"+key, hint, x, y, width, h, func() { u.selectMiniRole(key) })
		amount := f.highlight[i]
		if hot && !selected {
			amount = max(amount, 0.35)
		}
		bg := mixMiniColor(u.c.surface, u.c.tint, amount)
		edge := mixMiniColor(u.c.edge, u.c.accentRing, amount)
		u.borderBox(x, y, width, h, 7, bg, edge)
		tier := rankIndex(value)
		if tier >= 0 && u.targetMode() == "sport" {
			if tierCol, ok := tiers[rankNames[tier]]; ok {
				strength := float32(0.14)
				if u.c.dark {
					strength = 0.22
				}
				u.rankGlow(x+1, y+1, width-2, h-2, 6, tierCol, float32(x+44), float32(y+h/2), 36, float32(h)*0.75, strength)
			}
		}
		if amount > 0.02 {
			u.box(x+8, y+h-3, width-16, 2, 1, mixMiniColor(bg, u.c.accent, amount))
		}
		cy := y + h/2
		roleInk := u.c.ink
		if selected {
			roleInk = u.c.accent
		}
		if tier >= 0 && u.targetMode() == "sport" {
			u.drawRoleTinted(key, x+5, cy-13, 26, roleInk)
			u.rankArt(tier, x+32, cy-12, 24)
			u.center(x+56, cy-12, width-58, 24, -12, u.c.ink, strings.ReplaceAll(value, " ", ""))
		} else {
			u.drawRoleTinted(key, x+7, cy-14, 28, roleInk)
			u.monoCenter(x+37, cy-12, width-40, 24, -13, u.c.ink, value)
		}
	}
}

func (u *nativeUI) drawMiniRecent(w, y, h int, rows []dashen.Match, f miniFrame) {
	head := min(26, max(21, h-66))
	busy := u.listBusy || u.profileBusy
	label := "近期对局"
	if len(rows) > 0 {
		label = fmt.Sprintf("近 %d 场", len(rows))
	}
	if u.miniRole != "" {
		u.hit("miniAll", "清除位置筛选", 8, y, 86, head, func() { u.selectMiniRole("") })
		label += " ×"
	}
	if busy {
		label = "正在更新…"
	} else if u.miniSearching {
		label = "补读中…"
	}
	u.text(10, y, 92, head, -12, u.c.accent, label)
	if len(rows) > 0 {
		sum := summarize(rows)
		u.monoCenter(92, y, w-188, head, 11, u.c.sub, "胜率 "+sum.winRate+" · KDA "+sum.kda)
		u.right(w-102, y, 84, head, 11, u.c.muted, "击 / 助 / 死")
	}
	y, h = y+head, h-head
	rowH := (h - 6) / miniMatchCount
	u.card(6, y, w-12, h, 9, false)
	for i, m := range rows {
		u.drawMiniRow(w, y+4+i*rowH, rowH, m, f.reveal, busy || u.previewing)
	}
	if len(rows) == miniMatchCount {
		return
	}
	text := dashen.SeasonLabel(u.season()) + "暂无" + modeLabel(u.targetMode()) + "对局"
	switch {
	case busy || u.miniSearching:
		text = "正在读取" + modeLabel(u.targetMode()) + "对局…"
	case u.reportError != "" || u.miniMoreError != "":
		text = "暂时无法加载更多对局"
	case u.miniLimited:
		text = "已读对局中没有更多该位置的记录"
	case u.miniRole != "" && len(rows) == 0:
		text = "暂无该位置对局，再点选中图标返回全部"
	case len(rows) > 0:
		text = fmt.Sprintf("仅有 %d 场可用记录", len(rows))
	}
	u.center(12, y+len(rows)*rowH, w-24, h-len(rows)*rowH, 12, u.c.muted, text)
}

func miniMatchHint(m dashen.Match, mode string) string {
	label := modeLabel(mode) + " · " + dash(m.Result)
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
	bg := u.outcomeRow(8, y, w-16, h, m.Result, hot && open != nil)
	// Ease the text into the new row, leaving the hit region stationary.
	if h >= 42 {
		line := y + h/2 + 1
		u.monoText(42, line, 86, 17, 10, u.c.muted, matchDate(m.Begin))
		u.monoText(130, line, 80, 17, 10, u.c.muted, "伤 "+fmtInt(m.Damage))
		if w >= 400 {
			u.monoText(214, line, w-312, 17, 10, u.c.muted, "挡 "+fmtInt(m.Resist))
		}
		u.monoRight(w-98, line, 72, 17, 10, u.c.muted, "治 "+fmtInt(m.Heal))
		y += (h - 42) / 2
		h = 21
	}
	offset := int(math.Round((1 - p) * float64(min(4, max(0, (h-18)/2)))))
	y += offset
	fade := func(fg colorRef) colorRef { return mixMiniColor(bg, fg, 0.35+0.65*p) }
	u.drawRole(m.RoleType, 17, y+(h-19)/2-1, 19)
	heroW := min(92, (w-44)/5)
	u.text(42, y-1, heroW-2, h, -12, fade(u.c.ink), dash(m.Hero))
	remaining := w - 42 - heroW - 112
	scoreW := min(62, max(36, remaining/3))
	u.text(42+heroW, y-1, remaining-scoreW, h, 11, fade(u.c.muted), dash(m.Map))
	u.monoCenter(w-112-scoreW, y-1, scoreW, h, 11, fade(u.c.muted), matchScore(m))
	kda := kdaText(m.Stats)
	if len([]rune(kda)) > 11 {
		kda = strings.ReplaceAll(kda, " ", "")
	}
	u.monoRight(w-112, y-1, 86, h, -12, fade(u.c.ink), kda)
	if open != nil {
		u.vectorIcon("chevronRight", w-24, y+(h-11)/2-1, 11, fade(u.c.muted))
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
	parts := []string{u.profile.Player.Name + " · " + dashen.SeasonLabel(u.season()) + " · " + modeLabel(u.mode) + " · " + scope}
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
	const barH = 26
	y := h - barH
	u.box(0, y, w, barH, 0, u.c.chrome)
	u.hairline(0, y, w, 1, u.c.divider)

	message, retry := u.reportError, u.retry
	if u.miniMoreError != "" {
		message, retry = u.miniMoreError, u.fillMiniMatches
	}
	if message != "" && retry != nil {
		u.text(9, y, w-94, barH, 11, u.c.bad, message)
		u.hit("miniError", message, 8, y, w-94, barH, nil)
		u.button("retry", "重试", w-78, y+2, 52, 22, "danger", retry)
	} else {
		var own, copyRecent func()
		if u.signedIn {
			own = func() { u.loadPlayer(api.Input{Self: true}, false, false) }
		}
		if u.profile != nil && !u.previewing && !u.listBusy && !u.profileBusy && !u.miniSearching && len(u.miniMatches()) > 0 {
			copyRecent = func() {
				if text := u.miniSummary(); text != "" && u.copyText(text) {
					u.toast("已复制近期战绩")
				} else {
					u.toast("未能复制近期战绩")
				}
			}
		}
		// Minimalist icon-only quick controls (tooltips on hover).
		u.iconButton("miniSelf", "self", "本人战绩", 6, y+2, 24, 22, "plain", 13, own)
		u.iconButton("miniCopy", "copy", "复制近期战绩", 32, y+2, 24, 22, "plain", 13, copyRecent)
		u.iconButton("settings", "settings", "设置", 58, y+2, 24, 22, "plain", 13, u.openSettings)

		// Minimalist opacity icon + anti-aliased D2D slider (no verbose label text).
		alpha := u.a.prefs.Opacity
		if u.alpha != 0 {
			alpha = u.alpha
		}
		trackX, trackW := miniAlphaTrack(w)
		if u.updates.showBanner() {
			u.button("miniUpdate", "有新版", 88, y+2, 60, 22, "active", u.openUpdateDetails)
		}
		u.vectorIcon("opacity", trackX-18, y+7, 12, u.c.muted)
		hotAlpha := u.hit("alpha", fmt.Sprintf("小窗不透明度 %d%%", alpha), trackX-6, y, trackW+12, barH, func() {})
		dx := (alpha - 70) * trackW / 30
		u.progressBar(trackX, y+11, trackW, 4, float64(alpha-70)/30.0, u.c.accent, u.c.accentHover)
		if u.useD2D() {
			r := float32(5.0)
			if hotAlpha || u.down == "alpha" {
				r = 5.8
			}
			cx, cy := float32(trackX+dx), float32(y+13)
			u.d2d.fillEllipse(cx, cy, r+1.2, r+1.2, u.c.chrome, 1)
			u.d2d.fillEllipse(cx, cy, r, r, u.c.accent, 1)
		} else {
			u.box(trackX+dx-5, y+8, 10, 10, 5, u.c.accent)
		}
		pctCol := u.c.muted
		if u.down == "alpha" || hotAlpha {
			pctCol = u.c.accent
		}
		u.monoRight(trackX+trackW+4, y, 32, barH, 10, pctCol, strconv.Itoa(alpha)+"%")
	}

	// Minimalist bottom-right resize corner dots.
	u.hit("resize", "调整小窗大小", w-20, h-24, 20, 24, func() {})
	resizeCol := u.c.muted
	if u.hover == "resize" {
		resizeCol = u.c.accent
	}
	u.vectorIcon("resize", w-16, h-16, 12, resizeCol)
}
