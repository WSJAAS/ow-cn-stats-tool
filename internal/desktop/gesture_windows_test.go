package desktop

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"

	"ow-cn-stats-tool/web"
)

// Run only when a tester explicitly opted into physical input. Never start a
// gesture if the pointer isn't over this isolated test's own WebView.
func gesture(h uintptr, from, delta point, sample func()) error {
	type mouse struct {
		Kind              uint32
		_                 uint32
		X, Y              int32
		Data, Flags, Time uint32
		Extra             uintptr
	}
	send := func(flags uint32) uintptr {
		m := mouse{Flags: flags}
		return first(user.NewProc("SendInput").Call(1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m)))
	}
	cursor := user.NewProc("SetCursorPos")
	move := func(p point) { cursor.Call(uintptr(p.X), uintptr(p.Y)) }
	var old point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&old)))
	if first(user.NewProc("GetAsyncKeyState").Call(1))&0x8000 != 0 {
		return errors.New("鼠标正在使用")
	}
	move(from)
	defer move(old)
	time.Sleep(75 * time.Millisecond)
	at := first(user.NewProc("WindowFromPoint").Call(uintptr(uint32(from.X)) | uintptr(uint32(from.Y))<<32))
	if first(user.NewProc("GetAncestor").Call(at, 2)) != h {
		return errors.New("测试窗口被遮挡，未按下鼠标")
	}
	if delta == (point{}) {
		for i := 0; i < 2; i++ {
			if send(2) != 1 {
				return errors.New("无法双击")
			}
			time.Sleep(40 * time.Millisecond)
			send(4)
			time.Sleep(60 * time.Millisecond)
		}
		return nil
	}
	if send(2) != 1 {
		return errors.New("鼠标按下未送达")
	}
	defer send(4)
	time.Sleep(70 * time.Millisecond)
	for i := int32(1); i <= 10; i++ {
		move(point{from.X + delta.X*i/10, from.Y + delta.Y*i/10})
		if sample != nil {
			time.Sleep(2 * time.Millisecond)
			sample()
		} else {
			time.Sleep(23 * time.Millisecond)
		}
	}
	return nil
}

func TestPhysicalDrag(t *testing.T) {
	if os.Getenv("OW_TEST_GESTURES") != "1" {
		t.Skip("仅交互桌面手动启用")
	}
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		if e := waitJS(a, `document.fonts.status==='loaded'&&!!document.querySelector('.welcome')`); e != nil {
			return e
		}
		if e := onUI(a, func() error { a.pin = true; a.applyTop(); return nil }); e != nil {
			return e
		}
		time.Sleep(300 * time.Millisecond)
		for _, start := range []point{{107, 31}, {175, 30}, {352, 8}, {320, 31}} {
			if start.X == 175 {
				if err := onUI(a, func() error {
					work, dpi := monitorFor(Rect{-2300, 10, -2200, 100})
					relocate(a.hwnd, Place(Placement{}, work, dpi, false), 0)
					return nil
				}); err != nil {
					return err
				}
				time.Sleep(400 * time.Millisecond)
			}
			r := bounds(a.hwnd)
			dpi := dpiOf(a.hwnd)
			origin := point{r.Left + scale(start.X, dpi), r.Top + scale(start.Y, dpi)}
			if e := gesture(a.hwnd, origin, point{70, 42}, nil); e != nil {
				return e
			}
			time.Sleep(130 * time.Millisecond)
			after := bounds(a.hwnd)
			t.Logf("DPI %d 拖动点 %+v，位移 (%d,%d)", dpi, start, after.Left-r.Left, after.Top-r.Top)
			if start.X == 320 {
				if r != after {
					return errors.New("搜索框意外移动了窗口")
				}
				continue
			}
			if after.Left-r.Left < 45 || after.Top-r.Top < 22 {
				return fmt.Errorf("顶栏拖动没有移动窗口，原位置 %+v，当前位置 %+v", r, after)
			}
		}
		for _, zoom := range []bool{true, false} {
			r := bounds(a.hwnd)
			dpi := dpiOf(a.hwnd)
			p := point{r.Left + scale(110, dpi), r.Top + scale(31, dpi)}
			if e := gesture(a.hwnd, p, point{}, nil); e != nil {
				return e
			}
			time.Sleep(300 * time.Millisecond)
			if (first(procIsZoomed.Call(a.hwnd)) != 0) != zoom {
				return fmt.Errorf("双击后应为最大化=%v", zoom)
			}
		}
		if e := onUI(a, func() error { a.show(true); return nil }); e != nil {
			return e
		}
		if e := waitJS(a, "document.body.classList.contains('mini')"); e != nil {
			return e
		}
		r := bounds(a.hwnd)
		dpi := dpiOf(a.hwnd)
		if e := gesture(a.hwnd, point{r.Left + scale(13, dpi), r.Top + scale(21, dpi)}, point{55, 35}, nil); e != nil {
			return e
		}
		time.Sleep(120 * time.Millisecond)
		if after := bounds(a.hwnd); after.Left-r.Left < 35 || after.Top-r.Top < 20 {
			return fmt.Errorf("小窗抓手未移动 %+v -> %+v", r, after)
		}
		return nil
	})
}

func TestPhysicalResize(t *testing.T) {
	if os.Getenv("OW_TEST_GESTURES") != "1" {
		t.Skip("仅交互桌面手动启用")
	}
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		dc := first(user.NewProc("GetDC").Call(0))
		defer user.NewProc("ReleaseDC").Call(0, dc)
		px := gdi.NewProc("GetPixel")
		// A neutral backing prevents another application's edge from being
		// mistaken for a frame in the brief gap between WM_SIZE and composition.
		var backing uintptr
		if err := onUI(a, func() error {
			work, _ := monitorFor(Rect{-2300, 10, -2200, 100})
			backing = first(user.NewProc("CreateWindowExW").Call(0x08000080, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000005, uintptr(work.Left+135), uintptr(work.Top+145), 1850, 1160, 0, 0, a.instance, 0))
			if backing == 0 {
				return errors.New("无法创建测试底板")
			}
			procSetPos.Call(backing, topmost, 0, 0, 0, 0, noMoveSize|0x40)
			return nil
		}); err != nil {
			return err
		}
		defer onUI(a, func() error { procDestroy.Call(backing); return nil })
		for _, theme := range []string{"light", "dark"} {
			if _, err := js(a, `document.getElementById('theme').click()`); err != nil {
				return err
			}
			if err := waitJS(a, `document.documentElement.dataset.theme==='`+theme+`'`); err != nil {
				return err
			}
			if e := onUI(a, func() error {
				a.pin = true
				a.applyTop()
				work, dpi := monitorFor(Rect{-2300, 10, -2200, 100})
				relocate(a.hwnd, Place(Placement{X: work.Left + 140, Y: work.Top + 150, W: 900, H: 580}, work, dpi, false), 0)
				return nil
			}); e != nil {
				return e
			}
			time.Sleep(500 * time.Millisecond)
			r := bounds(a.hwnd)
			var brush struct {
				Style, Color uint32
				Hatch        uintptr
			}
			handle := first(user.NewProc("GetClassLongPtrW").Call(a.hwnd, ^uintptr(9)))
			gdi.NewProc("GetObjectW").Call(handle, unsafe.Sizeof(brush), uintptr(unsafe.Pointer(&brush)))
			t.Logf("theme=%s brush=%06x", theme, brush.Color)
			if theme == "dark" && brush.Color != 0x241710 || theme == "light" && brush.Color != 0xfbf6f3 {
				return errors.New("窗口底色和页面主题不一致")
			}
			seen := 0
			sample := func() {
				// GetWindowRect changes before the compositor shows the next
				// frame. Sample the window, not the desktop underneath it.
				q := bounds(a.hwnd)
				dwm.NewProc("DwmFlush").Call()
				for _, xy := range []point{{q.Right - 1, q.Top + 140}, {q.Right - 3, q.Top + 398}, {q.Left + 90, q.Bottom - 1}, {q.Left + 225, q.Bottom - 3}, {q.Left + 320, q.Top}, {q.Left, q.Top + 270}} {
					v := first(px.Call(dc, uintptr(xy.X), uintptr(xy.Y)))
					if theme == "dark" && v == 0xffffff || theme == "light" && v == 0x241710 {
						t.Logf("edge %d,%d at %dx%d BGR=%06x", xy.X, xy.Y, q.Right-q.Left, q.Bottom-q.Top, v)
						seen++
					}
				}
			}
			sample()
			if e := gesture(a.hwnd, point{r.Right - 2, r.Bottom - 2}, point{480, 270}, sample); e != nil {
				return e
			}
			time.Sleep(270 * time.Millisecond)
			sample()
			after := bounds(a.hwnd)
			if after.Right-r.Right < 100 || after.Bottom-r.Bottom < 55 {
				return fmt.Errorf("没有正常缩放 %+v", after)
			}
			t.Logf("%s 缩放 %dx%d → %dx%d, 异色样本 %d", theme, r.Right-r.Left, r.Bottom-r.Top, after.Right-after.Left, after.Bottom-after.Top, seen)
			if seen > 0 {
				t.Errorf("%s 窗口出现 %d 个异色采样点", theme, seen)
			}
		}
		return nil
	})
}
