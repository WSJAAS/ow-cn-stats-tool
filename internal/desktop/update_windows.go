// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"errors"
	"time"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/update"
)

// This state belongs to the desktop session, independent of the current
// player, login and settings panels. Only the window thread may change it.
type updateState struct {
	latest, dismissed string
	checked           bool
	failure           string
	cancel            context.CancelFunc
	automatic         bool
}

func (s *updateState) showBanner() bool {
	return s.latest != "" && s.latest != s.dismissed
}

func (u *nativeUI) autoCheckUpdates() {
	if u.a.prefs.DisableUpdateCheck {
		return
	}
	u.timer(updateTimer, uintptr((24 * time.Hour).Milliseconds()))
	u.checkUpdates(true)
}

func (u *nativeUI) checkUpdates(automatic bool) {
	if u.updates.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(u.ctx)
	u.updates.cancel, u.updates.automatic = cancel, automatic
	u.redraw()
	a := u.a
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		tag, err := update.Check(ctx, productVersion(), a.updateTransport)
		if ctx.Err() != nil {
			return
		}
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting {
				return
			}
			cancel()
			u.updates.finish(tag, err)
			u.redraw()
		})
	}()
}

func (s *updateState) finish(tag string, err error) {
	s.cancel = nil
	s.checked = true
	switch {
	case errors.Is(err, update.ErrRateLimited):
		s.failure = "GitHub 请求过多，请稍后再试"
	case err != nil:
		s.failure = "未能检查更新，请稍后重试"
	default:
		s.latest, s.failure = tag, ""
	}
}

func (u *nativeUI) toggleUpdateCheck() {
	if u.panelBusy {
		return
	}
	id := u.panelID
	disable := !u.a.prefs.DisableUpdateCheck
	u.panelBusy = true
	u.savePrefs(func(p *config.Settings) { p.DisableUpdateCheck = disable }, func(err error) {
		if id == u.panelID {
			u.panelBusy = false
			if err != nil {
				u.panelFeedback(err.Error(), true)
				return
			}
			u.draft.DisableUpdateCheck = disable
			u.panelFeedback("", false)
		} else if err != nil {
			u.toast(err.Error())
			return
		}
		if disable {
			u.timer(updateTimer, 0)
			if u.updates.cancel != nil && u.updates.automatic {
				u.updates.cancel()
				u.updates.cancel = nil
			}
			u.updates.dismissed = u.updates.latest
		} else {
			u.updates.dismissed = ""
			u.autoCheckUpdates()
		}
	})
}

func (u *nativeUI) openUpdateDetails() {
	u.openPanel("about")
	u.draft = u.a.prefs
}

func (u *nativeUI) openRelease() { u.openProjectPage(update.ReleaseURL) }

func (u *nativeUI) drawUpdateBanner(x, y, w int) {
	u.borderBox(x, y+6, w, 40, 8, u.c.tint, u.c.accentRing)
	u.text(x+14, y+6, w-194, 40, -14, u.c.ink, "飞天小鱿标准版 "+u.updates.latest+" 已发布")
	u.button("downloadUpdate", "前往下载", x+w-160, y+11, 90, 30, "primary", u.openRelease)
	u.button("dismissUpdate", "稍后", x+w-64, y+11, 56, 30, "plain", func() {
		u.updates.dismissed = u.updates.latest
		u.redraw()
	})
}

func (u *nativeUI) drawUpdateControls(x, y, w int) {
	s := &u.updates
	title, ink := "检查新版本", u.c.ink
	label, check := "检查更新", func() { u.checkUpdates(false) }
	switch {
	case s.cancel != nil:
		title, label, check = "正在检查新版本…", "检查中…", nil
	case s.failure != "":
		title, ink, label = s.failure, u.c.bad, "重试"
	case s.latest != "":
		title, ink = "标准版 "+s.latest+" 已发布", u.c.accent
	case s.checked:
		title, ink = "已是最新版本", u.c.good
	}
	hint, toggle := "启动时检查，之后每 24 小时检查一次", "关闭自动检查"
	if u.a.prefs.DisableUpdateCheck {
		hint, toggle = "自动检查已关闭，仍可手动检查", "开启自动检查"
	}
	action := u.toggleUpdateCheck
	if u.panelBusy {
		action = nil
	}
	u.borderBox(x, y, w, 64, 9, u.c.soft, u.c.edge)
	right := x + w - 12
	if s.latest != "" {
		u.button("downloadUpdate", "前往下载", right-90, y+16, 90, 32, "primary", u.openRelease)
		right -= 98
	}
	u.button("checkUpdate", label, right-86, y+16, 86, 32, "active", check)
	u.button("autoUpdate", toggle, right-200, y+16, 106, 32, "link", action)
	u.text(x+14, y+6, right-x-220, 27, -14, ink, title)
	u.text(x+14, y+33, right-x-220, 22, 12, u.c.sub, hint)
}
