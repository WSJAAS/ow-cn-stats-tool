// SPDX-License-Identifier: GPL-3.0-only

package desktop

import "ow-cn-stats-tool/internal/config"

func themeName(key string) string {
	switch key {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

// Compare only fields edited together on the preferences page. Account,
// privacy and AI actions take effect independently of this draft.
func preferencesChanged(draft, saved config.Settings) bool {
	return draft.Theme != saved.Theme || draft.Scale != saved.Scale ||
		draft.MainKey != saved.MainKey || draft.MiniKey != saved.MiniKey ||
		draft.Opacity != saved.Opacity || draft.ReduceMotion != saved.ReduceMotion ||
		draft.ExitOnClose != saved.ExitOnClose
}

func (u *nativeUI) drawSettings(x, y, w, h int) {
	extra := max(0, h-325)
	accountH := 56 + extra/8
	u.borderBox(x, y, w, accountH, 9, u.c.soft, u.c.edge)
	u.drawAccount(x+16, y+(accountH-42)/2, w-30)

	top := y + accountH + 8 + extra/10
	column := (w - 18) / 2
	right := x + column + 18
	footer := y + h - 46
	for i, label := range []string{"常用功能", "系统设置"} {
		left := x + i*(column+18)
		u.box(left+1, top+7, 3, 13, 1, u.c.accent)
		u.text(left+12, top, column-12, 26, -14, u.c.ink, label)
	}
	top += 31
	height := footer - top - 8
	rows := func(left int) int {
		if left == x {
			return 5
		}
		return 4
	}
	for _, left := range []int{x, right} {
		count := rows(left)
		u.borderBox(left, top, column, height, 9, u.c.soft, u.c.edge)
		for i := 1; i < count; i++ {
			u.hairline(left+14, top+i*height/count, column-28, 1, u.c.divider)
		}
	}

	// Each row is one hit target, including its state and arrow.
	row := func(left, i int, id, glyph, label, value string, run func()) {
		count := rows(left)
		yy := top + i*height/count
		rowH := top + (i+1)*height/count - yy
		hot := u.hit(id, "", left+1, yy+1, column-2, rowH-1, run)
		ink := u.c.sub
		if hot {
			ink = u.c.ink
			u.box(left+4, yy+4, column-8, rowH-7, 6, u.c.elevated)
		}
		mid := yy + rowH/2
		if u.useD2D() {
			u.d2d.drawGlyph(float32(left+12), float32(mid-12), 24, 24, 16, ink, 1, glyph)
		} else {
			u.systemGlyph(left+12, mid-12, 24, 24, 16, ink, glyph)
		}
		u.text(left+46, yy, column-152, rowH, -14, u.c.ink, label)
		if id == "pin" {
			on := u.a.pin
			fill, knob := u.c.track, u.c.sub
			dx := 3
			if on {
				fill, knob, dx = u.c.accent, rgb(0xffffff), 21
			}
			u.right(left+column-130, yy, 66, rowH, 12, u.c.sub, value)
			u.box(left+column-54, mid-10, 38, 20, 10, fill)
			u.box(left+column-54+dx, mid-7, 14, 14, 7, knob)
			return
		}
		u.right(left+column-112, yy, 74, rowH, 12, u.c.muted, value)
		arrow := "chevronRight"
		if id == "mini" {
			arrow = "expand"
		}
		u.vectorIcon(arrow, left+column-30, mid-8, 16, ink)
	}

	aiState := "查询已关闭"
	if u.a.prefs.AllowAI {
		aiState = "查询已开启"
	}
	pin := "关"
	if u.a.pin {
		pin = "开"
	}
	row(x, 0, "archives", "\uE8B7", "个人档案", "", u.openArchives)
	row(x, 1, "guide", "\uE8F1", "游戏百科", "技能与改动", func() { u.openGuide("") })
	row(x, 2, "ai", "\uE8BD", "AI 战绩助手", aiState, u.openAI)
	row(x, 3, "mini", "\uE8A7", "切换小窗", "", func() { u.a.show(true) })
	row(x, 4, "pin", "\uE718", "主窗置顶", pin, func() {
		u.a.pin = !u.a.pin
		u.a.applyTop()
		u.redraw()
	})
	theme := themeName(u.a.prefs.Theme)
	dirty := preferencesChanged(u.draft, u.a.prefs)
	if dirty {
		theme = "待保存"
	}
	row(right, 0, "preferences", "\uE790", "主题、窗口与热键", theme, func() { u.openSettingsPage("preferences") })
	row(right, 1, "privacy", "\uE72E", "数据与隐私", "", func() { u.openSettingsPage("privacy") })
	row(right, 2, "logs", "\uE9D5", "诊断日志", "", func() { u.openSettingsPage("logs") })
	version := productVersion()
	if u.updates.latest != "" {
		version = "有新版"
	}
	row(right, 3, "about", "\uE946", "关于与更新", version, func() { u.openSettingsPage("about") })

	ink, feedback := u.c.good, u.panelMessage
	if u.panelIssue {
		ink = u.c.bad
	} else if feedback == "" {
		if issue := u.a.hotkeyIssue(); issue != "" {
			ink, feedback = u.c.bad, issue
		} else if dirty {
			ink, feedback = u.c.sub, "主题、窗口或热键有未保存的更改，离开设置将放弃草稿。"
		}
	}
	u.hairline(x, footer, w, 1, u.c.divider)
	u.text(x, footer+7, w-110, 34, 13, ink, feedback)
	u.button("exit", "立即退出", x+w-94, footer+8, 94, 32, "plain", u.a.quit)
}
