// SPDX-License-Identifier: GPL-3.0-only

package desktop

import "unsafe"

const (
	windowButtonWidth  = 44
	windowActionsWidth = 3 * windowButtonWidth
)

// Panel actions occupy their own heading. Leave room for the window controls
// only when the heading and toolbar actually share the same vertical space.
func headingRight(w, right, y int) int {
	if y < 54 {
		return min(right, w-windowActionsWidth-12)
	}
	return right
}

func (u *nativeUI) drawWindowButtons(w int) {
	maxLabel, maxSymbol := "最大化", "\uE922"
	if u.a.maximized {
		maxLabel, maxSymbol = "还原", "\uE923"
	}
	actions := [...]struct {
		id, hint, symbol string
		run              func()
	}{
		{"windowMin", "最小化", "\uE921", func() { procShow.Call(u.a.hwnd, 6) }},
		{"windowMax", maxLabel, maxSymbol, u.a.toggleMaximize},
		{"windowClose", "关闭", "\uE8BB", func() { procPost.Call(u.a.hwnd, wmClose, 0, 0) }},
	}
	x := w - windowActionsWidth
	if u.panel == "" && u.detail == nil {
		u.box(x-3, 18, 1, 22, 0, u.c.edge)
	}
	for _, action := range actions {
		ink := u.c.ink
		y := 0
		if u.hit(action.id, action.hint, x, 0, windowButtonWidth, 56, action.run) {
			fill := u.c.tint
			if action.id == "windowClose" {
				fill, ink = rgb(0xc42b1c), rgb(0xffffff)
			}
			u.box(x, 0, windowButtonWidth, 56, 0, fill)
		}
		if u.down == action.id {
			y++
		}
		// The system caption glyphs share one device-sized font in both themes.
		height := u.px(11)
		key := 10000 + height
		if u.fonts[key] == 0 {
			u.fonts[key] = first(gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe MDL2 Assets")))))
		}
		selectObject.Call(u.dc, u.fonts[key])
		setTextColor.Call(u.dc, uintptr(ink))
		r := u.rect(x, y, windowButtonWidth, 56)
		drawText.Call(u.dc, uintptr(unsafe.Pointer(wide(action.symbol))), 1, uintptr(unsafe.Pointer(&r)), 0x25)
		x += windowButtonWidth
	}
}
