package desktop

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/dashen"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const official = "https://ds.163.com"

//go:embed signin.js
var signInScript string

type loginWindow struct {
	hwnd                uintptr
	view                *browserView
	data                string
	attempt             uint64
	ctx                 context.Context
	cancel              context.CancelFunc
	started             time.Time
	reading, validating bool
	stage               string
	nextAction          string
	epoch               int
	stageAt             time.Time
}
type loginResult struct {
	Status string `json:"status"`
	Role   string `json:"role"`
	Name   string `json:"name"`
	Token  string `json:"token"`
	Event  struct {
		Step   string `json:"step"`
		Result string `json:"result"`
		HTTP   int    `json:"http"`
		Code   int    `json:"code"`
		MS     int    `json:"ms"`
	} `json:"event"`
}

// Keep the website in a separate WebView2 profile and a child HWND clipped to
// the single app window. The header and footer stay under local UI control.
func (a *App) layoutLogin() {
	l := a.login
	if l == nil || l.hwnd == 0 {
		return
	}
	var client Rect
	user.NewProc("GetClientRect").Call(a.hwnd, ptr(&client))
	dpi := dpiOf(a.hwnd)
	w := min(scale(940, dpi), client.Right-2*scale(14, dpi))
	h := min(scale(780, dpi), client.Bottom-2*scale(14, dpi))
	x := (client.Right - w) / 2
	y := (client.Bottom-h)/2 + scale(56, dpi)
	contentH := h - scale(102, dpi)
	if w < 1 || contentH < 1 {
		return
	}
	procSetPos.Call(l.hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(contentH), noActivate)
	l.view.Resize()
}

func (a *App) openLogin() {
	if a.quitting || a.opening {
		return
	}
	if a.login != nil {
		a.layoutLogin()
		a.login.view.Show()
		return
	}
	a.opening = true
	path, err := os.MkdirTemp(a.dir, "signin-")
	if err != nil {
		a.opening = false
		a.notify("login-error", "无法创建隔离登录目录，请检查目录权限")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &loginWindow{view: &browserView{}, attempt: a.backend.BeginLogin(), data: path, ctx: ctx, cancel: cancel, started: time.Now()}
	a.login = l
	l.hwnd = first(user.NewProc("CreateWindowExW").Call(0, ptr(wide(a.class)), ptr(wide("网易大神 · ds.163.com")), 0x56000000, 0, 0, 1, 1, a.hwnd, 0, a.instance, 0))
	a.layoutLogin()
	if l.hwnd == 0 {
		a.closeLogin()
		a.notify("login-error", "无法创建登录面板")
		return
	}
	l.view.create(l.hwnd, path, func(ok bool) {
		a.post(func() {
			if a.login != l || a.quitting {
				return
			}
			a.opening = false
			if !ok || !secureView(l.view, official) {
				a.backend.Log.Record("login-panel", "failed", 0, 0, 0)
				a.closeLogin()
				a.notify("login-error", "登录面板无法启动，请改用手动凭据")
				return
			}
			if a.login != l {
				return
			}
			a.layoutLogin()
			l.view.Show()
			a.observeLoginResponses(l)
			l.view.Navigate(official + "/")
			l.view.Focus()
			user.NewProc("SetTimer").Call(l.hwnd, 1, 900, 0)
			a.backend.Event("login-panel")
			l.stageAt = time.Now()
		})
	})
}

func (a *App) loginAction(name string) error {
	l := a.login
	if l == nil || a.opening || l.validating {
		return errors.New("登录面板正在准备，请稍后再试")
	}
	if l.stage == "authorizing" || l.stage == "approved" {
		return errors.New("正在核对战网角色，请稍候")
	}
	l.started = time.Now()
	a.backend.Event(name)
	if name == "qr-refresh" {
		l.epoch++
		l.stage = ""
		l.nextAction = ""
		l.reading = false
		l.stageAt = l.started
		l.view.Navigate(official + "/")
		a.notify("login-status", "waiting")
	} else {
		l.nextAction = name
		a.pollLogin()
	}
	return nil
}

func (a *App) closeLogin() {
	l := a.login
	if l == nil {
		return
	}
	a.login = nil
	a.opening = false
	l.cancel()
	a.backend.CancelLogin(l.attempt)
	if l.hwnd != 0 {
		user.NewProc("KillTimer").Call(l.hwnd, 1)
	}
	process := processHandle(l.view)
	closeView(l.view)
	if l.hwnd != 0 {
		procDestroy.Call(l.hwnd)
	}
	a.cleanup.Add(1)
	go func() { defer a.cleanup.Done(); waitClosed(process); discardProfile(a.dir, l.data) }()
}
func discardProfile(dir, path string) {
	// Only the exact random child created for this sign-in may be removed.
	root, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	full, err := filepath.Abs(path)
	if err != nil || filepath.Dir(full) != root || !strings.HasPrefix(filepath.Base(full), "signin-") {
		return
	}
	for i := 0; i < 20; i++ {
		info, e := os.Lstat(full)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return
		}
		if os.RemoveAll(full) == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
func (a *App) pollLogin() {
	l := a.login
	if l == nil || l.reading || l.validating {
		return
	}
	if time.Since(l.started) > 5*time.Minute {
		a.closeLogin()
		a.notify("login-error", "扫码等待超时，请重新扫码")
		a.backend.Event("login-timeout")
		return
	}
	l.reading = true
	epoch := l.epoch
	script := signInScript
	if l.nextAction == "check-roles" {
		script = `window[Symbol.for("owcn.report.dialog")]?.("check-roles")`
		l.nextAction = ""
	}
	ok := readScript(l.view, official, script, func(raw string) {
		var msg loginResult
		if len(raw) > 16384 || json.Unmarshal([]byte(raw), &msg) != nil {
			msg.Status = "waiting"
		}
		a.post(func() {
			if a.login != l || epoch != l.epoch {
				return
			}
			l.reading = false
			if ev := msg.Event; ev.Step == "roles" || ev.Step == "authorize" {
				a.backend.Log.Record(ev.Step, ev.Result, ev.HTTP, ev.Code, time.Duration(ev.MS)*time.Millisecond)
			}
			if l.stage != msg.Status {
				l.stage = msg.Status
				switch msg.Status {
				case "waiting", "sign-in", "choose", "approved", "unbound", "retry", "unavailable", "authorizing", "qr-ready", "qr-expired", "qr-missing", "qr-blocked", "qr-rejected", "qr-scanned", "qr-stalled":
					outcome := "ok"
					switch msg.Status {
					case "sign-in", "waiting", "authorizing":
						outcome = "waiting"
					case "qr-expired":
						outcome = "expired"
					case "unbound", "retry", "unavailable", "qr-rejected", "qr-missing", "qr-blocked", "qr-stalled":
						outcome = "warning"
					}
					a.backend.Log.Record(msg.Status, outcome, 0, 0, time.Since(l.stageAt))
					l.stageAt = time.Now()
					a.backend.Event(msg.Status)
					a.notify("login-status", msg.Status)
				}
			}
			if msg.Status != "approved" {
				return
			}
			c, err := auth.Parse(msg.Role, msg.Token)
			if err != nil || len(msg.Name) > 256 {
				a.closeLogin()
				a.notify("login-error", "授权结果不完整，请重新扫码")
				return
			}
			c.Name = msg.Name
			l.validating = true
			go func() {
				err := a.backend.Login(l.ctx, l.attempt, c)
				a.post(func() {
					if a.login != l {
						return
					}
					a.closeLogin()
					a.show(false)
					if err != nil {
						switch {
						case errors.Is(err, dashen.ErrNetwork):
							a.backend.Event("validation-offline")
						case errors.Is(err, dashen.ErrExpired):
							a.backend.Event("validation-expired")
						case errors.Is(err, dashen.ErrEmpty):
							a.backend.Event("validation-empty")
						default:
							a.backend.Event("validation-failed")
						}
						a.notify("login-error", err.Error())
						return
					}
					a.notify("signed-in", "登录成功")
				})
			}()
		})
	})
	if !ok {
		l.reading = false
		if time.Since(l.started) > 20*time.Second && l.stage == "" {
			l.stage = "unavailable"
			a.backend.Event("unavailable")
			a.closeLogin()
			a.notify("login-error", "官网暂时无法打开，可改用手动凭据")
		}
	}
}

// Enabled only for a user-initiated local check. This file never receives URLs,
// identities, API responses or error texts. A normal launch creates no record.
func verificationLog(dir string) func(string) {
	path := filepath.Join(dir, "check-progress.txt")
	_ = os.WriteFile(path, nil, 0600)
	var mu sync.Mutex
	return func(event string) {
		switch event {
		case "window", "ready", "login-window", "waiting", "sign-in", "choose", "authorizing", "approved", "unbound", "retry", "unavailable", "signed-in", "profile", "matches", "detail", "login-timeout", "validation-offline", "validation-expired", "validation-empty", "validation-failed", "profile-failed", "matches-failed", "detail-failed", "matches-empty", "login-cancelled":
		case "starting", "index-ready", "index-open", "path-unavailable", "access-denied", "login-panel":
		case "qr-ready", "qr-expired", "qr-missing", "qr-blocked", "qr-rejected", "qr-scanned", "qr-stalled", "qr-refresh", "check-roles":
		default:
			if !strings.HasPrefix(event, "sqlite-") {
				return
			}
			if _, e := strconv.Atoi(strings.TrimPrefix(event, "sqlite-")); e != nil {
				return
			}
		}
		mu.Lock()
		defer mu.Unlock()
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return
		}
		defer f.Close()
		_, _ = f.WriteString(time.Now().Format("15:04:05") + " " + event + "\n")
	}
}
