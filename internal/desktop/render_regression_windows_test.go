// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"strings"
	"testing"
	"unsafe"

	"ow-cn-stats-tool/internal/dashen"
)

// A preview is never the current online selection. A live action attached to
// it could operate on a different report after drawWithPreview returns.
func TestMiniPreviewIsReadOnly(t *testing.T) {
	u := iconCanvas(t)
	u.profile = reportProfile("test")
	u.previewing = true
	u.mode, u.recentMode = "sport", "sport"
	u.drawMiniPlayer(360, 250, miniFrame{})
	u.drawMiniRecent(360, 120, 100, []dashen.Match{{ID: "archived"}}, miniFrame{reveal: 1})
	for _, hit := range u.hits {
		if hit.run != nil && (hit.id == "favorite" || hit.id == "refresh" || strings.HasPrefix(hit.id, "miniMatch-")) {
			t.Errorf("live action on local preview: %s", hit.id)
		}
	}
}

func TestFallbackIconButtonsVisible(t *testing.T) {
	u := iconCanvas(t)
	pixel := gdi.NewProc("GetPixel")
	for _, icon := range []string{"menu", "search", "quick", "expand", "minimize", "close", "star", "starFill", "refresh", "self", "copy", "settings", "grip", "resize", "opacity", "chevronRight"} {
		u.box(0, 0, 36, 36, 0, u.c.surface)
		u.iconButton("action", icon, "", 0, 0, 36, 36, "plain", 14, func() {})
		visible := false
		for y := 6; y < 30 && !visible; y++ {
			for x := 6; x < 30; x++ {
				if first(pixel.Call(u.dc, uintptr(x), uintptr(y))) != uintptr(u.c.surface) {
					visible = true
					break
				}
			}
		}
		if !visible {
			t.Errorf("GDI fallback is blank for %s", icon)
		}
	}
}

func TestFallbackRoleSelectionTint(t *testing.T) {
	u := iconCanvas(t)
	for _, want := range []colorRef{u.c.ink, u.c.accent, u.c.ink} {
		u.box(0, 0, 26, 26, 0, u.c.surface)
		u.drawRoleTinted("healer", 0, 0, 26, want)
		if got := first(gdi.NewProc("GetPixel").Call(u.dc, 13, 13)); got != uintptr(want) {
			t.Fatalf("support icon center = %#x, want %#x", got, want)
		}
	}
}

func TestWin32IntegratedSearchAndBorder(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		if err := nativeWait(a, "query editor", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			setFocus.Call(a.hwnd)
			user.NewProc("UpdateWindow").Call(a.hwnd)
			before := u.edits["query"].r
			u.focus("query")
			user.NewProc("UpdateWindow").Call(a.hwnd)
			after := u.edits["query"].r
			var border uint32
			hr := first(dwm.NewProc("DwmGetWindowAttribute").Call(a.hwnd, dwmBorderColor, uintptr(unsafe.Pointer(&border)), 4))
			if before != after || (hr == 0 && border != dwmColorNone) {
				return fmt.Errorf("idle/focused editor widths %d/%d, DWM border %#x (HRESULT %#x)", before.Right-before.Left, after.Right-after.Left, border, hr)
			}
			return nil
		})
	})
}

func TestWin32FrameActivationPixels(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		if err := nativeWait(a, "toolbar", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			a.prefs.Theme = "dark"
			u.applyTheme()
			user.NewProc("UpdateWindow").Call(a.hwnd)
			readEdge := func() uintptr {
				dc := first(user.NewProc("GetDC").Call(a.hwnd))
				defer user.NewProc("ReleaseDC").Call(a.hwnd, dc)
				return first(gdi.NewProc("GetPixel").Call(dc, uintptr(u.px(2)), uintptr(u.px(32))))
			}
			before := readEdge()
			if before == 0xffffffff || before != uintptr(u.c.chrome) {
				return fmt.Errorf("toolbar edge missing before activation: %#x", before)
			}
			for _, active := range []uintptr{0, 1} {
				sendMessage.Call(a.hwnd, wmNCActivate, active, 0)
				sendMessage.Call(a.hwnd, wmNCPaint, 1, 0)
				if after := readEdge(); after != before {
					return fmt.Errorf("WM_NCACTIVATE %d repainted client edge %#x as %#x", active, before, after)
				}
			}
			return nil
		})
	})
}

// A stale icon group or a generic Windows fallback can still return a valid
// handle. Check the pixels Windows actually draws for each shipped size.
func TestProductIconArtwork(t *testing.T) {
	instance := first(kernel.NewProc("GetModuleHandleW").Call(0))
	for _, size := range []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256} {
		pixels := hiconToPremulBGRA(newIcon(instance, uintptr(size)), size)
		if len(pixels) != size*size*4 {
			t.Fatalf("cannot read %dpx product icon", size)
		}
		magenta := 0
		left, top, right, bottom := size, size, -1, -1
		for i := 0; i < len(pixels); i += 4 {
			b, g, r, a := int(pixels[i]), int(pixels[i+1]), int(pixels[i+2]), int(pixels[i+3])
			x, y := (i/4)%size, (i/4)/size
			if a > 190 && r > 150 && r > g+45 && b > g+20 {
				magenta++
			}
			if a >= 128 {
				left, top = min(left, x), min(top, y)
				right, bottom = max(right, x), max(bottom, y)
			}
		}
		width, height := right-left+1, bottom-top+1
		if magenta < size*size/5 || min(width, height) < size*7/10 || min(left, top, size-right-1, size-bottom-1) < 1 {
			t.Errorf("%dpx: expected an uncropped magenta squid, bounds=%dx%d magenta pixels=%d", size, width, height, magenta)
		}
	}
}

// The desktop test executable must exercise the same resource as the GUI.
// A generic IDI_APPLICATION fallback is a valid HICON but the wrong brand.
func TestWin32ProductIcons(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		if err := nativeWait(a, "app ready", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			var issues []string
			if first(user.NewProc("LoadImageW").Call(a.instance, 1, 1, 32, 32, 0x8000)) == 0 {
				issues = append(issues, "missing application resource")
			}
			for _, kind := range []uintptr{0, 1} {
				if first(sendMessage.Call(a.hwnd, 0x7f, kind, 0)) == 0 {
					issues = append(issues, fmt.Sprintf("missing WM_GETICON %d", kind))
				}
			}
			r, dpi := bounds(a.hwnd), dpiOf(a.hwnd)
			r.Right, r.Bottom = r.Left+scale(720, dpi), r.Top+scale(520, dpi)
			relocate(a.hwnd, r, 0)
			u.signedIn = true
			u.setPlayer(reportProfile("1"), false)
			u.setPlayer(reportProfile("2"), true)
			u.d2d.releaseBitmaps()
			u.redraw()
			user.NewProc("UpdateWindow").Call(a.hwnd)
			if len(u.d2d.logoBmp) == 0 {
				issues = append(issues, "missing logo in narrow history view")
			}
			if len(issues) != 0 {
				return fmt.Errorf("product icon regression: %s", strings.Join(issues, ", "))
			}
			return nil
		})
	})
}

func TestWin32RecoverMissingTrayIcon(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		return onUI(a, func() error {
			// Simulate the shell losing this test window's entry without a
			// TaskbarCreated message. Do not affect the actual user's icon.
			n := notifyData{Window: a.hwnd, ID: 1}
			n.Size = uint32(unsafe.Sizeof(n))
			shellIcon := shell.NewProc("Shell_NotifyIconW")
			if !a.tray || first(shellIcon.Call(2, uintptr(unsafe.Pointer(&n)))) == 0 {
				return fmt.Errorf("test tray entry not available")
			}
			a.hide()
			if !a.tray || first(shellIcon.Call(1, uintptr(unsafe.Pointer(&n)))) == 0 {
				return fmt.Errorf("window hidden without a tray icon")
			}
			sendMessage.Call(a.hwnd, wmTray, 1, 0x202)
			if !shown(a.hwnd) {
				return fmt.Errorf("tray could not restore the main window")
			}
			return nil
		})
	})
}

func TestD2DFailedFrameDiscardsTarget(t *testing.T) {
	u := iconCanvas(t)
	var d d2dEngine
	defer d.close()
	if !d.beginFrame(u.dc, 32, 32, 96, u.c.bg) {
		t.Fatal("could not initialize Direct2D")
	}
	// An unbalanced clip makes EndDraw fail without any driver changes.
	d.pushClip(0, 0, 16, 16)
	if d.endFrame(u.dc) || d.rt != nil {
		t.Fatal("failed frame retained a broken render target")
	}
	if !d.beginFrame(u.dc, 32, 32, 96, u.c.bg) || !d.endFrame(u.dc) {
		t.Fatal("could not paint a fresh frame after target loss")
	}
}

// Read back the pixels actually rendered after the device resources are
// discarded. A populated bitmap cache alone cannot catch a blank brush.
func TestD2DIconRecovery(t *testing.T) {
	u := iconCanvas(t)
	u.a = &App{instance: first(kernel.NewProc("GetModuleHandleW").Call(0))}
	u.d2d = &d2dEngine{}
	defer u.d2d.close()
	pixel := gdi.NewProc("GetPixel")
	const cell = 36
	const count = 1 + len(roleKeys) + len(rankNames)
	for _, dpi := range []int{96, 144, 96} {
		u.dpi = dpi
		if !u.d2d.beginFrame(u.dc, u.px(count*cell), u.px(cell), dpi, u.c.surface) {
			t.Fatal("cannot begin icon frame")
		}
		u.drawProductIcon(0, 0, cell)
		for i := range roleKeys {
			u.roleIcon(i, (i+1)*cell, 0)
		}
		for i := range rankNames {
			u.rankArt(i, (1+len(roleKeys)+i)*cell, 0, cell)
		}
		if !u.d2d.endFrame(u.dc) {
			t.Fatal("cannot present icon frame")
		}
		for i := 0; i < count; i++ {
			visible := 0
			for y := 2; y < cell; y += 4 {
				for x := 2; x < cell; x += 4 {
					p := first(pixel.Call(u.dc, uintptr(u.px(i*cell+x)), uintptr(u.px(y))))
					if p != 0xffffffff && p != uintptr(u.c.surface) {
						visible++
					}
				}
			}
			if visible < 5 {
				t.Fatalf("icon %d missing at %d DPI", i, dpi)
			}
		}
		u.d2d.dropTarget()
	}
}
