package desktop

import (
	"errors"
	"golang.org/x/sys/windows"
	"io/fs"
	"net/http"
	"os"
	"testing"
	"testing/fstest"
	"time"
)

func nativeRun(t *testing.T, files fs.FS, tr http.RoundTripper, steps func(*App) error) {
	t.Helper()
	if os.Getenv("OW_TEST_NATIVE") != "1" {
		t.Skip("需要交互式 Windows 桌面")
	}
	a := &App{class: "OWCN.Tests." + t.Name(), dir: t.TempDir()}
	done := make(chan error, 1)
	var browser windows.Handle
	a.onReady = func() {
		browser = processHandle(a.main)
		go func() {
			e := steps(a)
			done <- e
			a.post(a.quit)
		}()
	}
	timer := time.AfterFunc(45*time.Second, func() {
		h := first(user.NewProc("FindWindowW").Call(ptr(wide(a.class)), ptr(wide(productTitle))))
		if h != 0 {
			procPost.Call(h, wmClose, 0, 0)
		}
	})
	defer timer.Stop()
	err := a.run(files, tr, func(stage string) { t.Log("阶段", stage) })
	waitClosed(browser)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	default:
		t.Fatal("未完成交互测试")
	}
}

func onUI(a *App, fn func() error) error {
	ch := make(chan error, 1)
	if !a.post(func() { ch <- fn() }) {
		return errors.New("派发失败")
	}
	select {
	case err := <-ch:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("界面超时")
	}
}

func TestHostBoot(t *testing.T) {
	files := fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html><meta charset="utf-8"><title>窗口验证</title><body>窗口验证<script src="/boot.js"></script></body></html>`)},
		"boot.js":    {Data: []byte(`fetch('/api/window',{method:'POST',headers:{'Content-Type':'application/json','X-App-Token':window.__appKey},body:'{"action":"ready"}'})`)},
	}
	nativeRun(t, files, http.DefaultTransport, func(a *App) error {
		return onUI(a, func() error {
			if !a.tray || !shown(a.hwnd) {
				return errors.New("窗口或托盘不可见")
			}
			if a.prefs.MiniKey != "" || a.prefs.MainKey != "" {
				return errors.New("热键默认开启")
			}
			t.Log("主窗", bounds(a.hwnd), "DPI", dpiOf(a.hwnd))
			a.show(true)
			r := bounds(a.hwnd)
			t.Log("小窗", r, "DPI", dpiOf(a.hwnd))
			if !a.mini || !shown(a.hwnd) || r.Right-r.Left != scale(360, dpiOf(a.hwnd)) {
				return errors.New("窗口切换失败")
			}
			a.hide()
			if shown(a.hwnd) {
				return errors.New("未隐藏")
			}
			a.show(false)
			if !shown(a.hwnd) || a.mini {
				return errors.New("未恢复主窗")
			}
			procPost.Call(a.hwnd, wmWake, 0, 0)
			t.Log("UI 线程", windows.GetCurrentThreadId())
			return nil
		})
	})
}
