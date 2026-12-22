package desktop

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/web"
)

func nativeRun(t *testing.T, files fs.FS, tr http.RoundTripper, steps func(*App) error, initial ...config.Settings) {
	t.Helper()
	if !supportsScan && files != nil {
		t.Skip("纯原生构建不运行旧版 WebView2 对照测试")
	}
	if os.Getenv("OW_TEST_NATIVE") != "1" {
		t.Skip("需要交互式 Windows 桌面")
	}
	a := &App{class: "OWCN.Tests." + t.Name(), dir: t.TempDir()}
	if len(initial) > 0 {
		if err := config.Save(filepath.Join(a.dir, "settings.json"), initial[0]); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	var browser windows.Handle
	a.onReady = func() {
		if v, ok := a.main.(*referenceView); ok {
			browser = processHandle(v.browserView)
		}
		go func() {
			e := steps(a)
			done <- e
			a.post(a.quit)
		}()
	}
	timer := time.AfterFunc(45*time.Second, func() {
		h := first(user.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(a.class))), uintptr(unsafe.Pointer(wide(productTitle)))))
		if h != 0 {
			procPost.Call(h, wmClose, 0, 0)
		}
	})
	defer timer.Stop()
	var content windowContent = &nativeUI{}
	if files != nil {
		content = &referenceView{assets: files}
	}
	err := a.run(content, tr, func(stage string) { t.Log("阶段", stage) })
	waitClosed(browser)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未完成交互测试")
	}
}

// Tests that intentionally close the last window must observe the shutdown
// before nativeRun's own cleanup is allowed to quit the application.
func waitForWindowExit(a *App) error {
	select {
	case <-a.done:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("关闭后程序仍在运行")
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

func TestHotkeyConflict(t *testing.T) {
	if os.Getenv("OW_TEST_NATIVE") != "1" {
		t.Skip("需要交互式 Windows 桌面")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := config.Default()
	p.MainKey, p.MiniKey = "Ctrl+Alt+Shift+F10", "Ctrl+Alt+Shift+F11"
	reserve := func(id uintptr, hotkey string) bool {
		key, e := config.ParseKey(hotkey)
		return e == nil && first(procRegisterKey.Call(0, id, uintptr(key.Mods|0x4000), uintptr(key.Key))) != 0
	}
	if !reserve(81, p.MainKey) {
		t.Skip("测试用的主热键已被其他程序占用")
	}
	defer procUnregisterKey.Call(0, 81)
	if !reserve(82, p.MiniKey) {
		t.Skip("测试用的小窗热键已被其他程序占用")
	}
	procUnregisterKey.Call(0, 82)
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		if err := runSteps(a, "click:theme", "wait:document.documentElement.dataset.theme==='light'", "click:settings"); err != nil {
			return err
		}
		stored := config.Load(filepath.Join(a.dir, "settings.json"))
		if stored.MainKey != p.MainKey || stored.MiniKey != p.MiniKey {
			return errors.New("切换主题覆盖了用户已保存的热键")
		}
		if err := onUI(a, func() error {
			if reserve(82, p.MiniKey) {
				procUnregisterKey.Call(0, 82)
				return errors.New("可用的小窗热键也被停用")
			}
			return nil
		}); err != nil {
			return err
		}
		if err := runSteps(a, "assert:document.querySelector('#keyMain').value==='Ctrl+Alt+Shift+F10' && document.querySelector('#keyMini').value==='Ctrl+Alt+Shift+F11'", "assert:document.querySelector('#panel').textContent.includes('主窗热键')"); err != nil {
			return err
		}
		if err := onUI(a, func() error { procUnregisterKey.Call(0, 81); return nil }); err != nil {
			return err
		}
		return runSteps(a, "js:document.querySelector('#settingsForm').requestSubmit()", "wait:!document.querySelector('#panel').open", "click:settings", "assert:!document.querySelector('#panel').textContent.includes('主窗热键')")
	}, p)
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
