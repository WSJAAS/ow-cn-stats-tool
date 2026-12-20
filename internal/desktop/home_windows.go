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
		u.drawCandidates(26, 35, w-124)
	default:
		const top = 58
		narrow := w < 890
		hasLibrary := u.signedIn || len(u.lib.Favorites)+len(u.lib.History) > 0
		rail := 0
		if hasLibrary && !narrow && !u.a.prefs.Collapsed {
			rail = min(240, w/5)
		}
		u.railWidth = rail
		pad := min(24, max(12, (w-rail-640)/4))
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
			u.text(x, top, width-84, 44, 14, u.c.bad, message)
			u.hit("statusError", message, x, top, width-84, 44, nil)
			u.button("retry", label, x+width-72, top+6, 72, 32, "soft", action)
			bodyTop += 44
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
		u.scrollbar(w-11, bodyTop+2, h-bodyTop-4, total, u.scroll)
		if rail > 0 {
			u.drawRail(rail, top, h-top)
		}
		if !narrow || !hasLibrary {
			u.drawer = false
		}
		if u.drawer {
			u.hits = nil
			u.hit("scrim", "", 0, top, w, h-top, func() { u.drawer = false; u.redraw() })
			u.railWidth = 244
			u.drawRail(244, top, h-top)
		}
		u.box(0, 0, w, top, 0, u.c.surface)
		u.box(0, top-1, w, 1, 0, u.c.edge)
		u.hit("windowDrag", "", 0, 0, w, top-1, nil)
		offset := 0
		if len(u.stack) > 0 {
			u.playerBack(12)
			offset = 40
		}
		brand := offset + 18
		if hasLibrary {
			brand = offset + 53
			u.button("collapse", "☰", offset+12, 12, 34, 34, "plain", func() {
				if narrow {
					u.drawer = !u.drawer
					u.redraw()
					return
				}
				u.savePrefs(func(p *config.Settings) { p.Collapsed = !p.Collapsed }, nil)
			})
		}
		if offset == 0 || w >= 870 {
			u.logo(brand, 13, 32)
		}
		// The system theme label needs extra room after rounding a 13 DIP
		// font to 20 physical pixels at 150% display scaling.
		actionW, themeW := 56, 66
		start := max(brand+132, rail+pad)
		theme := map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}[u.a.prefs.Theme]
		if w < 870 {
			actionW, themeW, start = 46, 46, brand+46
			if offset != 0 {
				start = brand + 6
			}
			if u.a.prefs.Theme == "system" {
				theme = "系统"
			}
		} else {
			u.text(brand+40, 0, 92, top, -18, u.c.ink, productTitle)
		}
		actions := w - windowActionsWidth - 12 - 4*actionW - themeW - 40
		end := min(actions-10, start+630)
		hint := "战网名#编号"
		if end-start > 302 {
			hint = "战网名#编号，或本地昵称、备注"
		}

		u.edit("query", "", hint, start, 11, end-start-65, 36, false)
		searchStyle := "active"
		if u.signedIn || u.query != "" {
			searchStyle = "primary"
		}
		u.button("search", "查询", end-59, 11, 59, 36, searchStyle, func() { u.focusQuery() })
		button := func(i int, id, label string, active bool, fn func()) {
			style := "plain"
			if active {
				style = "active"
			}
			u.button(id, label, actions+i*actionW, 12, actionW, 34, style, fn)
		}
		button(0, "archives", "档案", false, u.openArchives)
		button(1, "mini", "小窗", false, func() { u.a.show(true) })
		pin := "置顶"
		if u.a.pin {
			pin = "已置顶"
		}
		button(2, "pin", pin, u.a.pin, func() { u.a.pin = !u.a.pin; u.a.applyTop(); u.redraw() })
		themeX := actions + 3*actionW
		u.button("theme", theme, themeX, 12, themeW, 34, "plain", u.cycleTheme)
		u.button("ai", "AI", themeX+themeW, 12, 40, 34, "plain", u.openAI)
		u.button("settings", "设置", themeX+themeW+40, 12, actionW, 34, "plain", u.openSettings)
		if u.profileBusy || u.listBusy || u.detailBusy {
			u.box(0, top-2, w, 2, 0, u.c.accent)
		}
		u.drawCandidates(start, 52, end-start)
	}
}
func (u *nativeUI) logo(x, y, size int) {
	user.NewProc("DrawIconEx").Call(u.dc, uintptr(u.px(x)), uintptr(u.px(y)), u.a.icon, uintptr(u.px(size)), uintptr(u.px(size)), 0, 0, 3)
}

func (u *nativeUI) drawRail(w, y, h int) {
	u.box(0, y, w, h, 0, u.c.surface)
	u.box(w-1, y, 1, h, 0, u.c.edge)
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
	if u.hit("account", name, 10, y+12, w-20, 62, func() { u.drawer = false; u.loadPlayer(api.Input{Self: true}, false, false) }) {
		u.box(10, y+12, w-20, 62, 9, u.c.tint)
	} else {
		u.box(10, y+12, w-20, 62, 9, u.c.soft)
	}
	u.box(20, y+25, 36, 36, 18, u.c.tint)
	u.center(20, y+25, 36, 36, -16, u.c.accent, string([]rune(name)[0]))
	u.text(66, y+20, w-84, 23, -14, u.c.ink, name)
	u.text(66, y+43, w-84, 20, 12, u.c.muted, sub)
	top := y + 86
	if u.a.backend.IndexIssue != "" {
		u.text(12, top, w-24, 28, 12, u.c.bad, "临时模式 · 记录仅本次有效")
		top += 30
	}
	bottom := y + h - 12
	done := u.clip(0, top, w, bottom-top)
	yy := top - u.railScroll
	for group, items := range [][]store.Player{u.lib.Favorites, u.lib.History} {
		label := []string{"收藏夹", "最近查询"}[group]
		u.text(18, yy, w-84, 32, -13, u.c.muted, fmt.Sprintf("%s   %d", label, len(items)))
		if group == 1 && len(items) > 0 {
			u.button("clearHistory", "清空", w-62, yy, 50, 30, "plain", func() { u.forget("") })
		}
		yy += 34
		if len(items) == 0 {
			u.text(18, yy, w-26, 28, 13, u.c.muted, []string{"点星标收藏常查的玩家", "还没有查询记录"}[group])
			yy += 36
		}
		for _, p := range items {
			rh := 38
			if p.Note != "" {
				rh = 54
			}
			width := w - 36
			if group == 1 {
				width -= 30
			}
			active := u.profile != nil && u.profile.Player.ID == p.ID
			if u.hit(fmt.Sprintf("player-%d-%s", group, p.ID), p.Name, 10, yy, width+14, rh, func() { u.drawer = false; u.loadPlayer(api.Input{ID: p.ID, Name: p.Name}, false, false) }) || active {
				u.box(10, yy, w-20, rh, 7, u.c.tint)
			}
			u.text(18, yy+4, width, 29, 14, u.c.ink, p.Name)
			if p.Note != "" {
				u.text(18, yy+29, width, 21, 12, u.c.muted, p.Note)
			}
			if group == 1 {
				u.button("forget-"+p.ID, "×", w-42, yy+(rh-26)/2, 26, 26, "plain", func() { u.forget(p.ID) })
			}
			yy += rh + 2
		}
		yy += 16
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
	width := min(w, 680)
	height := min(346, max(282, available-32))
	x += (w - width) / 2
	y += max(0, (available-height)/3)
	u.box(x, y, width, height, 16, u.c.surface)
	left := x + 32
	u.drawProductIcon(left, y+30, 56)
	u.text(left+72, y+30, width-140, 22, 13, u.c.muted, "守望先锋  /  国服战绩")
	title, body := "登录网易大神", "使用已绑定战网角色的大神账号，查看赛季段位、近期对局和双方记分板。"
	if u.signedIn {
		title, body = "查找玩家战绩", "输入战网名，或在上方搜索框粘贴含有玩家编号的聊天记录。"
	}
	if u.profileBusy {
		title = "正在读取战绩…"
	}
	u.text(left+72, y+52, width-140, 36, -24, u.c.ink, title)
	u.text(left, y+100, width-64, 28, 15, u.c.ink, body)
	if u.signedIn {
		u.button("focus", "查询玩家", left, y+144, 130, 38, "primary", func() { u.focus("query") })
	} else if supportsScan {
		u.button("login", "扫码登录", left, y+144, 126, 38, "primary", u.openScan)
		u.button("manual", "手动凭据", left+136, y+144, 112, 38, "soft", u.openManual)
	} else {
		u.button("manual", "手动登录", left, y+144, 126, 38, "primary", u.openManual)
	}
	u.box(left, y+202, width-64, 1, 0, u.c.edge)
	u.text(left, y+215, 94, 26, -13, u.c.muted, "按战网名")
	u.text(left+100, y+215, width-166, 26, 14, u.c.ink, "例如  示例玩家#1234，支持全角 ＃ 和多个名字")
	u.text(left, y+247, 94, 26, -13, u.c.muted, "查本机记录")
	u.text(left+100, y+247, width-166, 26, 14, u.c.ink, "输入昵称、数字 ID 或备注，找回同局玩家")
	if height >= 314 {
		u.text(left, y+height-48, width-64, 26, 13, u.c.muted, "战绩凭据由当前 Windows 用户加密保存。")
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
	u.drawAvatar(x, y, 46)
	u.text(x+58, y, w-406, 26, -20, u.c.ink, p.Name)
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
	u.text(x+58, y+26, w-406, 21, 13, u.c.muted, strings.Join(meta, "  ·  "))
	u.hit("profileName", p.Name+"\n"+strings.Join(meta, "  ·  "), x+58, y, w-406, 48, nil)
	if u.previewing {
		u.right(x+w-338, y+7, 338, 32, 13, u.c.muted, "本机记录")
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
		u.button("saveArchive", label, x+w-342, y+7, 80, 32, "active", save)
		u.button("favorite", fav, x+w-256, y+7, 78, 32, style, u.favorite)
		u.button("note", "备注", x+w-172, y+7, 52, 32, "soft", u.openNote)
		u.button("copy", "复制", x+w-114, y+7, 52, 32, "soft", u.copySummary)
		refreshLabel := "刷新"
		if u.profileBusy {
			refreshLabel = "读取中"
		}
		u.button("refresh", refreshLabel, x+w-56, y+7, 56, 32, "active", u.refresh)
	}
	y += 58
	if profile.Warning != "" {
		u.text(x, y, w, 30, 13, u.c.bad, profile.Warning)
		y += 34
	}
	height := 132
	if len(profile.Heroes) > 0 {
		height += 40
	}
	u.box(x, y, w, height, 12, u.c.surface)
	u.text(x+16, y, w-270, 38, -16, u.c.ink, "本赛季竞技")
	if profile.Games != "" {
		u.right(x+w-280, y, 264, 38, 14, u.c.muted, fmtInt(profile.Games)+" 场　胜率 "+fmtPct(profile.Win))
	}
	cw := (w - 32) / 3
	for i, r := range rolesOf(profile) {
		xx := x + 16 + i*cw
		if i > 0 {
			u.box(xx, y+42, 1, 69, 0, u.c.edge)
			xx += 12
		}
		u.roleIcon(i, xx, y+43)
		u.hit("role-"+roleKeys[i], roleNames[i], xx, y+40, 38, 40, nil)
		u.text(xx+43, y+36, cw-98, 28, -17, u.c.ink, r.Current)
		if rank := rankIndex(r.Current); rank >= 0 {
			rx := xx + cw - 54
			hot := u.hit("rankGallery-"+roleKeys[i], "段位一览 · "+r.Current, rx, y+37, 40, 40, func() { u.openGallery(r.Current) })
			if hot {
				u.box(rx, y+37, 40, 40, 8, u.c.tint)
			}
			u.rankArt(rank, rx+2, y+39, 36)
		}
		peak := "最高 " + dash(r.Peak)
		if r.Games != "" {
			peak += "  ·  " + fmtInt(r.Games) + " 场"
		}
		u.text(xx+43, y+62, cw-92, 21, 12, u.c.muted, peak)
		win := statNumber(r.Win)
		ink := u.c.accent
		if win >= 55 {
			ink = u.c.good
		} else if win <= 45 {
			ink = u.c.bad
		}
		u.text(xx+4, y+86, cw/2, 23, 13, ink, "胜率 "+fmtPct(r.Win))
		u.right(xx+cw/2, y+86, cw/2-20, 23, 13, u.c.ink, "KDA "+dash(r.KDA))
		if !math.IsNaN(win) {
			u.box(xx+4, y+114, cw-24, 3, 1, u.c.edge)
			u.box(xx+4, y+114, int(math.Round(float64(cw-24)*min(100, max(0, win))/100)), 3, 1, ink)
		}
	}
	if len(profile.Heroes) > 0 {
		u.text(x+16, y+124, 62, 42, 12, u.c.muted, "常用英雄")
		col := (w - 90) / len(profile.Heroes)
		for i, hero := range profile.Heroes {
			xx := x + 80 + i*col
			text := fmtInt(hero.Games) + " 场 · " + fmtPct(hero.Win)
			u.text(xx, y+124, col-4, 21, -13, u.c.ink, dash(hero.Name))
			u.text(xx, y+145, col-4, 19, 12, u.c.muted, text)
			u.hit("hero-"+strconv.Itoa(i), hero.Name+" · "+text, xx, y+124, col, 40, nil)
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
	s := p.Player.Name + " · 国服竞技\n" + strings.Join(ranks, "  /  ") + "\n胜率 " + fmtPct(p.Win) + " · " + fmtInt(p.Games) + " 场"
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
	u.box(x, y, w, height, 10, u.c.edge)
	u.box(x+1, y+1, w-2, height-2, 9, u.c.surface)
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
		if u.hit("candidate-"+strconv.Itoa(index), p.Name, x+5, yy, w-10, 38, func() { u.choose(p) }) || index == u.selected {
			u.box(x+5, yy, w-10, 38, 6, u.c.tint)
		}
		label := p.Name
		if p.Note != "" {
			label += "  ·  " + p.Note
		}
		u.text(x+12, yy, w-24, 38, 14, u.c.ink, label)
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
	u.popup(labels, func(i int) { p := players[i]; u.loadPlayer(api.Input{ID: p.ID, Name: p.Name}, false, false) })
}
