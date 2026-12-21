// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unsafe"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func (u *nativeUI) layout(w, h int) {
	u.maxScroll, u.railWidth = 0, 0
	switch {
	case u.panel == "patches":
		u.drawPatches(w, h)
	case u.panel == "gallery":
		u.drawGallery(w, h)
	case u.panel == "archives":
		u.drawArchives(w, h)
	case u.panel == "scan":
		u.drawScan(w, h)
	case u.panel != "":
		u.drawPanel(w, h)
	case u.detail != nil && !u.mini:
		u.drawScore(w, h)
	case u.mini:
		u.drawMini(w, h)
		u.drawCandidates(24, 34, w-120)
	default:
		const top = 58
		narrow := w < 890
		hasLibrary := u.signedIn || len(u.lib.Favorites)+len(u.lib.History) > 0
		rail := 0
		if hasLibrary && !narrow && !u.a.prefs.Collapsed {
			rail = min(232, w/5)
		}
		u.railWidth = rail
		pad := min(22, max(12, (w-rail-640)/4))
		width := min(1160, w-rail-pad*2)
		x := rail + (w-rail-width)/2
		// Keep failures and their original action visible even at the end of a list.
		bodyTop := top
		issue := u.a.backend.ArchiveIssue()
		if u.reportError != "" || u.sessionNotice != "" || issue != "" {
			message, action, label := u.reportError, u.retry, "重试"
			if message == "" {
				message, action, label = u.sessionNotice, u.openScan, "登录"
				if message == "" {
					message, action, label = issue, u.openArchives, "档案"
				}
			}
			u.box(rail, top, w-rail, 44, 0, u.c.badBg)
			u.hairline(rail, top, 3, 44, u.c.bad)
			u.hairline(rail, top+43, w-rail, 1, u.c.badEdge)
			u.text(x, top, width-84, 44, 13, u.c.bad, message)
			u.hit("statusError", message, x, top, width-84, 44, nil)
			u.button("retry", label, x+width-72, top+7, 72, 30, "danger", action)
			bodyTop += 44
		}
		if u.updates.showBanner() {
			u.drawUpdateBanner(x, bodyTop, width)
			bodyTop += 46
		}
		done := u.clip(rail, bodyTop, w-rail, h-bodyTop)
		y := bodyTop + 12 - u.scroll
		if u.profile != nil {
			y = u.drawProfile(x, y, width)
			y = u.drawMatches(x, y, width)
		} else {
			y = u.drawWelcome(x, y, width, h-bodyTop-24)
		}
		done()
		total := y + u.scroll + 8 - bodyTop
		u.maxScroll = max(0, total-h+bodyTop)
		if u.scroll > u.maxScroll {
			u.scroll = u.maxScroll
			u.redraw()
		}
		u.scrollbar(w-10, bodyTop+4, h-bodyTop-8, total, u.scroll)
		if rail > 0 {
			u.drawRail(rail, top, h-top)
		}
		if !narrow || !hasLibrary {
			u.drawer = false
		}
		if u.drawer {
			u.hits = nil
			if u.useD2D() {
				u.d2d.fillRect(0, float32(top), float32(w), float32(h-top), rgb(0x04070d), 0.5)
			}
			u.hit("scrim", "", 0, top, w, h-top, func() { u.drawer = false; u.redraw() })
			u.railWidth = 244
			u.drawRail(244, top, h-top)
		}
		// Integrated frameless tactical chrome bar.
		u.box(0, 0, w, top, 0, u.c.chrome)
		if u.useD2D() {
			glow := float32(0.45)
			if u.c.dark {
				glow = 0.65
			}
			u.d2d.drawTopGlow(12, 0, float32(w-24), 1.5, u.c.accent, u.c.cyan, glow)
		}
		u.hairline(0, top-1, w, 1, u.c.edge)
		u.hit("windowDrag", "", 0, 0, w, top-1, nil)
		offset := 0
		if len(u.stack) > 0 {
			u.playerBack(12)
			offset = 40
		}
		brand := offset + 16
		if hasLibrary {
			brand = offset + 50
			u.iconButton("collapse", "menu", "展开或收起侧栏", offset+10, 13, 32, 32, "plain", 15, func() {
				if narrow {
					u.drawer = !u.drawer
					u.redraw()
					return
				}
				u.savePrefs(func(p *config.Settings) { p.Collapsed = !p.Collapsed }, nil)
			})
		}
		actionW, themeW := 56, 66
		start := max(brand+126, rail+pad)
		theme := map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}[u.a.prefs.Theme]
		if w < 870 {
			actionW, themeW, start = 44, 44, brand+44
			if u.a.prefs.Theme == "system" {
				theme = "系统"
			}
		} else {
			u.text(brand+38, 0, 88, top, -17, u.c.ink, productTitle)
		}
		actions := w - windowActionsWidth - 10 - 5*actionW - themeW - 40
		if actions-start < 138 {
			// Keep the input and its clear control usable on narrow screens
			// even with both the history back button and the sidebar menu.
			start = brand + 2
		} else {
			u.logo(brand, 14, 30)
		}
		end := min(actions-10, start+620)
		hint := "战网名#编号"
		if end-start > 316 {
			hint = "战网名#编号，或本地昵称、备注"
		}

		searchW := 58
		if end-start < 188 {
			searchW = 32
		}
		u.edit("query", "", hint, start, 12, end-start-searchW-6, 34, false)
		searchStyle := "active"
		if u.signedIn || u.query != "" {
			searchStyle = "primary"
		}
		if searchW == 32 {
			u.iconButton("search", "search", "查询玩家", end-searchW, 12, searchW, 34, "active", 15, u.focusQuery)
		} else {
			u.button("search", "查询", end-searchW, 12, searchW, 34, searchStyle, u.focusQuery)
		}
		button := func(i int, id, label string, active bool, fn func()) {
			style := "plain"
			if active {
				style = "active"
			}
			u.button(id, label, actions+i*actionW, 13, actionW, 32, style, fn)
		}
		button(0, "archives", "档案", false, u.openArchives)
		button(1, "patches", "补丁", false, u.openPatches)
		button(2, "mini", "小窗", false, func() { u.a.show(true) })
		pin := "置顶"
		if u.a.pin {
			pin = "已置顶"
		}
		button(3, "pin", pin, u.a.pin, func() { u.a.pin = !u.a.pin; u.a.applyTop(); u.redraw() })
		themeX := actions + 4*actionW
		u.button("theme", theme, themeX, 13, themeW, 32, "plain", u.cycleTheme)
		u.button("ai", "AI", themeX+themeW, 13, 40, 32, "plain", u.openAI)
		u.button("settings", "设置", themeX+themeW+40, 13, actionW, 32, "plain", u.openSettings)
		if u.profileBusy || u.listBusy || u.detailBusy {
			if u.useD2D() {
				u.d2d.fillRoundRectLinear(0, float32(top-2), float32(w), 2, 0, true, []d2dGradientStop{
					{0, d2dColor(u.c.accent, 0.95)},
					{0.5, d2dColor(u.c.cyan, 1)},
					{1, d2dColor(u.c.accent, 0.95)},
				})
			} else {
				u.box(0, top-2, w, 2, 0, u.c.accent)
			}
		}
		u.drawCandidates(start, 52, end-start)
	}
}

func (u *nativeUI) logo(x, y, size int) {
	u.drawProductIcon(x, y, size)
}

func (u *nativeUI) drawRail(w, y, h int) {
	u.box(0, y, w, h, 0, u.c.chrome)
	u.hairline(w-1, y, 1, h, u.c.edge)
	u.hit("rail", "", 0, y, w, h, nil)
	name, sub := "登录网易大神", "扫码或手动凭据"
	if !supportsScan {
		sub = "使用手动凭据"
	}
	if u.signedIn {
		name, sub = u.account, "我的战绩"
		if name == "" {
			name = "我的战网"
		}
	}
	hotAcc := u.hit("account", name, 10, y+12, w-20, 60, func() { u.drawer = false; u.loadPlayer(api.Input{Self: true}, false, false) })
	accFill, accBorder := u.c.soft, u.c.edge
	if hotAcc {
		accFill, accBorder = u.c.tint, u.c.accentRing
	}
	u.borderBox(10, y+12, w-20, 60, 8, accFill, accBorder)
	if u.useD2D() {
		u.d2d.fillEllipse(37, float32(y+42), 17, 17, u.c.tint, 1)
		u.d2d.strokeCircle(37, float32(y+42), 17, 1.25, u.c.accent, 0.72)
		if u.signedIn {
			u.d2d.fillEllipse(49, float32(y+54), 4.5, 4.5, u.c.chrome, 1)
			u.d2d.fillEllipse(49, float32(y+54), 3.0, 3.0, u.c.good, 1)
		}
	} else {
		u.box(20, y+25, 34, 34, 17, u.c.tint)
	}
	u.center(20, y+25, 34, 34, -15, u.c.accent, string([]rune(name)[0]))
	u.text(62, y+20, w-80, 22, -14, u.c.ink, name)
	u.text(62, y+42, w-80, 19, 12, u.c.muted, sub)

	top := y + 84
	if u.a.backend.IndexIssue != "" {
		u.pill(10, top, w-20, 26, 6, u.c.badBg, u.c.badEdge, u.c.bad, 11, false, "临时模式 · 仅本次有效")
		top += 32
	}
	bottom := y + h - 10
	done := u.clip(0, top, w, bottom-top)
	yy := top - u.railScroll
	for group, items := range [][]store.Player{u.lib.Favorites, u.lib.History} {
		label := []string{"收藏夹", "最近查询"}[group]
		u.text(14, yy, w-96, 30, -12, u.c.muted, label)
		u.pill(74, yy+6, 26, 18, 9, u.c.soft, u.c.edge, u.c.muted, 11, true, strconv.Itoa(len(items)))
		if group == 1 && len(items) > 0 {
			u.button("clearHistory", "清空", w-58, yy+2, 46, 26, "plain", func() { u.forget("") })
		}
		yy += 32
		if len(items) == 0 {
			u.text(14, yy, w-24, 28, 12, u.c.muted, []string{"点星标收藏常查的玩家", "还没有查询记录"}[group])
			yy += 34
		}
		for _, p := range items {
			rh := 38
			if p.Note != "" {
				rh = 52
			}
			width := w - 38
			if group == 1 {
				width -= 26
			}
			active := u.profile != nil && u.profile.Player.ID == p.ID
			hot := u.hit(fmt.Sprintf("player-%d-%s", group, p.ID), p.Name, 10, yy, width+18, rh, func() { u.drawer = false; u.loadPlayer(api.Input{ID: p.ID, Name: p.Name}, false, false) })
			if active {
				u.borderBox(10, yy, w-20, rh, 7, u.c.tint, u.c.accentRing)
				u.box(10, yy+7, 3, rh-14, 2, u.c.accent)
			} else if hot {
				u.borderBox(10, yy, w-20, rh, 7, u.c.soft, u.c.edge)
			}
			if u.useD2D() {
				dotCol := u.c.edgeStrong
				if group == 0 {
					dotCol = u.c.gold
				} else if active {
					dotCol = u.c.accent
				}
				u.d2d.fillEllipse(21, float32(yy+18), 2.5, 2.5, dotCol, 1)
			}
			nameCol := u.c.ink
			if active {
				nameCol = u.c.accent
			}
			u.text(29, yy+4, width-10, 26, 13, nameCol, p.Name)
			if p.Note != "" {
				u.text(29, yy+28, width-10, 19, 11, u.c.muted, p.Note)
			}
			if group == 1 {
				u.iconButton("forget-"+p.ID, "close", "移除记录", w-38, yy+(rh-24)/2, 24, 24, "plain", 10, func() { u.forget(p.ID) })
			}
			yy += rh + 3
		}
		yy += 14
	}
	done()
	u.railMax = max(0, yy+u.railScroll-bottom)
	if u.railScroll > u.railMax {
		u.railScroll = u.railMax
		u.redraw()
	}
	u.scrollbar(w-6, top, bottom-top, u.railMax+bottom-top, u.railScroll)
}

func (u *nativeUI) drawWelcome(x, y, w, available int) int {
	// Focus the empty state on the next action. The search field remains
	// available so a pre-login search can continue after authentication.
	width := min(w, 690)
	height := min(352, max(286, available-32))
	x += (w - width) / 2
	y += max(0, (available-height)/3)
	u.elevatedCard(x, y, width, height, 12, true)
	left := x + 32
	if u.useD2D() {
		u.rankGlow(x+4, y+4, width-8, 126, 10, u.c.accent, float32(left+28), float32(y+58), 160, 88, 0.14)
	}
	u.drawProductIcon(left, y+30, 56)
	u.monoText(left+72, y+28, width-140, 20, -12, u.c.cyan, "OVERWATCH CN  //  国服战绩")
	title, body := "登录网易大神", "使用已绑定战网角色的大神账号，查看赛季段位、近期对局和双方记分板。"
	if u.signedIn {
		title, body = "查找玩家战绩", "输入战网名，或在上方搜索框粘贴含有玩家编号的聊天记录。"
	}
	if u.profileBusy {
		title = "正在读取战绩…"
	}
	u.text(left+72, y+50, width-140, 36, -24, u.c.ink, title)
	u.text(left, y+100, width-64, 28, 14, u.c.sub, body)
	if u.signedIn {
		u.button("focus", "查询玩家", left, y+144, 130, 38, "primary", func() { u.focus("query") })
	} else if supportsScan {
		u.button("login", "扫码登录", left, y+144, 128, 38, "primary", u.openScan)
		u.button("manual", "手动凭据", left+138, y+144, 114, 38, "soft", u.openManual)
	} else {
		u.button("manual", "手动登录", left, y+144, 128, 38, "primary", u.openManual)
	}
	u.hairline(left, y+202, width-64, 1, u.c.divider)
	u.pill(left, y+218, 84, 22, 5, u.c.tint, u.c.accentRing, u.c.accent, -11, false, "按战网名")
	u.text(left+96, y+216, width-164, 26, 13, u.c.ink, "例如 示例玩家#1234，支持全角 ＃ 与聊天文本直贴")
	u.pill(left, y+250, 84, 22, 5, u.c.cyanBg, u.c.cyan, u.c.cyan, -11, false, "本机索引")
	u.text(left+96, y+248, width-164, 26, 13, u.c.ink, "输入昵称、数字 ID 或备注，快速找回同局玩家")
	if height >= 316 {
		u.text(left, y+height-44, width-64, 24, 12, u.c.muted, "战绩凭据由当前 Windows 用户 DPAPI 加密保存在本机。")
	}
	return y + height
}

var roleKeys = [3]string{"tank", "dps", "healer"}
var roleNames = [3]string{"重装", "输出", "支援"}

func rolesOf(p *dashen.Profile) (out [3]dashen.Role) {
	for _, r := range p.Roles {
		for i, key := range roleKeys {
			if r.Key == key {
				out[i] = r
				break
			}
		}
	}
	for i := range out {
		if out[i].Current == "" {
			out[i].Current = "未定级"
			if p.Season != "" && out[i].Key == "" {
				out[i].Current = "暂无数据"
			}
		}
	}
	return out
}

func (u *nativeUI) drawProfile(x, y, w int) int {
	profile := u.profile
	p := profile.Player
	if len(u.stack) > 1 {
		u.button("jump", "跳转记录 ▾", x, y, 108, 32, "soft", func() {
			var names []string
			for _, page := range u.stack {
				names = append(names, page.profile.Player.Name)
			}
			u.popup(names, u.restore)
		})
		y += 42
	}
	// Player identity strip (54px tall).
	u.drawAvatar(x, y+4, 44)
	u.text(x+56, y+2, w-406, 26, -20, u.c.ink, p.Name)
	meta := []string{}
	if p.Note != "" {
		meta = append(meta, p.Note)
	}
	if profile.Title != "" {
		meta = append(meta, profile.Title)
	}
	if profile.Level != "" {
		meta = append(meta, "等级 "+profile.Level)
	}
	if profile.Hours != "" {
		meta = append(meta, profile.Hours+" 小时")
	}
	u.text(x+56, y+28, w-406, 20, 12, u.c.muted, strings.Join(meta, " · "))
	u.hit("profileName", p.Name+"\n"+strings.Join(meta, " · "), x+56, y+2, w-406, 46, nil)
	if u.previewing {
		u.pill(x+w-88, y+11, 88, 28, 6, u.c.soft, u.c.edge, u.c.muted, 12, false, "本机记录")
	} else {
		fav, style := "☆ 收藏", "soft"
		if p.Favorite {
			fav, style = "★ 已收藏", "active"
		}
		label := "存入档案"
		var save func()
		if u.savingArchive {
			label = "保存中…"
		} else if !u.listBusy && !u.profileBusy {
			save = u.saveCurrentArchive
		}
		u.button("saveArchive", label, x+w-344, y+10, 80, 30, "active", save)
		u.button("favorite", fav, x+w-258, y+10, 78, 30, style, u.favorite)
		u.button("note", "备注", x+w-174, y+10, 52, 30, "soft", u.openNote)
		u.button("copy", "复制", x+w-116, y+10, 52, 30, "soft", u.copySummary)
		refreshLabel := "刷新"
		if u.profileBusy {
			refreshLabel = "读取中"
		}
		u.button("refresh", refreshLabel, x+w-58, y+10, 58, 30, "primary", u.refresh)
	}
	y += 54
	if profile.Warning != "" {
		u.text(x, y, w, 28, 12, u.c.bad, profile.Warning)
		y += 30
	}

	// Tactical Competitive Overview Card (fits within 174px with heroes so >=5 match rows remain visible).
	height := 126
	if len(profile.Heroes) > 0 {
		height += 48
	}
	u.card(x, y, w, height, 10, true)

	// Header strip with tactical tick + anti-aliased Win-rate Donut Ring.
	u.box(x+14, y+12, 3, 14, 2, u.c.accent)
	var selectSeason func()
	if !u.previewing {
		selectSeason = u.openSeasons
	}
	u.button("season", dashen.SeasonLabel(profile.Season)+"  ▾", x+24, y+5, 94, 28, "active", selectSeason)
	subtitle := "竞技概览"
	if u.targetSeason() != profile.Season {
		subtitle = "正在读取 " + dashen.SeasonLabel(u.targetSeason()) + "…"
	} else if profile.Season != "" && profile.Games == "" && len(profile.Roles) == 0 {
		subtitle = "暂无该赛季的竞技统计"
	}
	u.text(x+128, y+4, w-326, 30, -14, u.c.ink, subtitle)
	if profile.Games != "" || profile.Win != "" {
		winVal := statNumber(profile.Win)
		ringCol := u.c.accent
		if !math.IsNaN(winVal) {
			if winVal >= 55 {
				ringCol = u.c.good
			} else if winVal <= 45 {
				ringCol = u.c.bad
			}
			u.arcRing(float32(x+w-170), float32(y+19), 11.0, 2.8, winVal/100.0, ringCol)
		}
		u.monoText(x+w-153, y+6, 48, 26, -13, ringCol, fmtPct(profile.Win))
		u.text(x+w-105, y+6, 28, 26, 11, u.c.muted, "胜率")
		if profile.Games != "" {
			u.monoRight(x+w-78, y+6, 64, 26, 12, u.c.muted, "· "+fmtInt(profile.Games)+" 场")
		}
	}

	// Three role rank sub-cards with tier radial glow + winrate bars.
	gap := 10
	innerW := w - 28
	cardW := (innerW - 2*gap) / 3
	for i, r := range rolesOf(profile) {
		cx := x + 14 + i*(cardW+gap)
		cy := y + 38
		ch := 78
		rank := rankIndex(r.Current)
		u.borderBox(cx, cy, cardW, ch, 8, u.c.soft, u.c.edge)
		if rank >= 0 {
			if tierCol, ok := tiers[rankNames[rank]]; ok {
				strength := float32(0.16)
				if u.c.dark {
					strength = 0.24
				}
				u.rankGlow(cx+1, cy+1, cardW-2, ch-2, 7, tierCol, float32(cx+cardW-30), float32(cy+26), 62, 46, strength)
			}
		}
		u.drawIconAsset(roleKeys[i], cx+10, cy+10, 28, u.c.ink)
		u.hit("role-"+roleKeys[i], roleNames[i], cx+8, cy+8, 32, 32, nil)
		u.text(cx+44, cy+6, cardW-96, 23, -15, u.c.ink, r.Current)
		if rank >= 0 {
			rx := cx + cardW - 46
			hot := u.hit("rankGallery-"+roleKeys[i], "段位一览 · "+r.Current, rx, cy+5, 38, 38, func() { u.openGallery(r.Current) })
			if hot {
				u.borderBox(rx, cy+5, 38, 38, 7, u.c.tint, u.c.accentRing)
			}
			u.rankArt(rank, rx+2, cy+7, 34)
		}
		peak := "最高 " + dash(r.Peak)
		if r.Games != "" {
			peak += " · " + fmtInt(r.Games) + " 场"
		}
		u.text(cx+44, cy+28, cardW-94, 18, 11, u.c.muted, peak)
		win := statNumber(r.Win)
		ink := u.c.cyan
		if win >= 55 {
			ink = u.c.good
		} else if win <= 45 {
			ink = u.c.bad
		}
		u.monoText(cx+10, cy+49, cardW/2, 18, 12, ink, "胜率 "+fmtPct(r.Win))
		u.monoRight(cx+cardW/2, cy+49, cardW/2-10, 18, 12, u.c.sub, "KDA "+dash(r.KDA))
		if !math.IsNaN(win) {
			u.progressBar(cx+10, cy+69, cardW-20, 4, win/100.0, ink, 0)
		} else {
			u.progressBar(cx+10, cy+69, cardW-20, 4, 0, ink, 0)
		}
	}

	// Top Heroes Usage Strip with smooth proportion bars.
	if len(profile.Heroes) > 0 {
		hy := y + 123
		u.hairline(x+14, hy, w-28, 1, u.c.divider)
		u.text(x+14, hy+4, 58, 42, -12, u.c.muted, "常用英雄")
		maxGames := 0.0
		for _, hero := range profile.Heroes {
			if g := statNumber(hero.Games); !math.IsNaN(g) && g > maxGames {
				maxGames = g
			}
		}
		n := len(profile.Heroes)
		avail := w - 92
		colGap := 12
		colW := (avail - colGap*(n-1)) / n
		for i, hero := range profile.Heroes {
			hx := x + 78 + i*(colW+colGap)
			metaTxt := fmtInt(hero.Games) + "场 · " + fmtPct(hero.Win)
			u.text(hx, hy+7, colW-40, 20, -13, u.c.ink, dash(hero.Name))
			u.monoRight(hx+colW-46, hy+7, 46, 20, 11, u.c.muted, fmtInt(hero.Games)+"场")
			ratio := 0.0
			if g := statNumber(hero.Games); !math.IsNaN(g) && maxGames > 0 {
				ratio = g / maxGames
			}
			bar1, bar2 := u.c.accent, u.c.accentHover
			if i%2 == 1 {
				bar1, bar2 = u.c.cyan, u.c.cyan
			}
			u.progressBar(hx, hy+30, colW, 4, ratio, bar1, bar2)
			u.hit("hero-"+strconv.Itoa(i), hero.Name+" · "+metaTxt, hx, hy+4, colW, 40, nil)
		}
	}
	return y + height + 12
}

func (u *nativeUI) refresh() {
	if u.profile != nil {
		u.loadPlayer(api.Input{ID: u.profile.Player.ID}, false, true)
	}
}

func (u *nativeUI) copySummary() {
	p := u.profile
	if p == nil {
		return
	}
	var ranks []string
	for i, r := range rolesOf(p) {
		ranks = append(ranks, roleNames[i]+" "+r.Current)
	}
	s := p.Player.Name + " · 国服竞技 · " + dashen.SeasonLabel(p.Season) + "\n" + strings.Join(ranks, "  /  ") + "\n胜率 " + fmtPct(p.Win) + " · " + fmtInt(p.Games) + " 场"
	if u.copyText(s) {
		u.toast("已复制战绩摘要")
	} else {
		user.NewProc("MessageBoxW").Call(u.a.hwnd, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("战绩摘要"))), 0)
	}
}

func (u *nativeUI) visibleCandidates() int { return min(8, max(1, (u.area.h-66)/38)) }

func (u *nativeUI) drawCandidates(x, y, w int) {
	if !u.results {
		return
	}
	count := min(len(u.candidates), u.visibleCandidates())
	u.firstCandidate = min(u.firstCandidate, len(u.candidates)-count)
	height := max(1, count)*38 + 10
	u.hit("candidate-area", "", x, y, w, height, nil)
	u.elevatedCard(x, y, w, height, 9, false)
	if count == 0 {
		msg := "本机未找到，请输入战网名#编号"
		if w < 226 {
			msg = "未找到，请补全 #编号"
		}
		u.center(x, y, w, height, 13, u.c.muted, msg)
	}
	for i := 0; i < count; i++ {
		index := u.firstCandidate + i
		p := u.candidates[index]
		yy := y + 5 + i*38
		hot := u.hit("candidate-"+strconv.Itoa(index), p.Name, x+5, yy, w-10, 38, func() { u.choose(p) })
		if hot || index == u.selected {
			u.borderBox(x+5, yy, w-10, 38, 6, u.c.tint, u.c.accentRing)
		}
		label := p.Name
		if p.Note != "" {
			label += "  ·  " + p.Note
		}
		ink := u.c.ink
		if index == u.selected {
			ink = u.c.accent
		}
		u.text(x+12, yy, w-24, 38, 13, ink, label)
	}
	u.scrollbar(x+w-6, y+5, count*38, len(u.candidates)*38, u.firstCandidate*38)
}

func (u *nativeUI) quick() {
	var labels []string
	var players []store.Player
	for i, list := range [][]store.Player{u.lib.Favorites, u.lib.History} {
		for _, p := range list {
			if i > 0 && p.Favorite {
				continue
			}
			labels = append(labels, []string{"★  ", "最近  "}[i]+p.Name+"  "+p.Note)
			players = append(players, p)
		}
	}
	if len(labels) == 0 {
		u.toast("还没有收藏或查询记录")
		return
	}
	u.popup(labels, func(i int) { u.loadPlayer(api.Input{ID: players[i].ID, Name: players[i].Name}, false, false) })
}
