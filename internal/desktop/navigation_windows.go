// SPDX-License-Identifier: GPL-3.0-only

package desktop

// Windows forwards a mouse back gesture over child controls as WM_APPCOMMAND.
// Consuming the raw release here suppresses DefWindowProc's duplicate command.
// Browser keys and XBUTTON2 are deliberately left to their normal handlers.
func mouseBack(msg uint32, w, l uintptr) bool {
	const (
		wmXButtonUp     = 0x020c
		wmNCXButtonUp   = 0x00ac
		wmAppCommand    = 0x0319
		xButton1        = 1
		mouseCommand    = 0x8000
		browserBackward = 1
	)
	switch msg {
	case wmXButtonUp, wmNCXButtonUp:
		return uint16(w>>16) == xButton1
	case wmAppCommand:
		return uint16(l>>16) == mouseCommand|browserBackward
	}
	return false
}

// Dismiss only the visible layer. The root is intentionally a no-op so a
// second press never hides the app or clears the selected player.
func (u *nativeUI) goBack() {
	switch u.panel {
	case "guide":
		u.backGuide()
	case "archives":
		u.archiveBack()
	case "gallery":
		u.closeGallery()
	case "preferences", "ai", "privacy", "about", "logs":
		u.openSettings()
	case "":
		switch {
		case u.results:
			u.closeResults()
		case u.drawer:
			u.drawer = false
			u.redraw()
		case u.detail != nil || u.detailBusy:
			u.closeDetail()
		case len(u.stack) > 0 && !u.mini:
			u.restore(-1)
		}
	default:
		if u.loginSettings != nil {
			draft := *u.loginSettings
			u.openSettings()
			u.draft = draft
		} else {
			u.closePanels()
		}
	}
}

func (u *nativeUI) backButton(id string, x, y int) {
	u.button(id, "← 返回", x, y, 72, 32, "soft", u.goBack)
}

// The query and window controls stay fixed. The previous player's name
// remains available on hover even after scrolling down the report.
func (u *nativeUI) playerBack(x int) {
	hint := "返回上一位玩家"
	if prev := u.stack[len(u.stack)-1].profile; prev != nil {
		hint = "返回 " + prev.Player.Name
	}
	fill, border, ink := u.c.soft, u.c.edge, u.c.ink
	if u.hit("back", hint, x, 12, 34, 34, u.goBack) {
		fill, border, ink = u.c.tint, u.c.accentRing, u.c.accent
	}
	u.borderBox(x, 12, 34, 34, 7, fill, border)
	if u.useD2D() {
		u.vectorIcon("back", x+10, 22, 14, ink)
	} else {
		u.center(x, 12, 34, 34, -18, ink, "←")
	}
}
