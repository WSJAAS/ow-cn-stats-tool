package desktop

import (
	"context"
	"errors"
	"strings"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

// The UI, HWNDs and GDI objects belong to the STA. Workers only own their
// request and deliver results back through App.post.
type nativeUI struct {
	galleryState
	icons         iconCache
	records       archiveView
	savingArchive bool
	motion        miniMotion
	animations    bool
	miniRole      string
	canvas
	reportState
	panelState
	a                                                      *App
	ctx                                                    context.Context
	cancel                                                 context.CancelFunc
	edits                                                  map[string]*editControl
	focusNext                                              string
	signedIn, mini, drawer, tip, annotating                bool
	account, sessionNotice, notice, panel, scanStage       string
	lib                                                    store.Library
	libSeq, lookupSeq                                      uint64
	candidates                                             []store.Player
	results                                                bool
	selected, firstCandidate                               int
	matchOffset                                            int
	maxScroll, scrollPanel, railScroll, railMax, railWidth int
	alpha                                                  int
	saving                                                 bool
	pendingPrefs                                           []func()
	dragScroll                                             func(int)
	query                                                  string
	avatar                                                 playerAvatar
	updates                                                updateState
	patches                                                patchView
	guide                                                  guideView
}

func (u *nativeUI) start(a *App) error {
	u.a = a
	u.ctx, u.cancel = context.WithCancel(context.Background())
	u.edits = make(map[string]*editControl)
	u.fonts = make(map[int]uintptr)
	u.mx, u.my = -1, -1
	u.resetReports()
	u.readSession()
	u.applyTheme()
	a.display()
	a.markReady()
	u.refreshLibrary()
	if u.signedIn {
		u.loadPlayer(api.Input{Self: true}, false, false)
	}
	u.autoCheckUpdates()
	return nil
}
func (u *nativeUI) readSession() {
	session := u.a.backend.Session()
	u.signedIn, _ = session["signedIn"].(bool)
	u.account, _ = session["name"].(string)
	u.sessionNotice, _ = session["notice"].(string)
	if !supportsScan {
		u.sessionNotice = strings.ReplaceAll(u.sessionNotice, "重新扫码或更新凭据", "更新凭据")
	}
}
func (u *nativeUI) afterLogin() {
	target := u.loginTarget
	u.closePanels()
	u.resetReports()
	u.readSession()
	u.refreshLibrary()
	if !u.signedIn {
		return
	}
	if target != nil {
		u.searchPlayer(api.Input{ID: target.ID, Name: target.Name})
		return
	}
	u.loadPlayer(api.Input{Self: true}, false, false)
}
func (u *nativeUI) expired(err error) bool {
	if !errors.Is(err, dashen.ErrExpired) {
		return false
	}
	u.readSession()
	if u.signedIn {
		return false
	}
	u.resetReports()
	// Local archives, settings and the gallery remain usable offline.
	if u.panel == "note" || u.panel == "" {
		u.closePanels()
	}
	u.toast(u.sessionNotice)
	return true
}
func (u *nativeUI) close() {
	u.stopMotion()
	u.releaseIcons()
	u.records.read.stop()
	u.cancel()
	u.cancelPanel()
	u.resetReports()
	u.destroyEdits()
	if u.d2d != nil {
		u.d2d.close()
		u.d2d = nil
	}
	for _, font := range u.fonts {
		deleteObject.Call(font)
	}
}
func (u *nativeUI) redraw() {
	if u.a != nil && !u.a.quitting {
		invalidate.Call(u.a.hwnd, 0, 0)
	}
}
func (u *nativeUI) Resize() { u.redraw() }
func (u *nativeUI) Show() {
	if u.mini && u.a.mini && !u.miniSearching && u.miniMoreError == "" {
		u.fillMiniMatches()
	}
	u.redraw()
}
func (u *nativeUI) Hide() {
	u.stopMotion()
	u.stopMiniSearch()
}
func (u *nativeUI) Focus()                             {}
func (u *nativeUI) NotifyParentWindowPositionChanged() {}

func (u *nativeUI) notify(kind, message string) {
	switch kind {
	case "view":
		if u.mini != u.a.mini {
			u.stopMotion()
			u.mini = u.a.mini
			u.closePanels()
			u.syncMini()
			u.notice = ""
		}
	case "settings":
		u.openSettings()
	case "theme":
		u.cycleTheme()
	case "warn", "cancel":
		if kind == "cancel" {
			u.closePanels()
		}
		u.toast(message)
	case "open-login":
		u.openScan()
	case "login-error":
		target := u.loginTarget
		u.closePanels()
		u.reportError = message
		u.retry = func() { u.startLogin(target) }
		u.toast(message)
	case "login-status":
		u.scanStage = message
	case "signed-in":
		u.afterLogin()
	}
	u.redraw()
}
func (u *nativeUI) fetch(ctx context.Context, route string, p api.Input, done func(any, error)) {
	a := u.a
	ctx = a.backend.ArchiveContext(ctx)
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		result, err := a.backend.Call(ctx, route, p)
		if ctx.Err() == nil {
			a.post(func() {
				if ctx.Err() == nil && !a.quitting {
					done(result, err)
				}
			})
		}
	}()
}

func (u *nativeUI) openPanel(name string) {
	if u.a.mini {
		u.a.show(false)
	}
	u.closePanels()
	if u.detail != nil || u.detailBusy {
		u.closeDetail()
	}
	u.panel = name
	u.notice = ""
	u.redraw()
}
func (u *nativeUI) closePanels() {
	if u.panel == "guide" {
		u.guide.close()
	}
	if u.panel == "patches" {
		u.patches.request.stop()
		u.patches = patchView{cache: u.patches.cache}
	}
	if u.panel == "archives" {
		u.records.read.stop()
		u.records = archiveView{}
		u.timer(archiveTimer, 0)
	}
	if u.panel == "scan" && u.a.login != nil {
		u.a.backend.Event("login-cancelled")
		u.a.closeLogin()
	}
	if u.panel != "" {
		u.destroyEdits()
	}
	u.cancelPanel()
	u.closeResults()
	u.panel, u.focusNext = "", ""
	u.drawer = false
	u.scrollPanel = 0
	u.redraw()
}
func (u *nativeUI) openScan() { u.startLogin(u.loginTarget) }

func (u *nativeUI) startLogin(target *store.Player) {
	if !supportsScan {
		u.openManual()
		u.loginTarget = target
		return
	}
	u.openLoginPanel("scan")
	u.loginTarget = target
	u.scanStage = "waiting"
	u.a.openLogin()
}
func (u *nativeUI) toast(s string) {
	u.notice = s
	u.timer(toastTimer, 3100)
	u.redraw()
}

func (u *nativeUI) refreshLibrary() {
	u.libSeq++
	seq := u.libSeq
	u.fetch(u.ctx, "library", api.Input{}, func(data any, err error) {
		if seq != u.libSeq {
			return
		}
		if err != nil {
			u.toast(err.Error())
			return
		}
		u.lib = data.(store.Library)
		u.redraw()
	})
}
func (u *nativeUI) annotate(note string, favorite, closeNote bool) {
	if u.annotating || u.profile == nil {
		return
	}
	id := u.profile.Player.ID
	u.annotating = true
	panelID := u.panelID
	u.fetch(u.ctx, "annotate", api.Input{ID: id, Note: note, Favorite: favorite}, func(data any, err error) {
		u.annotating = false
		if err != nil {
			u.toast(err.Error())
			return
		}
		update := func(p *dashen.Profile) {
			if p != nil && p.Player.ID == id {
				p.Player.Note = strings.TrimSpace(note)
				p.Player.Favorite = favorite
			}
		}
		update(u.profile)
		for _, page := range u.stack {
			update(page.profile)
		}
		u.libSeq++
		u.lib = data.(store.Library)
		if closeNote && panelID == u.panelID {
			u.closePanels()
		}
		u.redraw()
	})
}
func (u *nativeUI) favorite() {
	if u.profile != nil {
		p := u.profile.Player
		u.annotate(p.Note, !p.Favorite, false)
	}
}
func (u *nativeUI) forget(id string) {
	if id == "" && !u.confirm("清空最近查询", "只清空最近查询，保留收藏、备注和本地玩家索引。") {
		return
	}
	u.fetch(u.ctx, "history", api.Input{ID: id}, func(data any, err error) {
		if err != nil {
			u.toast(err.Error())
			return
		}
		u.libSeq++
		u.lib = data.(store.Library)
		u.redraw()
	})
}
func (u *nativeUI) purge() {
	if u.panelBusy || !u.confirm("清空玩家索引", "删除全部收藏、备注、查询历史和同局索引。战绩档案和登录状态保留。此操作无法撤销。") {
		return
	}
	id := u.panelID
	u.panelBusy = true
	u.fetch(u.ctx, "clear", api.Input{Confirm: true}, func(data any, err error) {
		if u.panelID == id {
			u.panelBusy = false
		}
		if err != nil {
			u.toast(err.Error())
			return
		}
		u.libSeq++
		u.lib = data.(store.Library)
		u.resetReports()
		if u.panelID == id {
			u.panelFeedback("已清空玩家索引，战绩档案保留。", false)
		} else {
			u.redraw()
		}
	})
}
func (u *nativeUI) logout() {
	if !u.confirm("退出登录", "将删除本机战绩授权。收藏、备注和查询记录会保留。") {
		return
	}
	u.fetch(u.ctx, "logout", api.Input{}, func(_ any, err error) {
		u.resetReports()
		u.readSession()
		u.closePanels()
		u.clearQuery()
		if err != nil {
			u.toast(err.Error())
			return
		}
		u.toast("已退出登录")
	})
}

// Apply each change to the latest committed settings, including rapid toggles.
func (u *nativeUI) savePrefs(change func(*config.Settings), done func(error)) {
	job := func() {
		next := u.a.prefs
		change(&next)
		u.saving = true
		u.fetch(u.ctx, "settings", api.Input{Settings: next}, func(_ any, err error) {
			u.applyTheme()
			if done != nil {
				done(err)
			} else if err != nil {
				u.toast(err.Error())
			}
			u.saving = false
			if len(u.pendingPrefs) > 0 {
				f := u.pendingPrefs[0]
				u.pendingPrefs = u.pendingPrefs[1:]
				f()
			}
		})
	}
	if u.saving {
		u.pendingPrefs = append(u.pendingPrefs, job)
	} else {
		job()
	}
}
func (u *nativeUI) cycleTheme() {
	u.savePrefs(func(p *config.Settings) {
		p.Theme = map[string]string{"system": "light", "light": "dark", "dark": "system"}[p.Theme]
	}, nil)
}
