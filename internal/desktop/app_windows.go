package desktop

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

type windowContent interface {
	start(*App) error
	notify(string, string)
	close()
	Resize()
	NotifyParentWindowPositionChanged()
	Focus()
	Show()
	Hide()
}

func (a *App) display() {
	a.trayIcon(false)
	a.register(a.prefs)
	if issue := a.hotkeyIssue(); issue != "" {
		a.startupNotice = issue
	}
	a.show(false)
	a.backend.Event("window")
}

func (a *App) markReady() {
	a.ready = true
	a.notify("view", "")
	if a.startupNotice != "" {
		a.notify("warn", a.startupNotice)
		a.startupNotice = ""
	}
	a.backend.Event("ready")
	if f := a.onReady; f != nil {
		a.onReady = nil
		a.post(f)
	}
}

type App struct {
	class, dir                                string
	hwnd, instance, icon, taskbar             uintptr
	main                                      windowContent
	login                                     *loginWindow
	mini, pin, tray, quitting, ready, opening bool
	placing                                   bool
	maximized, minimized, dark                bool
	place                                     placements
	prefs                                     config.Settings
	activeKeys                                [2]string
	backend                                   *api.Server
	publicTransport                           http.RoundTripper
	catalog                                   *dashen.Catalog
	debug                                     bool // launch-only, never persisted or enabled over IPC
	queue                                     chan func()
	done                                      chan struct{}
	onReady                                   func()
	startupNotice                             string
	cleanup                                   sync.WaitGroup
}

var running *App // STA-owned. Only one message loop exists in a process.

func Launch(verify, debug bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m, e := windows.CreateMutex(nil, false, wide("Local\\OWCNStats.1"))
	if m != 0 {
		defer windows.CloseHandle(m)
	}
	if errors.Is(e, windows.ERROR_ALREADY_EXISTS) {
		if debug {
			alert("请先在设置中退出已运行的飞天小鱿，再使用 --debug 启动。")
			return
		}
		for i := 0; i < 30; i++ {
			h := first(user.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(className))), uintptr(unsafe.Pointer(wide(productTitle)))))
			if h != 0 {
				procPost.Call(h, wmWake, 0, 0)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		return
	}
	if e != nil {
		alert("未能建立单实例锁")
		return
	}
	dir, e := config.Directory()
	if e != nil {
		alert("无法打开本地数据目录")
		return
	}
	a := &App{dir: dir, class: className, debug: debug}
	var observe func(string)
	if verify {
		observe = verificationLog(dir)
		observe("starting")
		a.onReady = func() { a.notify("open-login", "") }
	}
	if e := a.run(&nativeUI{}, nil, observe); e != nil {
		alert(e.Error())
	}
}

func (a *App) run(content windowContent, tr http.RoundTripper, observe func(string)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, 2); err == nil {
		defer windows.CoUninitialize()
	}
	user.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	a.main = content
	a.publicTransport = tr
	running = a
	defer func() { running = nil }()
	a.queue = make(chan func(), 64)
	a.done = make(chan struct{})
	a.taskbar = first(user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated")))))
	if !a.registerClass() {
		return errors.New("无法创建窗口类")
	}
	defer func() { user.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(wide(a.class))), a.instance) }()
	db, issue, e := store.OpenDesktop(a.dir)
	if issue != "" {
		a.startupNotice = "本地索引不可用（" + issue + "），本次收藏和历史只在退出前有效。原文件未改动。"
		if observe != nil {
			observe(issue)
		}
	} else if observe != nil {
		observe("index-ready")
	}
	if e != nil {
		return errors.New("无法创建玩家索引（" + issue + "）。\n" + e.Error())
	}
	defer db.Close()
	// A damaged or inaccessible archive must not prevent online use.
	profiles, archiveErr := archive.Open(filepath.Join(a.dir, "profiles.db"))
	if archiveErr == nil {
		defer profiles.Close()
	}
	defer a.cleanup.Wait()
	directory := dashen.NewCatalog()
	a.catalog = directory
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.backend = api.New(a.dir, db, directory, tr, a.command)
	a.backend.SetArchive(profiles)
	a.backend.IndexIssue = issue
	if issue == "" {
		a.backend.Log.Record("index", "ok", 0, 0, 0)
	} else {
		a.backend.Log.Record("index", "warning", 0, 0, 0)
	}
	if tr == nil {
		a.cleanup.Add(1)
		go func() {
			defer a.cleanup.Done()
			start := time.Now()
			e := directory.Refresh(ctx, filepath.Join(a.dir, "dict_cache.json"), nil)
			a.backend.Log.Record("dictionary", dashen.Outcome(e), 0, 0, time.Since(start))
		}()
	}
	a.backend.Observe = observe
	a.prefs = a.backend.Settings()
	a.loadPosition()
	a.hwnd = a.create(productTitle, destination(a.place.Main, false, Rect{0, 0, 1, 1}))
	if a.hwnd == 0 {
		return errors.New("无法创建飞天小鱿窗口")
	}
	defer func() {
		if !a.quitting {
			a.quit()
		}
	}()
	if err := content.start(a); err != nil {
		return err
	}
	// DispatchMessage may re-enter Go, where the goroutine stack can move.
	// Keep the conversion in each syscall so the MSG stays at a stable address.
	var msg winMessage
	for {
		r := first(procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0))
		if int32(r) <= 0 {
			break
		}
		if ui, ok := a.main.(*nativeUI); ok && ui.key(&msg) {
			continue
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}

func (a *App) post(fn func()) bool {
	select {
	case <-a.done:
		return false
	case a.queue <- fn:
		return first(procPost.Call(a.hwnd, wmDispatch, 0, 0)) != 0
	default:
		return false
	}
}

// A worker may wait for a slot without stalling the UI. Dropping a completion
// when the queue is full would leave its button disabled indefinitely.
func (a *App) postWorker(ctx context.Context, fn func()) {
	select {
	case <-ctx.Done():
	case <-a.done:
	case a.queue <- fn:
		procPost.Call(a.hwnd, wmDispatch, 0, 0)
	}
}

func (a *App) command(ctx context.Context, action string, p config.Settings) error {
	result := make(chan error, 1)
	ok := a.post(func() {
		if ctx.Err() != nil || a.quitting {
			result <- errors.New("操作已取消")
			return
		}
		var err error
		switch action {
		case "ready":
			a.markReady()
		case "settings":
			err = a.changeSettings(p)
		case "light", "dark":
			a.background(action == "dark")
		case "main":
			a.show(false)
		case "mini":
			a.show(true)
		case "hide":
			a.hide()
		case "minimize":
			a.minimize()
		case "maximize":
			a.toggleMaximize()
		case "close":
			a.requestClose()
		case "pin":
			a.pin = !a.pin
			a.applyTop()
			a.notify("view", "")
		case "login":
			a.post(func() { a.openLogin() })
		case "cancel-login":
			if a.login != nil {
				a.backend.Event("login-cancelled")
			}
			a.closeLogin()
		case "qr-refresh", "check-roles":
			err = a.loginAction(action)
		case "exit":
			a.post(func() { a.quit() })
		default:
			if mode, found := sizing[action]; found {
				a.moveOrResize(mode)
			} else {
				err = errors.New("不支持此窗口操作")
			}
		}
		result <- err
	})
	if !ok {
		return errors.New("窗口繁忙，请稍后再试")
	}
	select {
	case e := <-result:
		return e
	case <-ctx.Done():
		return errors.New("操作超时")
	case <-a.done:
		return errors.New("窗口已关闭")
	}
}
func (a *App) notify(kind, message string) {
	if !a.ready || a.quitting {
		return
	}
	a.main.notify(kind, message)
}
func (a *App) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	if a.backend != nil {
		a.backend.Event("shutdown")
	}
	close(a.done)
	a.persistPosition()
	a.closeLogin()
	a.unregister()
	if a.tray {
		a.trayIcon(true)
	}
	a.main.close()
	procDestroy.Call(a.hwnd)
	user.NewProc("PostQuitMessage").Call(0)
}

func windowProc(h uintptr, msg uint32, w, l uintptr) uintptr {
	a := running
	if a == nil || h == 0 {
		return first(procDef.Call(h, uintptr(msg), w, l))
	}
	isMain := h == a.hwnd
	// CreateWindowEx sends WM_NCCALCSIZE before it returns the main HWND.
	if msg == wmNCCalcSize && (isMain || a.hwnd == 0) {
		return 0
	}
	isLogin := a.login != nil && a.login.hwnd == h
	if !isMain && !isLogin {
		return first(procDef.Call(h, uintptr(msg), w, l))
	}
	if ui, ok := a.main.(*nativeUI); ok && ui.a != nil && !a.quitting && mouseBack(msg, w, l) {
		ui.goBack()
		return 1
	}
	if ui, ok := a.main.(*nativeUI); isMain && ok && ui.a != nil && !a.quitting {
		if !a.mini {
			if result, handled := ui.frameMessage(msg, w, l); handled {
				return result
			}
		}
		if result, handled := ui.message(msg, w, l); handled {
			return result
		}
	}
	var v interface {
		Resize()
		NotifyParentWindowPositionChanged()
		Focus()
	} = a.main
	if isLogin {
		v = a.login.view
	}
	switch msg {
	case wmClose:
		if isLogin {
			a.closeLogin()
			a.backend.Event("login-cancelled")
			a.notify("cancel", "已关闭扫码窗口，可以重新扫码或手动登录")
			return 0
		}
		a.quit()
		return 0
	case wmMinMax:
		if l != 0 {
			m := (*minMaxInfo)(address(l))
			mw, mh := minimum(isMain && a.mini)
			dpi := dpiOf(h)
			m.MinTrack = point{scale(mw, dpi), scale(mh, dpi)}
			if isMain && !a.mini {
				info := screenInfo(first(user.NewProc("MonitorFromWindow").Call(h, 2)))
				m.MaxPosition = point{info.Work.Left - info.Screen.Left, info.Work.Top - info.Screen.Top}
				m.MaxSize = point{info.Work.Right - info.Work.Left, info.Work.Bottom - info.Work.Top}
			}
		}
		return 0
	case wmDPI:
		// SetWindowPos sends WM_DPICHANGED synchronously. A programmatic
		// placement already includes the destination scale.
		if l != 0 && !a.placing {
			r := *(*Rect)(address(l))
			work, _ := monitorFor(r)
			width, height := min(r.Right-r.Left, work.Right-work.Left), min(r.Bottom-r.Top, work.Bottom-work.Top)
			r.Left = max(work.Left, min(r.Left, work.Right-width))
			r.Top = max(work.Top, min(r.Top, work.Bottom-height))
			r.Right, r.Bottom = r.Left+width, r.Top+height
			relocate(h, r, 0)
		}
		if v != nil {
			v.Resize()
		}
		if isMain {
			a.setWindowIcons()
			if a.ready {
				a.trayIcon(false)
			}
			a.applyFrame()
			if a.login != nil && a.login.hwnd != 0 {
				a.layoutLogin()
			}
		}
		return 0
	case wmDisplayChange:
		if isMain && first(procIsIconic.Call(h)) == 0 && first(procIsZoomed.Call(h)) == 0 {
			a.rememberPosition()
			relocate(h, destination(*a.currentPlacement(), a.mini, bounds(h)), 0)
		}
		return 0
	case wmMove:
		if v != nil {
			v.NotifyParentWindowPositionChanged()
		}
		if isMain && a.login != nil && a.login.view != nil {
			a.login.view.NotifyParentWindowPositionChanged()
		}
	case wmSize:
		// A minimized HWND still reports as visible. Pause the mini window's
		// animation and paging until a restore, including via the taskbar.
		if isMain && a.minimized != (w == 1) {
			a.minimized = w == 1
			if a.mini && a.main != nil {
				if a.minimized {
					a.main.Hide()
				} else {
					a.main.Show()
				}
			}
		}
		if isMain && w != 1 && a.maximized != (w == 2) {
			a.maximized = w == 2
			a.applyFrame()
			a.notify("view", "")
		}
		if v != nil {
			v.Resize()
		}
		if isMain && a.login != nil && a.login.hwnd != 0 && w != 1 {
			a.layoutLogin()
		}
		return 0
	case wmFocus:
		if v != nil {
			v.Focus()
		}
		return 0
	case wmTimer:
		if isLogin && w == 1 {
			a.pollLogin()
		}
		return 0
	case wmDispatch:
		select {
		case fn := <-a.queue:
			fn()
		default:
		}
		return 0
	case wmWake:
		// A normal relaunch must never reveal an existing debug view.
		if a.debug {
			a.debug = false
			if ui, ok := a.main.(*nativeUI); ok && ui.a != nil {
				ui.disableDebug()
			}
		}
		if a.ready {
			a.show(false)
		}
		return 0
	case wmTray:
		if l == 0x202 {
			a.toggle(a.mini)
		} else if l == 0x205 {
			a.menu()
		}
		return 0
	case wmHotkey:
		if w == 1 {
			a.toggle(false)
		} else if w == 2 {
			if a.mini && shown(h) && first(procIsIconic.Call(h)) == 0 {
				a.show(false)
			} else {
				a.show(true)
			}
		}
		return 0
	}
	if isMain && uintptr(msg) == a.taskbar && a.taskbar != 0 {
		a.trayIcon(false)
		return 0
	}
	return first(procDef.Call(h, uintptr(msg), w, l))
}
