// SPDX-License-Identifier: GPL-3.0-only

package desktop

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
		u.hairline(x-3, 18, 1, 22, u.c.edge)
	}
	for _, action := range actions {
		ink := u.c.muted
		y := 0
		if u.hit(action.id, action.hint, x, 0, windowButtonWidth, 56, action.run) {
			fill := u.c.soft
			ink = u.c.ink
			if action.id == "windowClose" {
				fill, ink = rgb(0xc42b1c), rgb(0xffffff)
			}
			u.box(x, 0, windowButtonWidth, 56, 0, fill)
		}
		if u.down == action.id {
			y++
		}
		if u.useD2D() {
			u.d2d.drawGlyph(float32(x), float32(y), float32(windowButtonWidth), 56, 10.5, ink, 1, action.symbol)
			x += windowButtonWidth
			continue
		}
		u.systemGlyph(x, y, windowButtonWidth, 56, 11, ink, action.symbol)
		x += windowButtonWidth
	}
}
