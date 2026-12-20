// SPDX-License-Identifier: GPL-3.0-only

package desktop

func (u *nativeUI) drawProductIcon(x, y, size int) {
	px := max(16, u.px(size))
	if u.useD2D() {
		entry, ok := u.d2d.logoBmp[px]
		if !ok {
			h := newIcon(u.a.instance, uintptr(px))
			if bgra := hiconToPremulBGRA(h, px); len(bgra) > 0 {
				if bmp := u.d2d.createBitmap(px, px, bgra); bmp != nil {
					entry = cachedBitmap{bmp: bmp, w: px, h: px}
					u.d2d.logoBmp[px] = entry
				}
			}
		}
		if entry.bmp != nil {
			u.d2d.drawBitmap(entry.bmp, entry.w, entry.h, float32(x), float32(y), float32(size), float32(size), float32(size)*0.18)
			return
		}
	}
	h := newIcon(u.a.instance, uintptr(px))
	user.NewProc("DrawIconEx").Call(u.dc, uintptr(u.px(x)), uintptr(u.px(y)), h, uintptr(px), uintptr(px), 0, 0, 3)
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
	u.hit("windowDrag", "", 0, 0, w, 56, nil)
	u.hit("windowDrag", "", x, y, width, 56, nil)
	u.elevatedCard(x, y, width, height, 10, true)
	right := headingRight(w, x+width, y+12)
	title := "网易大神扫码登录"
	if u.loginTarget != nil {
		title = "登录后查询 " + u.loginTarget.Name
	}
	u.backButton("scanClose", x+14, y+12)
	u.text(x+100, y, right-x-360, 56, -17, u.c.ink, title)
	u.monoRight(right-248, y, 126, 56, 13, u.c.muted, "ds.163.com")
	u.button("manual", "手动凭据", right-110, y+12, 96, 32, "link", u.openManual)
	u.hairline(x+1, y+55, width-2, 1, u.c.divider)
	y += height - 46
	u.hairline(x+1, y, width-2, 1, u.c.divider)
	message := scanMessages[u.scanStage]
	if u.notice != "" {
		message = u.notice
	}
	u.text(x+16, y, width-288, 46, 13, u.c.muted, message)
	if u.scanStage != "choose" && u.scanStage != "authorizing" && u.scanStage != "approved" {
		for i, act := range []string{"qr-refresh", "check-roles"} {
			u.button(act, []string{"刷新二维码", "已确认，读取角色"}[i], x+width-262+i*104, y+7, []int{96, 144}[i], 32, "soft", func() {
				if err := u.a.loginAction(act); err != nil {
					u.toast(err.Error())
				}
			})
		}
	}
}
