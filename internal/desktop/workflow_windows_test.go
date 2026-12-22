package desktop

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"ow-cn-stats-tool/internal/config"
)

// Exercise the release UI through its Win32 input and paint paths. Only
// mockReports is used. Do not take snapshots of credentials or web content.
func nativeShot(u *nativeUI, name string) error {
	dir := os.Getenv("OW_TEST_SHOTS")
	if dir == "" {
		return nil
	}
	if u.a.login != nil || u.panel == "manual" {
		return errors.New("refusing login capture")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	h := u.a.hwnd
	user.NewProc("RedrawWindow").Call(h, 0, 0, 0x185)
	var r Rect
	user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	dc := first(user.NewProc("GetDC").Call(h))
	defer user.NewProc("ReleaseDC").Call(h, dc)
	mem := first(gdi.NewProc("CreateCompatibleDC").Call(dc))
	defer gdi.NewProc("DeleteDC").Call(mem)
	bmp := first(gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(r.Right), uintptr(r.Bottom)))
	defer deleteObject.Call(bmp)
	old := first(selectObject.Call(mem, bmp))
	gdi.NewProc("BitBlt").Call(mem, 0, 0, uintptr(r.Right), uintptr(r.Bottom), dc, 0, 0, 0xcc0020)
	selectObject.Call(mem, old)
	out := image.NewRGBA(image.Rect(0, 0, int(r.Right), int(r.Bottom)))
	header := avatarHeader{size: 40, width: r.Right, height: -r.Bottom, planes: 1, bits: 32}
	if first(gdi.NewProc("GetDIBits").Call(mem, bmp, 0, uintptr(r.Bottom), uintptr(unsafe.Pointer(&out.Pix[0])), uintptr(unsafe.Pointer(&header)), 0)) != uintptr(r.Bottom) {
		return errors.New("GetDIBits")
	}
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+2], out.Pix[i+3] = out.Pix[i+2], out.Pix[i], 255
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, out)
}

func nativeClick(u *nativeUI, id string) error {
	user.NewProc("UpdateWindow").Call(u.a.hwnd)
	for _, t := range u.hits {
		if t.id != id || t.run == nil {
			continue
		}
		x, y := t.x+t.w/2, t.y+t.h/2
		if u.at(x, y).id != id {
			return fmt.Errorf("%s obscured by %s", id, u.at(x, y).id)
		}
		coords := uintptr(u.px(x)) | uintptr(u.px(y))<<16
		sendMessage.Call(u.a.hwnd, 0x201, 1, coords)
		sendMessage.Call(u.a.hwnd, 0x202, 0, coords)
		return nil
	}
	return fmt.Errorf("missing action %q, panel=%q, page=%d, scroll=%d, error=%s", id, u.panel, u.page, u.scroll, u.reportError)
}

func nativeWait(a *App, what string, ready func(*nativeUI) bool) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		var ok bool
		if e := onUI(a, func() error {
			u := a.main.(*nativeUI)
			user.NewProc("UpdateWindow").Call(a.hwnd)
			ok = ready(u)
			if !ok && time.Now().After(deadline) {
				return fmt.Errorf("timeout %s: panel=%s login=%t rows=%d report=%s status=%s", what, u.panel, u.signedIn, len(u.rows), u.reportError, u.panelMessage)
			}
			return nil
		}); e != nil {
			return e
		}
		if ok {
			return nil
		}
		time.Sleep(time.Millisecond * 25)
	}
}

// A private test desktop has no Explorer notification area. Keep the
// default interactive test strict and opt into the taskbar fallback only
// when explicitly running the suite without a system tray.
func expectTestTray() bool { return os.Getenv("OW_TEST_NO_TRAY") != "1" }

func TestWin32Workflow(t *testing.T) {
	initial := config.Default()
	initial.Theme = "light"
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		shot := func(name string) error { return onUI(a, func() error { return nativeShot(u, name) }) }
		run := func(f func()) error { return onUI(a, func() error { f(); u.redraw(); return nil }) }
		if e := nativeWait(a, "native entry", func(u *nativeUI) bool {
			return u.edits["query"] != nil && u.a.tray == expectTestTray() && shown(a.hwnd)
		}); e != nil {
			return e
		}
		if e := onUI(a, func() error {
			style := first(user.NewProc("GetWindowLongPtrW").Call(a.hwnd, ^uintptr(15)))
			if slices.ContainsFunc(u.hits, func(hit target) bool { return hit.id == "login" }) != supportsScan {
				return errors.New("login options do not match build variant")
			}
			// Keep system menu, resizing, minimize and maximize without WS_CAPTION.
			if style&0xcf0000 != 0x0f0000 || a.login != nil {
				return fmt.Errorf("expected resizable frameless main window, style=%#x, login=%t", style, a.login != nil)
			}
			return nil
		}); e != nil {
			return e
		}
		if e := shot("welcome"); e != nil {
			return e
		}
		if e := click("manual"); e != nil {
			return e
		}
		if e := nativeWait(a, "manual edits", func(u *nativeUI) bool { return u.edits["role"] != nil && u.edits["token"] != nil }); e != nil {
			return e
		}
		if e := run(func() { u.setValue("role", "12345"); u.setValue("token", "fixture") }); e != nil {
			return e
		}
		if e := click("loginSubmit"); e != nil {
			return e
		}
		if e := nativeWait(a, "row enrichment", func(u *nativeUI) bool {
			return len(u.rows) == 9 && !u.rows[8].pending && u.profile != nil && u.profile.Player.ID == "12345" && u.rows[0].FinalHit == "0" && u.rows[3].FinalHit == "" && len(u.rows[0].party) == 1 && len(u.rows[2].party) == 3
		}); e != nil {
			return e
		}
		if e := onUI(a, func() error {
			count := 0
			for _, t := range u.hits {
				if strings.HasPrefix(t.id, "detail-") && t.h == 49 {
					count++
				}
			}
			if u.area.h >= 671 && count < 5 {
				return fmt.Errorf("only %d complete matches visible", count)
			}
			return nil
		}); e != nil {
			return e
		}
		if e := shot("profile"); e != nil {
			return e
		}
		// Starting a refresh and opening a panel in the same UI turn ensures
		// the completion arrives after the new panel has been shown.
		if e := run(func() { u.refresh(); u.openSettings() }); e != nil {
			return e
		}
		if e := nativeWait(a, "late profile keeps panel", func(u *nativeUI) bool {
			return !u.profileBusy && !u.listBusy && u.panel == "settings"
		}); e != nil {
			return e
		}
		if e := click("preferences"); e != nil {
			return e
		}
		if e := click("saveSettings"); e != nil {
			return e
		}
		if e := nativeWait(a, "saved settings", func(u *nativeUI) bool { return !u.saving && u.panel == "settings" }); e != nil {
			return e
		}
		if e := click("panelClose"); e != nil {
			return e
		}
		if e := click("favorite"); e != nil {
			return e
		}
		if e := nativeWait(a, "favorite", func(u *nativeUI) bool { return u.profile.Player.Favorite && len(u.lib.Favorites) == 1 }); e != nil {
			return e
		}
		if e := click("note"); e != nil {
			return e
		}
		if e := nativeWait(a, "edit note", func(u *nativeUI) bool { return u.edits["note"] != nil }); e != nil {
			return e
		}
		if e := run(func() { u.setValue("note", " 常用支援 ") }); e != nil {
			return e
		}
		if e := click("saveNote"); e != nil {
			return e
		}
		if e := nativeWait(a, "note", func(u *nativeUI) bool { return u.panel == "" && u.profile.Player.Note == "常用支援" }); e != nil {
			return e
		}
		if e := run(func() { u.scroll = 300 }); e != nil {
			return e
		}
		if e := shot("list"); e != nil {
			return e
		}
		if e := click("result-胜"); e != nil {
			return e
		}
		if e := run(func() { u.hero = "天使" }); e != nil {
			return e
		}
		if e := click("guide"); e != nil {
			return e
		}
		if e := click("guideBack"); e != nil {
			return e
		}
		if e := nativeWait(a, "guide returns to filtered report", func(u *nativeUI) bool {
			return u.panel == "" && u.edits["query"] != nil && u.result == "胜" && u.hero == "天使" &&
				u.profile != nil && u.profile.Player.ID == "12345"
		}); e != nil {
			return e
		}
		if e := click("detail-0"); e != nil {
			return e
		}
		if e := nativeWait(a, "scoreboard", func(u *nativeUI) bool { return u.detail != nil && len(u.detail.Team) == 5 && len(u.detail.Enemy) == 5 }); e != nil {
			return e
		}
		if e := click("sort-team-finalHit"); e != nil {
			return e
		}
		if e := onUI(a, func() error {
			if u.area.h >= 671 && u.area.w >= 900 && u.maxScroll != 0 {
				return errors.New("5v5 scoreboard does not fit the default window")
			}
			return nil
		}); e != nil {
			return e
		}
		if e := shot("score"); e != nil {
			return e
		}
		if e := click("chain-45678"); e != nil {
			return e
		}
		if e := nativeWait(a, "teammate", func(u *nativeUI) bool { return u.profile.Player.ID == "45678" && !u.listBusy }); e != nil {
			return e
		}
		if e := click("back"); e != nil {
			return e
		}
		if e := nativeWait(a, "restore", func(u *nativeUI) bool {
			return u.detail != nil && u.sortKey == "finalHit" && u.hero == "天使" && u.result == "胜" && u.profile.Player.ID == "12345"
		}); e != nil {
			return e
		}
		if e := click("scoreClose"); e != nil {
			return e
		}
		if e := click("clearMatchFilter"); e != nil {
			return e
		}
		if e := nativeWait(a, "both filters cleared", func(ui *nativeUI) bool { return ui.hero == "" && ui.result == "" }); e != nil {
			return e
		}
		if e := click("settings"); e != nil {
			return e
		}
		if e := click("mini"); e != nil {
			return e
		}
		if e := nativeWait(a, "mini", func(u *nativeUI) bool { return u.a.mini && !u.motion.armed && len(u.miniMatches()) == 3 }); e != nil {
			return e
		}
		if e := shot("mini"); e != nil {
			return e
		}
		if e := click("miniMode-leisure"); e != nil {
			return e
		}
		if e := nativeWait(a, "mini mode", func(u *nativeUI) bool { return u.mode == "leisure" && u.rows[0].pending }); e != nil {
			return e
		}
		if e := click("main"); e != nil {
			return e
		}
		if e := nativeWait(a, "resume rows", func(u *nativeUI) bool { return !u.a.mini && !u.rows[8].pending }); e != nil {
			return e
		}
		if e := run(func() { u.scroll = u.maxScroll }); e != nil {
			return e
		}
		if e := click("next"); e != nil {
			return e
		}
		if e := nativeWait(a, "empty page", func(u *nativeUI) bool { return u.page == 1 && u.end }); e != nil {
			return e
		}
		if e := click("settings"); e != nil {
			return e
		}
		if e := shot("settings"); e != nil {
			return e
		}
		if e := click("logs"); e != nil {
			return e
		}
		if e := nativeWait(a, "logs", func(u *nativeUI) bool { return len(u.logEntries) > 0 }); e != nil {
			return e
		}
		if e := click("log-stats"); e != nil {
			return e
		}
		if e := shot("logs"); e != nil {
			return e
		}
		if e := click("settings"); e != nil {
			return e
		}
		for _, id := range []string{"preferences", "theme-dark", "saveSettings"} {
			if e := click(id); e != nil {
				return e
			}
		}
		if e := nativeWait(a, "theme", func(u *nativeUI) bool { return u.a.dark && !u.saving && u.panel == "settings" }); e != nil {
			return e
		}
		if e := click("panelClose"); e != nil {
			return e
		}
		if e := run(func() {
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
		}); e != nil {
			return e
		}
		if e := click("collapse"); e != nil {
			return e
		}
		if e := nativeWait(a, "narrow drawer", func(u *nativeUI) bool { return u.drawer && u.railWidth > 0 }); e != nil {
			return e
		}
		if e := click("scrim"); e != nil {
			return e
		}
		if e := nativeWait(a, "narrow drawer dismissed", func(u *nativeUI) bool { return !u.drawer && u.railWidth == 0 }); e != nil {
			return e
		}
		if e := shot("narrow"); e != nil {
			return e
		}
		if e := run(func() { u.focus("query"); u.setValue("query", "常用支援") }); e != nil {
			return e
		}
		if e := nativeWait(a, "suggest", func(u *nativeUI) bool { return u.results && len(u.candidates) == 1 && u.candidates[0].ID == "12345" }); e != nil {
			return e
		}
		if e := run(func() { u.key(&winMessage{Msg: 0x100, Hwnd: u.edits["query"].h, W: 40}) }); e != nil {
			return e
		}
		if e := nativeWait(a, "arrow selection", func(u *nativeUI) bool { return u.selected == 0 }); e != nil {
			return e
		}
		if e := run(func() { u.clearQuery(); a.hide(); a.show(false) }); e != nil {
			return e
		}
		entries, err := os.ReadDir(a.dir)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "webview_main" }) {
			return errors.New("created a browser profile for native content")
		}
		return nil
	}, initial)
}

func TestWin32SignInPanel(t *testing.T) {
	if !supportsScan || os.Getenv("OW_TEST_SIGNIN_PAGE") != "1" {
		t.Skip("仅显式测试官网未登录页面")
	}
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		ui := a.main.(*nativeUI)
		if err := onUI(a, func() error { return nativeClick(ui, "login") }); err != nil {
			return err
		}
		for attempt := 0; attempt < 2; attempt++ {
			deadline := time.Now().Add(18 * time.Second)
			for {
				var ready bool
				if e := onUI(a, func() error {
					if a.login == nil || ui.panel != "scan" {
						return errors.New("扫码视图提前关闭")
					}
					ready = ui.scanStage == "qr-ready" && shown(a.login.hwnd) && first(user.NewProc("GetParent").Call(a.login.hwnd)) == a.hwnd
					if !ready && time.Now().After(deadline) {
						return fmt.Errorf("官网未显示有效二维码，阶段 %s", ui.scanStage)
					}
					return nil
				}); e != nil {
					return e
				}
				if ready {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if attempt == 0 {
				if e := onUI(a, func() error { return nativeClick(ui, "qr-refresh") }); e != nil {
					return e
				}
			}
		}
		if e := onUI(a, func() error { return nativeClick(ui, "manual") }); e != nil {
			return e
		}
		return nativeWait(a, "release login view", func(u *nativeUI) bool {
			return u.edits["role"] != nil && u.panel == "manual" && a.login == nil && !a.opening
		})
	})
}
