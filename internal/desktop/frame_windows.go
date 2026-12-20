// SPDX-License-Identifier: GPL-3.0-only

package desktop

import "unsafe"

const (
	wmNCHitTest       = 0x84
	wmNCPaint         = 0x85
	wmNCActivate      = 0x86
	wmNCMouseMove     = 0xa0
	wmNCLButtonDown   = 0xa1
	wmNCLButtonUp     = 0xa2
	wmNCLButtonDblClk = 0xa3
	wmNCMouseLeave    = 0x2a2
	htClient          = 1
	htCaption         = 2
	htMaxButton       = 9
)

// WM_NCCALCSIZE makes the client origin identical to the window origin.
// Non-client input uses signed screen coordinates, including on left monitors.
func framePoint(r Rect, l uintptr) (int32, int32) {
	return int32(int16(l)) - r.Left, int32(int16(l>>16)) - r.Top
}

func (u *nativeUI) frameHit(l uintptr) uintptr {
	r := bounds(u.a.hwnd)
	x, y := framePoint(r, l)
	width, height := r.Right-r.Left, r.Bottom-r.Top
	if x < 0 || y < 0 || x >= width || y >= height {
		return 0 // HTNOWHERE
	}
	if !u.a.maximized {
		edge := scale(5, dpiOf(u.a.hwnd))
		left, right := x < edge, x >= width-edge
		top, bottom := y < edge, y >= height-edge
		switch {
		case top && left:
			return 13 // HTTOPLEFT
		case top && right:
			return 14 // HTTOPRIGHT
		case bottom && left:
			return 16 // HTBOTTOMLEFT
		case bottom && right:
			return 17 // HTBOTTOMRIGHT
		case left:
			return 10 // HTLEFT
		case right:
			return 11 // HTRIGHT
		case top:
			return 12 // HTTOP
		case bottom:
			return 15 // HTBOTTOM
		}
	}
	switch u.at(u.dip(int(x)), u.dip(int(y))).id {
	case "windowDrag":
		return htCaption
	case "windowMax":
		return htMaxButton
	}
	return htClient
}

func (a *App) toggleMaximize() {
	if a.maximized {
		procShow.Call(a.hwnd, swRestore)
	} else if !a.mini {
		procShow.Call(a.hwnd, 3) // SW_MAXIMIZE
	}
}

// Leave moving and resizing to DefWindowProc. Expose the maximize button
// to Windows 11 Snap Layouts while painting it ourselves.
func (u *nativeUI) frameMessage(msg uint32, w, l uintptr) (uintptr, bool) {
	switch msg {
	case wmNCPaint:
		// Our client area already fills the whole window, including the
		// resize handles. A system frame here would cover the toolbar.
		return 0, true
	case wmNCActivate:
		// Keep Windows activation bookkeeping but suppress its frame repaint.
		return first(procDef.Call(u.a.hwnd, uintptr(msg), w, ^uintptr(0))), true
	case wmNCHitTest:
		return u.frameHit(l), true
	case wmNCMouseMove, wmNCMouseLeave:
		if msg == wmNCMouseMove && w == htMaxButton {
			if u.hover != "windowMax" {
				t := mouseTrack{flags: 0x12, hwnd: u.a.hwnd} // TME_NONCLIENT | TME_LEAVE
				t.size = uint32(unsafe.Sizeof(t))
				user.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&t)))
				u.hover, u.tip = "windowMax", false
				u.redraw()
			}
		} else if u.hover == "windowMax" {
			u.hover, u.tip = "", false
			u.redraw()
		}
	case wmNCLButtonDown, wmNCLButtonDblClk, wmNCLButtonUp:
		if msg == wmNCLButtonDblClk && w == htCaption {
			u.a.toggleMaximize()
			return 0, true
		}
		if w == htMaxButton {
			// Reuse the toolbar's mouse capture and release-inside behavior.
			// Normally the captured release arrives as WM_LBUTTONUP.
			x, y := framePoint(bounds(u.a.hwnd), l)
			pos := uintptr(uint16(x)) | uintptr(uint16(y))<<16
			if msg == wmNCLButtonUp {
				return u.message(0x202, 0, pos)
			}
			return u.message(0x201, 1, pos)
		}
	}
	return 0, false
}
