// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unsafe"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/diagnostics"
	"ow-cn-stats-tool/internal/store"
)

// All fields, including the unsaved settings draft, belong to one open panel.
// Keep the credential itself in the native password edit only until submission.
type panelState struct {
	panelID                        uint64
	panelBusy, panelIssue          bool
	panelMessage                   string
	cancelManual                   context.CancelFunc
	loginTarget                    *store.Player
	loginSettings                  *config.Settings
	draft                          config.Settings
	notePlayerID                   string
	logFilter, logSession, logPath string
	logEntries                     []diagnostics.Entry
	logVolatile                    bool
}

func (u *nativeUI) cancelPanel() {
	if u.cancelManual != nil {
		u.cancelManual()
	}
	u.panelState = panelState{panelID: u.panelID + 1}
}

func (u *nativeUI) openSettings() {
	if u.panel == "settings" {
		return
	}
	next := u.a.prefs
	switch u.panel {
	case "preferences", "logs", "privacy", "about", "ai", "guide":
		next = u.settingsDraft()
	}
	u.openPanel("settings")
	u.draft = next
}

func (u *nativeUI) settingsDraft() config.Settings {
	draft := u.draft
	// Only the preferences page owns the editors. Opening any sibling must
	// carry the draft through without replacing it with absent controls.
	if u.panel == "preferences" && u.edits["keyMain"] != nil && u.edits["keyMini"] != nil {
		draft.MainKey, draft.MiniKey = u.value("keyMain"), u.value("keyMini")
	}
	return draft
}

// Switching between QR and manual login keeps the original return path.
// A settings draft never contains the fields of a credential editor.
func (u *nativeUI) openLoginPanel(panel string) {
	origin, target := u.loginSettings, u.loginTarget
	if u.panel == "settings" {
		draft := u.settingsDraft()
		origin = &draft
	}
	u.openPanel(panel)
	u.loginSettings, u.loginTarget = origin, target
}

func (u *nativeUI) openManual() {
	u.openLoginPanel("manual")
	u.focus("role")
}

func (u *nativeUI) openNote() {
	if u.profile == nil {
		return
	}
	u.openPanel("note")
	u.notePlayerID = u.profile.Player.ID
	u.focus("note")
}

func (u *nativeUI) openSettingsPage(name string) {
	if u.panelBusy {
		return
	}
	draft := u.settingsDraft()
	u.openPanel(name)
	u.draft = draft
	if name == "logs" {
		u.logFilter = "current"
		u.readLogs(false)
	}
}

func (u *nativeUI) panelFeedback(message string, issue bool) {
	u.panelMessage, u.panelIssue = message, issue
	u.redraw()
}

func (u *nativeUI) submitPanel() {
	if u.panelBusy {
		return
	}
	switch u.panel {
	case "season":
		u.submitSeason()
	case "preferences":
		p := u.settingsDraft()
		p.MainKey, p.MiniKey = strings.TrimSpace(p.MainKey), strings.TrimSpace(p.MiniKey)
		if err := p.Check(); err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		id := u.panelID
		u.panelBusy = true
		u.panelFeedback("正在保存…", false)
		u.savePrefs(func(next *config.Settings) {
			next.Theme, next.Scale, next.ExitOnClose = p.Theme, p.Scale, p.ExitOnClose
			next.MainKey, next.MiniKey = p.MainKey, p.MiniKey
			next.Opacity, next.ReduceMotion = p.Opacity, p.ReduceMotion
		}, func(err error) {
			if id != u.panelID {
				return
			}
			u.panelBusy = false
			if err != nil {
				u.panelFeedback(err.Error(), true)
				return
			}
			u.openPanel("settings")
			u.draft = u.a.prefs
			u.panelFeedback("已保存设置", false)
		})
	case "manual":
		u.submitCredential()
	case "note":
		if u.profile == nil || u.profile.Player.ID != u.notePlayerID {
			u.closePanels()
			u.toast("当前玩家已变化，请重新编辑备注")
			return
		}
		u.annotate(strings.TrimSpace(u.value("note")), u.profile.Player.Favorite, true)
	}
}

func (u *nativeUI) submitCredential() {
	cred, err := auth.Parse(u.value("role"), u.value("token"))
	u.setValue("token", "")
	if err != nil {
		u.a.backend.Log.Record("manual", "invalid", 0, 0, 0)
		u.panelFeedback(err.Error(), true)
		u.focus("token")
		return
	}
	u.a.backend.Log.Record("manual", "ok", 0, 0, 0)
	// Reserve the attempt before dispatch. A switch to QR login invalidates
	// this attempt even if the worker has not started its request yet.
	a := u.a
	id, attempt := u.panelID, a.backend.BeginLogin()
	ctx, cancel := context.WithTimeout(u.ctx, 40*time.Second)
	u.cancelManual = func() {
		cancel()
		a.backend.CancelLogin(attempt)
	}
	u.panelBusy = true
	u.panelFeedback("正在验证战绩权限…", false)
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		defer cancel()
		err := a.backend.Login(ctx, attempt, cred)
		a.post(func() {
			if a.quitting {
				return
			}
			if err == nil {
				// Login committed before a concurrent close. Reflect the actual session.
				u.afterLogin()
				return
			}
			if id != u.panelID {
				return
			}
			u.cancelManual = nil
			u.panelBusy = false
			u.panelFeedback(err.Error(), true)
			u.focus("token")
		})
	}()
}

func (u *nativeUI) checkLogin() {
	if u.panelBusy {
		return
	}
	id := u.panelID
	u.panelBusy = true
	u.panelFeedback("正在验证…", false)
	u.fetch(u.ctx, "check", api.Input{}, func(_ any, err error) {
		if err != nil {
			u.expired(err)
		}
		if id != u.panelID {
			return
		}
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		u.readSession()
		u.panelFeedback("登录状态有效", false)
	})
}

// Settings, login and note editors fit the minimum client area without
// scrolling native child HWNDs under a clipped header.
func (u *nativeUI) drawPanel(w, h int) {
	var title string
	var width, height int
	switch u.panel {
	case "season":
		title, width, height = "选择赛季", 580, 384
	case "ai":
		title, width, height = "设置  /  AI 战绩助手", 720, 460
	case "settings":
		title, width, height = "设置", 740, 488
	case "preferences":
		title, width, height = "设置  /  主题、窗口与热键", 720, 460
	case "privacy":
		title, width, height = "设置  /  数据与隐私", 720, 460
	case "about":
		title, width, height = "设置  /  关于与更新", 720, 460
	case "manual":
		title, width, height = "登录网易大神", 590, 400
		if u.loginTarget != nil {
			title = "登录后查询 " + u.loginTarget.Name
		}
	case "note":
		title, width, height = "编辑备注", 484, 218
	case "logs":
		title, width, height = "设置  /  诊断日志", 910, 710
	default:
		return
	}
	u.maxScroll = 0
	width, height = min(width, w-24), min(height, h-16)
	x, y := (w-width)/2, (h-height)/2
	// Hit testing runs back to front. Empty space inside the card must not
	// dismiss the panel, including when a drag starts on the backdrop.
	u.hit("panelBackdrop", "", 0, 0, w, h, u.goBack)
	u.hit("panelSurface", "", x, y, width, height, nil)
	u.hit("windowDrag", "", 0, 0, w, 56, nil)
	u.hit("windowDrag", "", x, y, width, 54, nil)
	u.elevatedCard(x, y, width, height, 12, true)
	x, y, width, height = x+20, y+12, width-40, height-28
	id := "panelClose"
	switch u.panel {
	case "preferences", "logs", "about", "privacy":
		id = "settings"
	}
	u.backButton(id, x, y)
	right := headingRight(w, x+width, y)
	u.text(x+86, y, right-x-86, 32, -19, u.c.ink, title)
	u.hairline(x, y+42, width, 1, u.c.divider)
	y, height = y+52, height-52
	switch u.panel {
	case "season":
		u.drawSeasons(x, y, width, height)
	case "ai":
		u.drawAI(x, y, width, height)
	case "settings":
		u.drawSettings(x, y, width, height)
	case "preferences":
		u.drawPreferences(x, y, width, height)
	case "privacy":
		u.drawPrivacy(x, y, width, height)
	case "about":
		u.drawAbout(x, y, width, height)
	case "manual":
		u.drawManual(x, y, width, height)
	case "note":
		if u.profile == nil {
			return
		}
		p := u.profile.Player
		u.text(x, y, width, 26, -14, u.c.ink, p.Name)
		u.edit("note", p.Note, "例如 常用重装", x, y+34, width, 36, false)
		u.text(x, y+height-36, width-132, 36, 13, u.c.muted, "最多 64 个字，留空可清除备注")
		u.button("saveNote", "保存备注", x+width-120, y+height-36, 120, 36, "primary", u.submitPanel)
	case "logs":
		u.drawLogs(x, y, width, height)
	}
}

func (u *nativeUI) panelSubmitButton(x, y, w int, id, label string) {
	ink := u.c.good
	if u.panelIssue {
		ink = u.c.bad
		u.hit("panelError", u.panelMessage, x, y, w-134, 36, nil)
	}
	u.text(x, y, w-134, 36, 13, ink, u.panelMessage)
	var submit func()
	if !u.panelBusy {
		submit = u.submitPanel
	}
	u.button(id, label, x+w-122, y, 122, 36, "primary", submit)
}

func (u *nativeUI) drawManual(x, y, w, h int) {
	if supportsScan {
		u.button("loginPanel", "官网扫码", x, y, 104, 32, "soft", u.openScan)
	}
	tabX := x
	if supportsScan {
		tabX += 110
	}
	u.borderBox(tabX, y, 104, 32, 7, u.c.tint, u.c.accentRing)
	u.center(tabX, y, 104, 32, -13, u.c.accent, "手动凭据")
	u.text(x, y+44, w, 22, -13, u.c.ink, "角色 ID")
	u.edit("role", "", "role_id · 粘贴 JSON 时可留空", x, y+70, w, 34, false)
	u.text(x, y+116, w, 22, -13, u.c.ink, "战绩 Token 或凭据 JSON")
	u.edit("token", "", "粘贴已有战绩凭据", x, y+142, w, 34, true)
	u.text(x, y+183, w, 22, 12, u.c.muted, "支持 role_id 或 roleId 与 token 字段，可含 result。请勿填写账号密码或整段 Cookie。")
	u.borderBox(x, y+216, w, 52, 8, u.c.soft, u.c.edge)
	u.text(x+12, y+220, w-24, 22, 12, u.c.sub, "仅保存一个账号的战绩授权，由当前 Windows 用户 DPAPI 加密。")
	u.text(x+12, y+242, w-24, 22, 12, u.c.muted, "验证成功后才会替换已有凭据。")
	u.panelSubmitButton(x, y+h-36, w, "loginSubmit", "验证并登录")
}

func (u *nativeUI) settingChoice(id string, x, y, w int, selected *string, values, labels []string) {
	index := max(slices.Index(values, *selected), 0)
	panel := u.panelID
	u.button(id, labels[index]+"   ▾", x, y, w, 32, "soft", func() {
		u.popup(labels, func(i int) {
			if panel != u.panelID {
				return
			}
			*selected = values[i]
			u.redraw()
		})
	})
}

func (u *nativeUI) drawAccount(x, y, w int) {
	name := "未登录"
	manualX := x + w - 182
	if u.signedIn {
		name = u.account
		if name == "" {
			name = "已保存账号"
		}
		u.button("check", "验证登录", x+w-274, y+4, 86, 32, "link", u.checkLogin)
		if supportsScan {
			u.button("switchAccount", "更换账号", x+w-182, y+4, 86, 32, "soft", u.openScan)
		}
		u.button("logout", "退出登录", x+w-90, y+4, 90, 32, "plain", u.logout)
		manualX = x + w - 366
		if !supportsScan {
			manualX = x + w - 182
		}
	} else if supportsScan {
		u.button("loginPanel", "扫码登录", x+w-88, y+4, 88, 32, "active", u.openScan)
	}
	// Keep account switching available without opening a browser runtime.
	u.button("manual", "手动凭据", manualX, y+4, 86, 32, "soft", u.openManual)
	nameWidth := manualX - x - 8
	if u.signedIn {
		nameWidth = min(nameWidth, w-282)
	}
	u.text(x, y, nameWidth, 22, -16, u.c.ink, name)
	u.text(x, y+22, manualX-x-8, 21, 13, u.c.muted, "网易大神 · 国服")
}

func (u *nativeUI) drawPreferences(x, y, w, h int) {
	// At the minimum size the interior is 608 × 325 logical pixels.
	gap := max(0, (h-325)/5)
	yy := y + 4 + gap
	u.text(x, yy, 120, 34, -15, u.c.ink, "界面主题")
	for i, key := range []string{"system", "light", "dark"} {
		style := "soft"
		if u.draft.Theme == key {
			style = "active"
		}
		u.button("theme-"+key, themeName(key), x+w-310+i*106, yy, 98, 34, style, func() { u.draft.Theme = key; u.redraw() })
	}
	yy += 46 + gap
	col := (w - 20) / 2
	second := x + col + 20
	u.text(x, yy, col, 22, -14, u.c.ink, "界面缩放")
	u.text(second, yy, col, 22, -14, u.c.ink, "小窗不透明度")
	u.settingChoice("selScale", x, yy+25, col, &u.draft.Scale, []string{"auto", "compact", "standard", "large"}, []string{"自动适配", "紧凑（小屏）", "标准（100%）", "舒适（高分屏）"})
	u.button("selOpacity", fmt.Sprintf("%d%%   ▾", u.draft.Opacity), second, yy+25, col, 32, "soft", u.selectOpacity)
	yy += 68 + gap
	u.text(x, yy, col, 22, -14, u.c.ink, "主窗热键")
	u.text(second, yy, col, 22, -14, u.c.ink, "小窗热键")
	u.edit("keyMain", u.draft.MainKey, "例如 Ctrl+Shift+O", x, yy+25, col, 32, false)
	u.edit("keyMini", u.draft.MiniKey, "例如 Ctrl+Shift+M", second, yy+25, col, 32, false)
	if issue := u.a.hotkeyIssue(); issue != "" {
		u.text(x, yy+60, w, 22, 13, u.c.bad, issue)
	} else {
		u.text(x, yy+60, w, 22, 13, u.c.muted, "热键在其他应用中也有效，留空即可关闭。")
	}
	yy += 94 + gap
	u.text(x, yy, 92, 32, -14, u.c.ink, "关闭主窗时")
	for i, label := range []string{"收到托盘", "退出程序"} {
		style := "soft"
		if (i == 1) == u.draft.ExitOnClose {
			style = "active"
		}
		u.button([]string{"hideOnClose", "exitOnClose"}[i], label, x+94+98*i, yy, 94, 32, style, func() { u.draft.ExitOnClose = i == 1; u.redraw() })
	}
	u.text(second, yy, 92, 32, -14, u.c.ink, "小窗动效")
	for i, label := range []string{"跟随系统", "关闭"} {
		style := "soft"
		if (i == 1) == u.draft.ReduceMotion {
			style = "active"
		}
		bw := (col - 98) / 2
		u.button([]string{"systemMotion", "reduceMotion"}[i], label, second+94+i*(bw+4), yy, bw, 32, style, func() { u.draft.ReduceMotion = i == 1; u.redraw() })
	}
	u.text(x, yy+37, w, 23, 12, u.c.muted, "返回上一级会保留草稿，点“保存设置”后生效。")
	u.box(x, y+h-43, w, 1, 0, u.c.edge)
	u.button("resetSettings", "恢复默认", x, y+h-36, 92, 36, "plain", u.resetSettings)
	u.panelSubmitButton(x+104, y+h-36, w-104, "saveSettings", "保存设置")
}

func (u *nativeUI) selectOpacity() {
	id := u.panelID
	choices := []string{"100%", "95%", "90%", "85%", "80%", "75%", "70%"}
	u.popup(choices, func(i int) {
		if u.panelID == id {
			u.draft.Opacity = 100 - i*5
			u.redraw()
		}
	})
}

// Reset only the editable appearance, window and hotkey fields. Keep
// privacy choices and data separate, and defer persistence until Save.
func (u *nativeUI) resetSettings() {
	id := u.panelID
	if u.panelBusy || !u.confirm("恢复默认设置", "恢复外观、缩放、小窗、关闭方式和热键。保留账号、档案和隐私选项。保存设置后生效。") || id != u.panelID {
		return
	}
	u.draft = config.Default()
	u.draft.DisableArchive = u.a.prefs.DisableArchive
	u.draft.AllowAI = u.a.prefs.AllowAI
	u.draft.DisableUpdateCheck = u.a.prefs.DisableUpdateCheck
	u.setValue("keyMain", "")
	u.setValue("keyMini", "")
	u.panelFeedback("已恢复默认值，保存后生效", false)
}

var logNames = map[string]string{
	"qr-blocked": "登录码被遮挡", "website": "网易大神官网", "web-account": "官网账号服务",
	"web-passport": "网易通行证", "web-qr": "官网二维码服务", "web-poll": "官网扫码状态查询",
	"web-permission": "官网授权服务", "startup": "启动程序", "index": "玩家索引",
	"window": "打开主窗口", "ready": "界面就绪", "dictionary": "英雄与地图字典",
	"login-panel": "打开扫码面板", "login-cancelled": "关闭扫码面板", "login-timeout": "登录等待超时",
	"waiting": "加载登录页面", "sign-in": "等待官网登录", "qr-ready": "登录码已加载",
	"qr-expired": "登录码已过期", "qr-refresh": "刷新登录码", "qr-missing": "未检测到登录码",
	"qr-scanned": "官网收到扫码", "qr-rejected": "官网提示异常", "qr-stalled": "官网仍未确认",
	"page-loaded": "官网加载", "page-failed": "官网加载失败", "website-confirmed": "官网已确认",
	"check-roles": "手动检查角色", "roles": "读取绑定角色", "choose": "等待选择战网角色",
	"unbound": "未绑定战网", "authorize": "请求战绩授权", "authorizing": "等待授权服务",
	"approved": "获取战绩授权", "retry": "请重新检查角色", "unavailable": "登录组件不可用",
	"validate": "验证本人战绩", "manual": "手动凭据格式", "signed-in": "保存登录状态",
	"check": "检查账号", "logout": "退出登录", "search": "查找战网玩家", "card": "读取资料卡",
	"summary": "本赛季统计", "matches": "对局列表", "detail": "单局详情", "profile": "玩家资料完成",
	"hotkey": "注册热键", "settings": "保存设置", "mini": "切到小窗", "main": "切到主窗",
	"clear-history": "清除历史", "diagnostics": "诊断记录", "app-hidden": "隐藏到托盘",
	"shutdown": "退出程序", "session-lost": "凭据已失效",
}

var logOutcomes = map[string]string{
	"ok": "成功", "waiting": "等待中", "warning": "需检查", "failed": "失败", "denied": "权限不足", "activity": "游戏活跃不足",
	"expired": "已过期", "offline": "网络异常", "timeout": "超时", "busy": "限流", "invalid": "输入异常",
	"empty": "空结果", "cancelled": "取消", "cached": "缓存", "blocked": "受限", "partial": "部分成功",
	"stale": "过期响应", "retry": "重试", "format": "格式变化", "unavailable": "不可用",
}

func logIssue(result string) bool {
	switch result {
	case "ok", "waiting", "cached", "cancelled", "empty":
		return false
	}
	return true
}

func includeLog(e diagnostics.Entry, group, session string) bool {
	switch group {
	case "all":
		return true
	case "issue":
		return logIssue(e.Result)
	case "stats":
		switch e.Step {
		case "search", "card", "summary", "matches", "detail", "profile", "dictionary":
			return true
		}
		return false
	case "login":
		switch e.Step {
		case "waiting", "roles", "choose", "unbound", "authorize", "authorizing", "approved", "retry", "unavailable",
			"validate", "manual", "signed-in", "logout", "session-lost", "check":
			return true
		}
		for _, prefix := range []string{"qr-", "login-", "page-", "sign-", "check-", "web"} {
			if strings.HasPrefix(e.Step, prefix) {
				return true
			}
		}
		return false
	default:
		return e.Session == session
	}
}

func logColumns(e diagnostics.Entry) [5]string {
	row := [5]string{e.At.Local().Format("01/02 15:04:05"), logNames[e.Step], logOutcomes[e.Result]}
	if row[1] == "" {
		row[1] = e.Step
	}
	if row[2] == "" {
		row[2] = e.Result
	}
	var codes []string
	if e.HTTP != 0 {
		codes = append(codes, fmt.Sprintf("HTTP %d", e.HTTP))
	}
	if e.Code != 0 {
		codes = append(codes, fmt.Sprintf("业务码 %d", e.Code))
	}
	row[3] = strings.Join(codes, " · ")
	if e.Milliseconds != 0 {
		row[4] = fmt.Sprintf("%d ms", e.Milliseconds)
	}
	return row
}

func logSummary(entries []diagnostics.Entry) string {
	if len(entries) == 0 {
		return "暂无诊断记录"
	}
	lines := make([]string, 0, min(30, len(entries)))
	for _, e := range entries[:min(30, len(entries))] {
		row := logColumns(e)
		lines = append(lines, strings.Join(slices.DeleteFunc(row[:], func(s string) bool { return s == "" }), "  "))
	}
	return strings.Join(lines, "\r\n")
}

func (u *nativeUI) readLogs(clearLogs bool) {
	if u.panelBusy {
		return
	}
	route := "logs"
	if clearLogs {
		if !u.confirm("清空诊断日志", "清除当前日志和上一份归档。已导出的报告会保留。") {
			return
		}
		route = "logs-clear"
	}
	id := u.panelID
	u.panelBusy = true
	u.panelFeedback("正在读取…", false)
	u.fetch(u.ctx, route, api.Input{Confirm: clearLogs}, func(data any, err error) {
		if id != u.panelID {
			return
		}
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		status := data.(map[string]any)
		u.logEntries = status["entries"].([]diagnostics.Entry)
		u.logSession = status["session"].(string)
		u.logVolatile = status["volatile"].(bool)
		u.scrollPanel = 0
		u.panelFeedback("", false)
	})
}

func (u *nativeUI) exportLogs() {
	if u.panelBusy {
		return
	}
	id := u.panelID
	u.panelBusy = true
	u.panelFeedback("正在导出…", false)
	u.fetch(u.ctx, "logs-export", api.Input{}, func(data any, err error) {
		if id != u.panelID {
			return
		}
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		u.logPath = data.(map[string]string)["path"]
		u.panelFeedback("", false)
	})
}

func (u *nativeUI) drawLogs(x, y, w, h int) {
	xx := x
	for _, group := range [][2]string{{"current", "本次启动"}, {"all", "全部"}, {"issue", "异常"}, {"login", "登录"}, {"stats", "战绩"}} {
		style, bw := "plain", 64
		if group[0] == "current" {
			bw = 94
		}
		if group[0] == u.logFilter {
			style = "active"
		}
		u.button("log-"+group[0], group[1], xx, y, bw, 30, style, func() {
			u.logFilter = group[0]
			u.scrollPanel = 0
			u.redraw()
		})
		xx += bw + 4
	}
	u.button("reloadLogs", "刷新", x+w-76, y, 76, 30, "soft", func() { u.readLogs(false) })
	rows := make([]diagnostics.Entry, 0, len(u.logEntries))
	issues := 0
	for _, row := range u.logEntries {
		if !includeLog(row, u.logFilter, u.logSession) {
			continue
		}
		rows = append(rows, row)
		if logIssue(row.Result) {
			issues++
		}
	}
	info := fmt.Sprintf("%d 条 · %d 条异常", len(rows), issues)
	ink := u.c.muted
	if u.logVolatile {
		info = "日志目录暂不可写，记录仅在内存中　" + info
		ink = u.c.bad
	}
	u.text(x, y+34, w-172, 24, 13, ink, info)
	u.right(x+w-172, y+34, 172, 24, 13, u.c.muted, "最新在前 · 最多 200 条")
	u.drawLogTable(x, y+64, w, h-144, rows)
	switch {
	case u.panelMessage != "":
		ink = u.c.good
		if u.panelIssue {
			ink = u.c.bad
		}
		u.text(x, y+h-74, w, 28, 13, ink, u.panelMessage)
	case u.logPath != "":
		u.text(x, y+h-74, w-106, 28, 13, u.c.accent, "已导出　"+u.logPath)
		u.hit("logPath", u.logPath, x, y+h-74, w-106, 28, nil)
		u.button("copyLogPath", "复制路径", x+w-100, y+h-74, 100, 28, "link", func() {
			if u.copyText(u.logPath) {
				u.toast("已复制导出路径")
			} else {
				u.toast("未能写入剪贴板")
			}
		})
	default:
		u.text(x, y+h-74, w, 28, 13, u.c.muted, "仅记录事件、结果、状态码和耗时。二维码、凭据、玩家名和请求原文不会写入日志。")
	}
	u.button("clearLogs", "清空日志", x, y+h-34, 96, 34, "danger", func() { u.readLogs(true) })
	u.button("copyLogs", "复制摘要", x+w-216, y+h-34, 96, 34, "soft", func() {
		summary := logSummary(rows)
		if u.copyText(summary) {
			u.toast("已复制当前筛选中的最近 30 条以内记录")
		} else {
			user.NewProc("MessageBoxW").Call(u.a.hwnd, uintptr(unsafe.Pointer(wide(summary))), uintptr(unsafe.Pointer(wide("未能写入剪贴板 · 诊断摘要"))), 0x40)
		}
	})
	u.button("exportLogs", "导出 JSON", x+w-112, y+h-34, 112, 34, "primary", u.exportLogs)
}

func (u *nativeUI) drawLogTable(x, y, w, h int, rows []diagnostics.Entry) {
	const rowH = 30
	line := func(top int, values [5]string, result string) {
		ink, state := u.c.ink, u.c.muted
		if result == "" {
			ink = u.c.muted
		} else if logIssue(result) {
			state = u.c.bad
		} else if result == "ok" {
			state = u.c.good
		}
		for i, text := range values {
			if text == "" {
				values[i] = "—"
			}
		}
		u.monoText(x+8, top, 123, rowH, 12, u.c.muted, values[0])
		u.text(x+134, top, w-466, rowH, 12, ink, values[1])
		u.text(x+w-330, top, 72, rowH, -12, state, values[2])
		u.monoText(x+w-258, top, 174, rowH, 12, u.c.muted, values[3])
		u.monoRight(x+w-84, top, 72, rowH, 12, u.c.muted, values[4])
	}
	u.borderBox(x, y, w, rowH, 6, u.c.soft, u.c.divider)
	line(y, [5]string{"时间", "事件", "结果", "状态码", "耗时"}, "")
	y, h = y+rowH, h-rowH
	total := len(rows) * rowH
	u.maxScroll = max(0, total-h)
	u.scrollPanel = max(0, min(u.scrollPanel, u.maxScroll))
	if len(rows) == 0 {
		u.center(x, y, w, h, 14, u.c.muted, "暂无符合条件的记录")
		return
	}
	done := u.clip(x, y, w, h)
	for i := u.scrollPanel / rowH; i < len(rows); i++ {
		top := y + i*rowH - u.scrollPanel
		if top >= y+h {
			break
		}
		line(top, logColumns(rows[i]), rows[i].Result)
		u.hairline(x, top+rowH-1, w, 1, u.c.divider)
	}
	done()
	u.scrollbar(x+w-4, y, h, total, u.scrollPanel)
}
