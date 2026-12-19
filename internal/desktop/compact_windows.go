package desktop

import (
	"fmt"
	"strconv"
)

func (u *nativeUI) drawProductIcon(x, y, size int) {
	h := newIcon(u.a.instance, uintptr(u.px(size)))
	user.NewProc("DrawIconEx").Call(u.dc, uintptr(u.px(x)), uintptr(u.px(y)), h, uintptr(u.px(size)), uintptr(u.px(size)), 0, 0, 3)
}
func (u *nativeUI) drawMini(w, h int) {
	u.box(0, 0, w, 44, 0, u.c.surface)
	u.hit("drag", "拖动小窗", 0, 0, 32, 44, func() {})
	u.center(0, 0, 32, 44, -17, u.c.muted, "⠿")
	u.edit("query", "", "战网名#编号 / 本地昵称", 32, 7, w-158, 30, false)
	u.button("search", "查", w-122, 7, 30, 30, "active", u.focusQuery)
	u.button("quick", "☆", w-90, 7, 26, 30, "plain", u.quick)
	u.button("main", "展开", w-64, 7, 38, 30, "plain", func() { u.a.show(false) })
	u.button("hide", "×", w-26, 7, 24, 30, "plain", u.a.hide)
	hint := "置顶小窗"
	y := 44 + (h-225)/2
	if u.profile == nil {
		label, action := "扫码登录", u.openScan
		if !supportsScan {
			label = "手动登录"
		}
		if u.signedIn {
			label, action = "查询玩家", func() { u.focus("query") }
		}
		u.drawProductIcon(w/2-26, y+18, 52)
		u.button("login", label, w/2-62, y+86, 124, 36, "primary", action)
	} else {
		p := u.profile.Player
		mode, next := modeLabel(u.mode), "leisure"
		if u.targetMode() == "leisure" {
			next = "sport"
		}
		if u.recentMode != "" {
			mode = modeLabel(u.recentMode)
		}
		u.text(12, y+4, w-148, 25, -15, u.c.ink, p.Name)
		u.text(12, y+27, w-148, 18, 12, u.c.muted, p.Note)
		labelMode := mode
		if u.listBusy {
			labelMode = modeLabel(u.targetMode()) + "…"
		}
		u.button("miniMode", labelMode, w-134, y+8, 48, 30, "active", func() { u.loadMatches(next, 1, false) })
		label := "☆"
		if p.Favorite {
			label = "★"
		}
		u.button("favorite", label, w-80, y+8, 28, 30, "soft", u.favorite)
		u.button("refresh", "刷新", w-48, y+8, 42, 30, "soft", u.refresh)
		for i, r := range rolesOf(u.profile) {
			cw := (w - 36) / 3
			x := 12 + i*(cw+6)
			u.box(x, y+51, cw, 54, 9, u.c.surface)
			u.center(x, y+55, cw, 20, 12, u.c.muted, roleNames[i])
			u.center(x, y+74, cw, 26, -15, u.c.ink, r.Current)
		}
		sum := summarize(u.recent)
		for i, m := range u.recent {
			u.resultPill(12+i*31, y+114, m.Result)
		}
		if len(u.recent) == 0 {
			u.text(12, y+114, 128, 28, 13, u.c.muted, "暂无对局")
		}
		u.right(167, y+114, w-179, 28, 12, u.c.ink, "胜率 "+sum.winRate+"   KDA "+sum.kda)
		hint = fmt.Sprintf("近 %d 场%s", len(u.recent), mode)
		if u.listBusy || u.profileBusy {
			hint = "正在更新…"
		}
	}
	if u.reportError != "" && u.retry != nil {
		u.box(0, h-36, w, 36, 0, u.c.badBg)
		u.text(10, h-36, w-98, 36, 13, u.c.bad, u.reportError)
		u.hit("miniError", u.reportError, 8, h-36, w-96, 36, nil)
		u.button("retry", "重试", w-84, h-32, 60, 28, "soft", u.retry)
		u.hit("resize", "调整小窗大小", w-20, h-24, 20, 24, func() {})
		return
	}
	u.text(12, h-32, w-224, 28, 12, u.c.muted, hint)
	u.text(w-197, h-32, 45, 28, 12, u.c.muted, "透明度")
	alpha := u.a.prefs.Opacity
	if u.alpha != 0 {
		alpha = u.alpha
	}
	u.hit("alpha", "小窗不透明度", w-151, h-32, 88, 28, func() {})
	dx := (alpha - 70) * 80 / 30
	u.box(w-147, h-19, 80, 4, 2, u.c.edge)
	u.box(w-147, h-19, dx, 4, 2, u.c.accent)
	u.box(w-153+dx, h-23, 12, 12, 6, u.c.accent)
	u.right(w-62, h-32, 40, 28, 12, u.c.muted, strconv.Itoa(alpha)+"%")
	u.hit("resize", "调整小窗大小", w-20, h-24, 20, 24, func() {})
	for i := 0; i < 3; i++ {
		u.box(w-6-i*4, h-6, 2+i*4, 2, 0, u.c.muted)
		h -= 4
	}
}

var scanMessages = map[string]string{
	"waiting":     "正在加载官网登录页…",
	"sign-in":     "等待官网显示登录码，请勿扫描下载码。",
	"qr-ready":    "用大神 App 扫描登录框内的二维码。",
	"qr-missing":  "未检测到登录码，请刷新或选择短信登录。",
	"qr-blocked":  "登录码被遮挡，请刷新或选择短信登录。",
	"qr-scanned":  "扫码已收到，请在手机上确认登录。",
	"qr-stalled":  "未收到确认，请刷新或使用短信登录。",
	"qr-rejected": "请按官网提示操作或刷新登录页。",
	"qr-expired":  "二维码已过期，请刷新后重新扫码。",
	"authorizing": "正在联系网易大神…",
	"choose":      "请选择已绑定的战网角色。",
	"approved":    "正在验证战绩权限…",
	"retry":       "获取角色失败，请确认官网已登录并重试。",
	"unbound":     "请先在网易大神 App 绑定战网角色。",
	"unavailable": "授权组件暂不可用，请切换手动凭据。",
}

func (u *nativeUI) drawScan(w, h int) {
	width, height := min(w-28, 940), min(h-28, 780)
	x, y := (w-width)/2, (h-height)/2
	u.box(x, y, width, height, 12, u.c.surface)
	title := "网易大神扫码登录"
	if u.loginTarget != nil {
		title = "登录后查询 " + u.loginTarget.Name
	}
	u.text(x+18, y, width-355, 56, -17, u.c.ink, title)
	u.right(x+width-348, y, 134, 56, 14, u.c.muted, "ds.163.com")
	u.button("manual", "手动凭据", x+width-188, y+12, 96, 32, "link", u.openManual)
	u.button("scanClose", "关闭", x+width-80, y+12, 66, 32, "soft", u.closePanels)
	y += height - 46
	message := scanMessages[u.scanStage]
	if u.notice != "" {
		message = u.notice
	}
	u.text(x+16, y, width-288, 46, 13, u.c.muted, message)
	if u.scanStage != "choose" && u.scanStage != "authorizing" && u.scanStage != "approved" {
		for i, act := range []string{"qr-refresh", "check-roles"} {
			u.button(act, []string{"刷新二维码", "已确认，读取角色"}[i], x+width-262+i*104, y+6, []int{96, 144}[i], 32, "soft", func() {
				if err := u.a.loginAction(act); err != nil {
					u.toast(err.Error())
				}
			})
		}
	}
}
