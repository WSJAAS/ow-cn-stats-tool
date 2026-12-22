// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func TestD2DEnginePrimitives(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var eng d2dEngine
	defer eng.close()

	const w, h = 360, 220
	if !eng.beginFrame(0, w, h, 96, rgb(0x0a0f1a)) {
		t.Fatal("Direct2D beginFrame failed")
	}
	eng.drawShadow(16, 16, 328, 188, 10, true, 2)
	eng.fillRoundRect(16, 16, 328, 188, 10, rgb(0x131d31), 1)
	eng.strokeRoundRect(16, 16, 328, 188, 10, 1.25, rgb(0x2a3b60), 1)
	eng.drawTopGlow(24, 16, 312, 1.5, rgb(0xf97316), rgb(0x38bdf8), 0.75)

	eng.fillRoundRectRadial(28, 32, 130, 56, 7, 64, 60, 62, 42, []d2dGradientStop{
		{0, d2dColor(rgb(0x4689de), 0.28)},
		{1, d2dColor(rgb(0x1a2640), 0)},
	})
	eng.strokeRoundRect(28, 32, 130, 56, 7, 1, rgb(0x243556), 1)

	eng.drawArcRing(286, 62, 24, 5, 0.62, rgb(0x223150), 1, rgb(0xf97316), 1)
	eng.drawText(34, 40, 118, 22, 14, true, false, dwriteAlignLeading, rgb(0xf4f7ff), 1, "北港夜航#12567")
	eng.drawText(34, 64, 118, 20, 13, true, true, dwriteAlignLeading, rgb(0x38bdf8), 1, "18 / 8 / 3")
	eng.drawText(254, 50, 64, 24, 12, true, true, dwriteAlignCenter, rgb(0xf4f7ff), 1, "62%")

	for i, name := range []string{"search", "self", "copy", "settings", "expand", "quick", "opacity", "resize", "starFill", "minimize", "close"} {
		eng.drawVectorIcon(name, float32(28+i*28), 120, 18, rgb(0xf97316), 1)
	}

	pix := make([]byte, 4*4*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 0xf8, 0xbd, 0x38, 0xff
	}
	bmp := eng.createBitmap(4, 4, pix)
	if bmp == nil {
		t.Fatal("createBitmap returned nil")
	}
	defer comRelease(bmp)
	if !eng.drawBitmap(bmp, 4, 4, 28, 158, 32, 32, 8) {
		t.Fatal("drawBitmap failed")
	}

	if !eng.endFrame(0) {
		t.Fatal("Direct2D endFrame failed")
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	header := avatarHeader{size: 40, width: w, height: -h, planes: 1, bits: 32}
	if first(gdi.NewProc("GetDIBits").Call(eng.memDC, eng.memBmp, 0, uintptr(h), uintptr(unsafe.Pointer(&out.Pix[0])), uintptr(unsafe.Pointer(&header)), 0)) != uintptr(h) {
		t.Fatal("GetDIBits failed")
	}
	colors := map[uint32]struct{}{}
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+2], out.Pix[i+3] = out.Pix[i+2], out.Pix[i], 255
		c := uint32(out.Pix[i])<<16 | uint32(out.Pix[i+1])<<8 | uint32(out.Pix[i+2])
		colors[c] = struct{}{}
	}
	if len(colors) < 120 {
		t.Fatalf("expected rich anti-aliased shades, got only %d distinct colors", len(colors))
	}
	t.Logf("Direct2D rendered %d distinct anti-aliased colors, monoFont=%q, glyphFont=%q", len(colors), eng.monoFont, eng.glyphFont)
	if dir := os.Getenv("OW_TEST_SHOTS"); dir != "" {
		_ = os.MkdirAll(dir, 0700)
		if f, err := os.Create(filepath.Join(dir, "d2d-smoke.png")); err == nil {
			_ = png.Encode(f, out)
			f.Close()
		}
	}
}

func TestD2DFullViewsAndVisuals(t *testing.T) {
	initial := config.Default()
	initial.Theme = "dark"
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		shot := func(name string) error { return onUI(a, func() error { return nativeShot(u, name) }) }
		setTheme := func(theme string) error {
			return onUI(a, func() error {
				a.prefs.Theme = theme
				u.applyTheme()
				return nil
			})
		}

		if err := nativeWait(a, "welcome ready", func(u *nativeUI) bool { return u.edits["query"] != nil && shown(a.hwnd) }); err != nil {
			return err
		}
		if err := onUI(a, func() error { return checkNativeFrame(u, "") }); err != nil {
			return err
		}
		if err := shot("d2d-welcome-dark"); err != nil {
			return err
		}
		if err := click("manual"); err != nil {
			return err
		}
		if err := nativeWait(a, "manual edits", func(u *nativeUI) bool { return u.edits["role"] != nil && u.edits["token"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.setValue("role", "12345")
			u.setValue("token", "fixture")
			return nativeClick(u, "loginSubmit")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "enriched profile", func(u *nativeUI) bool {
			return len(u.rows) == 9 && !u.rows[8].pending && u.profile != nil && u.profile.Player.ID == "12345"
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			count := 0
			for _, hit := range u.hits {
				if strings.HasPrefix(hit.id, "detail-") && hit.h == 49 {
					count++
				}
			}
			if u.area.h >= 671 && count < 5 {
				return fmt.Errorf("only %d complete 49px matches visible at h=%d", count, u.area.h)
			}
			return nil
		}); err != nil {
			return err
		}
		if err := shot("d2d-profile-dark"); err != nil {
			return err
		}
		if err := setTheme("light"); err != nil {
			return err
		}
		if err := shot("d2d-profile-light"); err != nil {
			return err
		}
		if err := setTheme("dark"); err != nil {
			return err
		}
		if err := click("detail-0"); err != nil {
			return err
		}
		if err := nativeWait(a, "scoreboard", func(u *nativeUI) bool {
			return u.detail != nil && len(u.detail.Team) == 5 && len(u.detail.Enemy) == 5
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if u.area.h >= 671 && u.area.w >= 900 && u.maxScroll != 0 {
				return fmt.Errorf("5v5 scoreboard overflowed default window: maxScroll=%d", u.maxScroll)
			}
			return nil
		}); err != nil {
			return err
		}
		if err := shot("d2d-score-dark"); err != nil {
			return err
		}
		if err := setTheme("light"); err != nil {
			return err
		}
		if err := shot("d2d-score-light"); err != nil {
			return err
		}
		if err := setTheme("dark"); err != nil {
			return err
		}
		if err := click("scoreClose"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("logs"); err != nil {
			return err
		}
		if err := nativeWait(a, "logs", func(u *nativeUI) bool { return len(u.logEntries) > 0 }); err != nil {
			return err
		}
		if err := shot("d2d-logs-dark"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		return onUI(a, func() error {
			if u.d2d == nil || u.d2d.rt == nil {
				return errors.New("Direct2D render target was not initialized")
			}
			return nil
		})
	}, initial)
}

// At minimum width, the history arrow shares its row with the menu, native
// search editor and caption controls. Test the rendered frame after scrolling.
func TestD2DScrolledBackNavigation(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		return onUI(a, func() error {
			u := a.main.(*nativeUI)
			r, dpi := bounds(a.hwnd), dpiOf(a.hwnd)
			w, h := minimum(false)
			r.Right, r.Bottom = r.Left+scale(w, dpi), r.Top+scale(h, dpi)
			relocate(a.hwnd, r, 0)

			players := make([]dashen.Participant, 10)
			for i := range players {
				players[i].Player = store.Player{ID: fmt.Sprint(100 + i), Name: fmt.Sprintf("测试玩家#%04d", 100+i)}
			}
			u.signedIn = true
			u.setPlayer(&dashen.Profile{Player: players[0].Player}, false)
			u.rows = make([]reportRow, 12)
			u.scroll, u.scoreScroll = 64, 48
			u.detail = &dashen.Detail{Team: players[:5], Enemy: players[5:]}
			u.setPlayer(&dashen.Profile{Player: players[1].Player}, true)
			u.rows = make([]reportRow, 12)
			u.redraw()

			checkScrolled := func(id string, offset *int) error {
				user.NewProc("UpdateWindow").Call(a.hwnd)
				u.scrollBy(u.maxScroll)
				if err := checkBackButton(u, id); err != nil {
					return err
				}
				if u.area.w >= 870 || *offset == 0 || *offset != u.maxScroll {
					return fmt.Errorf("%s not at narrow view bottom: width=%d offset=%d/%d", id, u.area.w, *offset, u.maxScroll)
				}
				if u.d2d == nil || u.d2d.rt == nil || u.dc != u.d2d.memDC {
					return fmt.Errorf("%s was not drawn by Direct2D", id)
				}
				for i, want := range []string{"windowClose", "windowMax", "windowMin"} {
					x := u.area.w - i*windowButtonWidth - windowButtonWidth/2
					if got := u.at(x, 28).id; got != want {
						return fmt.Errorf("%s: expected %s, hit %s", id, want, got)
					}
				}
				return nativeShot(u, "d2d-scrolled-"+id)
			}
			if err := checkScrolled("back", &u.scroll); err != nil {
				return err
			}
			if err := checkNativeFrame(u, ""); err != nil {
				return err
			}
			if err := nativeClick(u, "back"); err != nil {
				return err
			}
			if u.detail == nil || u.scoreScroll != 48 || u.drawer {
				return errors.New("history arrow did not restore the scrolled scoreboard")
			}
			if err := checkScrolled("scoreClose", &u.scoreScroll); err != nil {
				return err
			}
			sideClick(a.hwnd, 1)
			user.NewProc("UpdateWindow").Call(a.hwnd)
			if u.detail != nil || u.scroll != 64 || !shown(a.hwnd) || a.maximized || first(procIsIconic.Call(a.hwnd)) != 0 {
				return errors.New("side button did not restore the scrolled list in the same window")
			}
			return nil
		})
	})
}
