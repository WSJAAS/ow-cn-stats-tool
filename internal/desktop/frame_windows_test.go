// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"unsafe"

	"ow-cn-stats-tool/internal/config"
)

// WM_NCHITTEST and non-client mouse messages use signed screen coordinates,
// while WM_LBUTTONUP after capture uses coordinates relative to the client.
func frameCoords(x, y int32) uintptr {
	return uintptr(uint16(x)) | uintptr(uint16(y))<<16
}

func checkNativeFrame(u *nativeUI, activate string) error {
	h := u.a.hwnd
	user.NewProc("UpdateWindow").Call(h)
	r := bounds(h)
	var c Rect
	user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&c)))
	if r.Right-r.Left != c.Right || r.Bottom-r.Top != c.Bottom {
		return fmt.Errorf("unexpected non-client frame: window=%+v client=%+v", r, c)
	}
	hit := func(x, y int32) uintptr {
		return first(sendMessage.Call(h, wmNCHitTest, 0, frameCoords(r.Left+x, r.Top+y)))
	}
	if u.a.maximized {
		work, _ := monitorFor(r)
		if r != work {
			return fmt.Errorf("maximized window %+v != work area %+v", r, work)
		}
	}
	// HTLEFT through HTBOTTOMRIGHT. Resizing must stop while maximized.
	mx, my, x2, y2 := c.Right/2, c.Bottom/2, c.Right-2, c.Bottom-2
	for i, p := range []point{{1, my}, {x2, my}, {mx, 1}, {1, 1}, {x2, 1}, {mx, y2}, {1, y2}, {x2, y2}} {
		got := hit(p.X, p.Y)
		if u.a.maximized && got >= 10 && got <= 17 || !u.a.maximized && got != uintptr(10+i) {
			return fmt.Errorf("edge %d at %+v returned %d (maximized=%t)", i, p, got, u.a.maximized)
		}
	}
	want := map[string]uintptr{"windowDrag": htCaption, "windowMax": htMaxButton, "windowMin": htClient, "windowClose": htClient}
	if u.panel == "" {
		for _, id := range []string{"edit-query", "search", "guide", "patches", "settings"} {
			want[id] = htClient
		}
	} else if u.panel == "settings" {
		want["panelClose"] = htClient
	} else if u.panel == "preferences" {
		want["theme-system"] = htClient
		want["settings"] = htClient
	}
	var screen, client uintptr
	for _, t := range u.hits {
		code, needed := want[t.id]
		if !needed {
			continue
		}
		if t.id == "theme-system" {
			if err := checkThemeWidth(u, t.w, themeName("system")); err != nil {
				return err
			}
		}
		x, y := t.x+t.w/2, t.y+t.h/2
		if t.id == "windowDrag" {
			// The drag target can underlay the toolbar's interactive controls.
			for x = t.x + 8; x < t.x+t.w && u.at(x, y).id != t.id; x += 4 {
			}
			if x >= t.x+t.w {
				continue
			}
		}
		px, py := int32(u.px(x)), int32(u.px(y))
		if top, got := u.at(x, y).id, hit(px, py); top != t.id || got != code {
			return fmt.Errorf("target %s covered by %q, hit=%d want=%d", t.id, top, got, code)
		}
		if t.id == activate {
			screen = frameCoords(r.Left+px, r.Top+py)
			client = frameCoords(px, py)
		}
		delete(want, t.id)
	}
	if len(want) > 0 {
		return fmt.Errorf("missing controls %v in %dx%d panel=%q", want, c.Right, c.Bottom, u.panel)
	}
	switch activate {
	case "windowMax":
		sendMessage.Call(h, wmNCLButtonDown, htMaxButton, screen)
		sendMessage.Call(h, 0x202, 0, client)
	case "windowDrag":
		sendMessage.Call(h, wmNCLButtonDblClk, htCaption, screen)
	}
	return nil
}

// Check the font that Windows actually rasterizes, including when the
// monitor running this test has a different scale from the target monitor.
func checkThemeWidth(u *nativeUI, width int, label string) error {
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(0))
	if dc == 0 {
		return errors.New("cannot measure toolbar")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	for _, dpi := range []int{96, 120, 144, 192} {
		c := canvas{dpi: dpi, fonts: u.fonts}
		old := first(selectObject.Call(dc, c.font(13)))
		var size point
		ok := first(gdi.NewProc("GetTextExtentPoint32W").Call(dc, uintptr(unsafe.Pointer(wide(label))), uintptr(len([]rune(label))), uintptr(unsafe.Pointer(&size))))
		selectObject.Call(dc, old)
		if ok == 0 || int(size.X) > c.px(width-4) {
			return fmt.Errorf("%q at %d DPI requires %d pixels, only %d available", label, dpi, size.X, c.px(width-4))
		}
	}
	return nil
}

func TestWin32IntegratedFrame(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		const draft = "未提交的搜索"
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := nativeWait(a, "main toolbar", func(u *nativeUI) bool { return u.edits["query"] != nil && a.tray == expectTestTray() }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := checkNativeFrame(u, ""); err != nil {
				return err
			}
			u.setValue("query", draft)
			r, dpi := bounds(a.hwnd), dpiOf(a.hwnd)
			w, h := minimum(false)
			r.Right, r.Bottom = r.Left+scale(w, dpi), r.Top+scale(h, dpi)
			relocate(a.hwnd, r, 0)
			return nativeShot(u, "frame-narrow")
		}); err != nil {
			return err
		}
		// Exercise both gestures from the restored and maximized state.
		for i, id := range []string{"windowMax", "windowMax", "windowDrag", "windowDrag"} {
			if err := onUI(a, func() error { return checkNativeFrame(u, id) }); err != nil {
				return err
			}
			if err := nativeWait(a, id+" maximize/restore", func(u *nativeUI) bool {
				return a.maximized == (i%2 == 0) && (first(procIsZoomed.Call(a.hwnd)) != 0) == a.maximized && u.value("query") == draft
			}); err != nil {
				return err
			}
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("preferences"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := checkNativeFrame(u, ""); err != nil {
				return err
			}
			u.setValue("keyMain", "Alt+F9")
			return nativeClick(u, "windowMin")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "minimize", func(*nativeUI) bool { return first(procIsIconic.Call(a.hwnd)) != 0 }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			a.show(false)
			if u.panel != "preferences" || u.value("keyMain") != "Alt+F9" {
				return errors.New("minimize lost the settings draft")
			}
			return nativeClick(u, "settings")
		}); err != nil {
			return err
		}
		if err := click("mini"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			user.NewProc("UpdateWindow").Call(a.hwnd)
			for _, hit := range u.hits {
				switch hit.id {
				case "windowMin", "windowMax", "windowClose", "windowDrag":
					return fmt.Errorf("main control %q leaked into mini window", hit.id)
				}
			}
			return nativeClick(u, "main")
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := checkNativeFrame(u, ""); err != nil {
				return err
			}
			if u.value("query") != draft {
				return errors.New("lost search draft when switching windows")
			}
			return nativeClick(u, "windowClose")
		}); err != nil {
			return err
		}
		return waitForWindowExit(a)
	})
}

func TestWin32GuideClose(t *testing.T) {
	legacy := config.Default()
	if err := json.Unmarshal([]byte(`{"exitOnClose":false}`), &legacy); err != nil {
		t.Fatal(err)
	}
	nativeRun(t, nil, &guideFixture{}, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := onUI(a, func() error {
			if err := nativeClick(u, "guide"); err != nil {
				return err
			}
			return nativeClick(u, "windowClose")
		}); err != nil {
			return err
		}
		return waitForWindowExit(a)
	}, legacy)
}

func TestWin32MiniControls(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := onUI(a, func() error {
			a.show(true)
			return nativeClick(u, "miniMin")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "minimized mini", func(*nativeUI) bool {
			return a.mini && shown(a.hwnd) && first(procIsIconic.Call(a.hwnd)) != 0
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			ex := first(user.NewProc("GetWindowLongPtrW").Call(a.hwnd, ^uintptr(19)))
			if ex&0x80 != 0 || ex&0x40000 == 0 {
				return fmt.Errorf("minimized mini is not a taskbar window: %#x", ex)
			}
			procShow.Call(a.hwnd, swRestore)
			if !u.mini || first(procIsIconic.Call(a.hwnd)) != 0 || !shown(a.hwnd) {
				return errors.New("小窗还原失败")
			}
			return nativeClick(u, "miniClose")
		}); err != nil {
			return err
		}
		return waitForWindowExit(a)
	})
}

func TestWin32SystemClose(t *testing.T) {
	for _, mini := range []bool{false, true} {
		t.Run(fmt.Sprintf("mini=%t", mini), func(t *testing.T) {
			nativeRun(t, nil, mockReports{}, func(a *App) error {
				if err := onUI(a, func() error {
					if mini {
						a.show(true)
					}
					// Windows routes Alt+F4 and the taskbar's Close command here.
					procPost.Call(a.hwnd, wmSysCommand, 0xf060, 0) // SC_CLOSE
					return nil
				}); err != nil {
					return err
				}
				return waitForWindowExit(a)
			})
		})
	}
}
