package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func (u *nativeUI) layout(w, h int) {
	u.maxScroll, u.railWidth = 0, 0
	switch {
	case u.panel == "scan":
		u.drawScan(w, h)
	case u.panel != "":
		u.drawPanel(w, h)
	case u.detail != nil && !u.mini:
		u.drawScore(w, h)
	case u.mini:
		u.drawMini(w, h)
		u.drawCandidates(32, 39, w-124)
	default:
		const top = 62
		narrow := w < 890
		rail := 0
		if !narrow && !u.a.prefs.Collapsed {
			rail = min(240, w/5)
		}
		u.railWidth = rail
		pad := min(24, max(12, (w-rail-640)/4))
		width := min(1160, w-rail-pad*2)
		x := rail + (w-rail-width)/2
		done := u.clip(rail, top, w-rail, h-top)
		y := top + 16 - u.scroll
		if u.reportError != "" || u.sessionNotice != "" {
			message, action := u.reportError, u.retry
			if message == "" {
				message, action = u.sessionNotice, u.openScan
			}
			u.box(x, y, width, 44, 8, u.c.badBg)
			u.text(x+14, y, width-100, 44, 14, u.c.bad, message)
			u.button("retry", "重试", x+width-76, y+6, 68, 32, "danger", action)
			y += 56
		}
		if u.profile != nil {
			y = u.drawProfile(x, y, width)
			y = u.drawMatches(x, y, width)
		} else {
			y = u.drawWelcome(x, y, width, h-top-32)
		}
		done()
		total := y + u.scroll + 16 - top
		u.maxScroll = max(0, total-h+top)
		if u.scroll > u.maxScroll {
			u.scroll = u.maxScroll
			u.redraw()
		}
		u.scrollbar(w-7, top+2, h-top-4, total, u.scroll)
		if rail > 0 {
			u.drawRail(rail, top, h-top)
		}
		if !narrow {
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
		u.button("collapse", "☰", 12, 14, 34, 34, "plain", func() {
			if narrow {
				u.drawer = !u.drawer
				u.redraw()
				return
			}
			p := u.a.prefs
			p.Collapsed = !p.Collapsed
			u.savePrefs(p, nil)
		})
		u.logo(53, 15, 32)
		u.text(93, 0, 100, top, -18, u.c.ink, productTitle)
		start := max(184, rail+pad)
		end := min(w-300, start+630)
		hint := "战网名#编号"
		if end-start > 302 {
			hint = "战网名#编号，或本地昵称、备注"
		}
		if end-start > 398 {
			hint += "    Ctrl+K"
		}
		u.edit("query", "", hint, start, 13, end-start-65, 36, false)
		u.button("search", "查询", end-59, 13, 59, 36, "primary", func() { u.lookup(true) })
		button := func(i int, id, label string, active bool, fn func()) {
			style := "plain"
			if active {
				style = "active"
			}
			u.button(id, label, w-282+i*68, 14, 64, 34, style, fn)
		}
		button(0, "mini", "小窗", false, func() { u.a.show(true) })
		pin := "置顶"
		if u.a.pin {
			pin = "已置顶"
		}
		button(1, "pin", pin, u.a.pin, func() { u.a.pin = !u.a.pin; u.a.applyTop(); u.redraw() })
		button(2, "theme", map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}[u.a.prefs.Theme], false, u.cycleTheme)
		button(3, "settings", "设置", false, u.openSettings)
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
	bottom := y + h - 58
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
			if u.hit(fmt.Sprintf("player-%d-%s", group, p.ID), p.Name, 10, yy, width+14, rh, func() { u.drawer = false; u.choose(p) }) || active {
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
	u.button("settingsBottom", "账号与设置", 12, bottom+8, w-24, 36, "soft", u.openSettings)
}

func (u *nativeUI) drawWelcome(x, y, w, available int) int {
	width := min(w, 880)
	x += (w - width) / 2
	w = width
	height := max(214, min(300, available*49/100))
	u.box(x, y, w, height, 15, u.c.surface)
	u.box(x+24, y+22, 130, 28, 14, u.c.tint)
	u.center(x+24, y+22, 130, 28, -13, u.c.accent, "守望先锋  ·  国服")
	title, body := "登录网易大神", "使用已绑定战网的大神账号，查看段位、近期对局和双方数据。"
	if u.signedIn {
		title, body = "查找玩家战绩", "输入完整战网名，查看赛季段位、常用英雄和近期对局。"
	}
	if u.profileBusy {
		title = "正在读取战绩…"
	}
	cy := y + height/2
	u.text(x+26, cy-36, w-150, 42, -28, u.c.ink, title)
	u.text(x+26, cy+6, w-180, 28, 14, u.c.muted, body)
	if u.signedIn {
		u.button("focus", "查询玩家", x+26, y+height-54, 118, 36, "primary", func() { u.focus("query") })
	} else if supportsScan {
		u.button("login", "扫码登录", x+26, y+height-54, 118, 36, "primary", u.openScan)
		u.button("manual", "手动凭据", x+154, y+height-54, 110, 36, "soft", u.openManual)
	} else {
		u.button("manual", "手动登录", x+26, y+height-54, 118, 36, "primary", u.openManual)
	}
	size := min(132, height/2)
	u.box(x+w-size-58, cy-size/2-14, size+28, size+28, (size+28)/2, u.c.tint)
	u.drawProductIcon(x+w-size-44, cy-size/2, size)
	y += height + 16
	for i, item := range [][3]string{{"按战网名查人", "粘贴含编号的聊天文本，支持全角 ＃。", "示例玩家#1234"}, {"找回同局玩家", "输入昵称、数字 ID 或备注。", "仅匹配本机见过的玩家"}} {
		cw := (w - 14) / 2
		xx := x + i*(cw+14)
		u.box(xx, y, cw, 123, 12, u.c.surface)
		u.text(xx+20, y+16, cw-40, 28, -16, u.c.ink, item[0])
		u.text(xx+20, y+47, cw-40, 26, 14, u.c.muted, item[1])
		u.text(xx+20, y+78, cw-40, 24, 13, u.c.accent, item[2])
	}
	u.center(x, y+139, w, 28, 13, u.c.muted, "战绩凭据由当前 Windows 用户加密保存")
	return y + 167
}

var roleNames = [3]string{"重装", "输出", "支援"}

func rolesOf(p *dashen.Profile) (out [3]dashen.Role) {
	for _, r := range p.Roles {
		for i, key := range []string{"tank", "dps", "healer"} {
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
	if n := len(u.stack); n > 0 {
		u.button("back", "‹  返回 "+u.stack[n-1].profile.Player.Name, x, y, 220, 32, "active", func() { u.restore(-1) })
		if n > 1 {
			u.button("jump", "跳转记录  ▾", x+230, y, 108, 32, "soft", func() {
				var names []string
				for _, page := range u.stack {
					names = append(names, page.profile.Player.Name)
				}
				u.popup(names, u.restore)
			})
		}
		y += 44
	}
	u.drawAvatar(x, y+4, 52)
	u.text(x+66, y, w-332, 30, -21, u.c.ink, p.Name)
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
	u.text(x+66, y+31, w-320, 23, 13, u.c.muted, strings.Join(meta, "  ·  "))
	u.hit("profileName", p.Name+"\n"+strings.Join(meta, "  ·  "), x+66, y, w-332, 54, nil)
	fav, style := "☆ 收藏", "soft"
	if p.Favorite {
		fav, style = "★ 已收藏", "active"
	}
	u.button("favorite", fav, x+w-256, y+12, 78, 32, style, u.favorite)
	u.button("note", "备注", x+w-172, y+12, 52, 32, "soft", u.openNote)
	u.button("copy", "复制", x+w-114, y+12, 52, 32, "soft", u.copySummary)
	u.button("refresh", "刷新", x+w-56, y+12, 56, 32, "active", u.refresh)
	y += 70
	if profile.Warning != "" {
		u.text(x, y, w, 30, 13, u.c.bad, profile.Warning)
		y += 34
	}
	u.box(x, y, w, 224, 12, u.c.surface)
	u.text(x+16, y, w-270, 45, -17, u.c.ink, "本赛季竞技")
	overall := "职责预选"
	if profile.Games != "" {
		overall = fmtInt(profile.Games) + " 场　胜率 " + fmtPct(profile.Win)
	}
	u.right(x+w-260, y, 244, 45, 14, u.c.muted, overall)
	cw := (w - 52) / 3
	roles := rolesOf(profile)
	main := -1
	best := 0.0
	for i, r := range roles {
		if g := statNumber(r.Games); g > best {
			best, main = g, i
		}
	}
	for i, r := range roles {
		xx := x + 16 + i*(cw+10)
		bg := u.c.soft
		if main == i {
			bg = u.c.tint
		}
		u.box(xx, y+45, cw, 118, 9, bg)
		u.text(xx+12, y+51, 70, 24, -14, u.c.accent, roleNames[i])
		if r.Games != "" {
			u.right(xx+70, y+51, cw-82, 24, 12, u.c.muted, fmtInt(r.Games)+" 场")
		}
		u.emblem(xx+9, y+73, r.Current)
		u.text(xx+53, y+69, cw-60, 27, -18, u.c.ink, r.Current)
		u.text(xx+53, y+95, cw-60, 20, 12, u.c.muted, "最高 "+dash(r.Peak))
		win := statNumber(r.Win)
		ink := u.c.accent
		if win >= 55 {
			ink = u.c.good
		} else if win <= 45 {
			ink = u.c.bad
		}
		u.text(xx+12, y+113, cw/2, 26, 13, ink, "胜率 "+fmtPct(r.Win))
		u.right(xx+cw/2, y+113, cw/2-12, 26, 13, u.c.ink, "KDA "+dash(r.KDA))
		if !math.IsNaN(win) {
			u.box(xx+12, y+146, cw-24, 4, 2, u.c.edge)
			u.box(xx+12, y+146, int(math.Round(float64(cw-24)*min(100, max(0, win))/100)), 4, 2, ink)
		}
	}
	u.text(x+16, y+170, 74, 48, 13, u.c.muted, "常用英雄")
	if len(profile.Heroes) == 0 {
		u.text(x+90, y+170, w-120, 48, 13, u.c.muted, "暂无英雄数据")
	}
	for i, hero := range profile.Heroes {
		col := (w - 102) / max(1, len(profile.Heroes))
		xx := x + 90 + i*col
		u.text(xx, y+171, col-6, 22, -13, u.c.ink, dash(hero.Name))
		text := fmtInt(hero.Games) + " 场 · " + fmtPct(hero.Win)
		u.text(xx, y+193, col-4, 22, 12, u.c.muted, text)
		u.hit("hero-"+strconv.Itoa(i), hero.Name+" · "+text, xx, y+170, col, 44, nil)
	}
	return y + 238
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
		user.NewProc("MessageBoxW").Call(u.a.hwnd, ptr(wide(s)), ptr(wide("战绩摘要")), 0)
	}
}

func (u *nativeUI) visibleCandidates() int { return min(8, max(1, (u.area.h-66)/38)) }
func (u *nativeUI) drawCandidates(x, y, w int) {
	if !u.results {
		return
	}
	u.hits = slicesForSearch(u.hits)
	count := min(len(u.candidates), u.visibleCandidates())
	u.firstCandidate = min(u.firstCandidate, len(u.candidates)-count)
	height := max(1, count)*38 + 10
	u.box(x, y, w, height, 10, u.c.edge)
	u.box(x+1, y+1, w-2, height-2, 9, u.c.surface)
	if count == 0 {
		u.center(x, y, w, height, 13, u.c.muted, "本机没有匹配的玩家")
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
func slicesForSearch(hits []target) []target {
	for _, t := range hits {
		if t.id == "search" {
			return []target{t}
		}
	}
	return nil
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
	u.popup(labels, func(i int) { u.choose(players[i]) })
}
