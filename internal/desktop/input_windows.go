package desktop

import (
	"cmp"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/store"
)

const (
	lookupTimer  = 11
	toastTimer   = 12
	tipTimer     = 13
	motionTimer  = 14
	archiveTimer = 15
)

var (
	sendMessage = user.NewProc("SendMessageW")
	getFocus    = user.NewProc("GetFocus")
	setFocus    = user.NewProc("SetFocus")
)

type editControl struct {
	h, font         uintptr
	used, composing bool
	hint            string
	r               Rect
}

func (u *nativeUI) edit(id, initial, placeholder string, x, y, w, h int, secret bool) {
	e := u.edits[id]
	if e == nil {
		if id == "query" {
			initial = u.query
		}
		style := uintptr(0x50010080) // WS_CHILD | VISIBLE | TABSTOP | ES_AUTOHSCROLL
		if secret {
			style |= 0x20
		}
		handle := first(user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("EDIT"))), uintptr(unsafe.Pointer(wide(initial))), style, 0, 0, 1, 1, u.a.hwnd, 0, u.a.instance, 0))
		if handle == 0 {
			return
		}
		e = &editControl{h: handle}
		u.edits[id] = e
		limit := map[string]uintptr{"query": 4096, "role": 20, "token": 16384, "note": 64, "keyMain": 28, "keyMini": 28, "archiveName": 128, "archiveMatch": 128}[id]
		sendMessage.Call(handle, 0xc5, limit, 0)
		comctl.NewProc("SetWindowSubclass").Call(handle, editCallback, 1, 0)
	}
	if e.hint != placeholder {
		e.hint = placeholder
		invalidate.Call(e.h, 0, 1)
	}
	e.used = true
	border := u.c.edge
	if first(getFocus.Call()) == e.h {
		border = u.c.accent
	}
	u.box(x, y, w, h, 7, border)
	u.box(x+1, y+1, w-2, h-2, 6, u.c.surface)
	f := u.font(14)
	if f != e.font {
		sendMessage.Call(e.h, 0x30, f, 1)
		e.font = f
	}
	editWidth := w - 18
	if id == "query" {
		switch {
		case u.query != "":
			editWidth -= 25
			u.button("clearQuery", "×", x+w-29, y+(h-24)/2, 24, 24, "plain", func() { u.clearQuery(); u.focus("query") })
		case w >= 336:
			editWidth -= 60
			u.box(x+w-61, y+(h-22)/2, 52, 22, 4, u.c.soft)
			u.center(x+w-61, y, 52, h, 12, u.c.muted, "Ctrl+K")
		}
	}
	r := u.rect(x+9, y+(h-21)/2, editWidth, 21)
	if r != e.r {
		procSetPos.Call(e.h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), noZOrder|noActivate)
		e.r = r
	}
	u.hit("edit-"+id, "", x, y, editWidth+18, h, func() { u.focus(id) })
}
func (u *nativeUI) destroyEdits() {
	for id, e := range u.edits {
		procDestroy.Call(e.h)
		delete(u.edits, id)
	}
}
func (u *nativeUI) value(id string) string {
	if e := u.edits[id]; e != nil {
		n := first(user.NewProc("GetWindowTextLengthW").Call(e.h))
		b := make([]uint16, n+1)
		user.NewProc("GetWindowTextW").Call(e.h, uintptr(unsafe.Pointer(&b[0])), n+1)
		return windows.UTF16ToString(b)
	}
	return ""
}
func (u *nativeUI) setValue(id, s string) {
	if e := u.edits[id]; e != nil {
		user.NewProc("SetWindowTextW").Call(e.h, uintptr(unsafe.Pointer(wide(s))))
	}
}
func (u *nativeUI) focus(id string) {
	u.focusNext = id
	if e := u.edits[id]; e != nil {
		u.focusNext, u.tab = "", ""
		setFocus.Call(e.h)
		sendMessage.Call(e.h, 0xb1, 0, ^uintptr(0))
		u.redraw()
	}
}
func (u *nativeUI) focused() string {
	h := first(getFocus.Call())
	for id, e := range u.edits {
		if e.h == h {
			return id
		}
	}
	return ""
}
func (u *nativeUI) confirm(title, body string) bool {
	return first(user.NewProc("MessageBoxW").Call(u.a.hwnd, uintptr(unsafe.Pointer(wide(body))), uintptr(unsafe.Pointer(wide(title))), 0x134)) == 6
}
func (u *nativeUI) popup(options []string, pick func(int)) {
	menu := first(user.NewProc("CreatePopupMenu").Call())
	if menu == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	for i, s := range options {
		user.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(strings.ReplaceAll(s, "&", "&&")))))
	}
	var pt point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	for _, t := range u.hits {
		if t.id == u.tab {
			pt = point{int32(u.px(t.x)), int32(u.px(t.y + t.h))}
			user.NewProc("ClientToScreen").Call(u.a.hwnd, uintptr(unsafe.Pointer(&pt)))
			break
		}
	}
	choice := int(first(user.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, u.a.hwnd, 0)))
	if choice > 0 && choice <= len(options) {
		pick(choice - 1)
	}
}
func (u *nativeUI) copyText(text string) bool {
	data, err := windows.UTF16FromString(text)
	if err != nil || first(user.NewProc("OpenClipboard").Call(u.a.hwnd)) == 0 {
		return false
	}
	defer user.NewProc("CloseClipboard").Call()
	h := first(kernel.NewProc("GlobalAlloc").Call(2, uintptr(len(data)*2)))
	if h == 0 {
		return false
	}
	p := first(kernel.NewProc("GlobalLock").Call(h))
	if p != 0 {
		copy(unsafe.Slice((*uint16)(address(p)), len(data)), data)
		kernel.NewProc("GlobalUnlock").Call(h)
		if first(user.NewProc("EmptyClipboard").Call()) != 0 && first(user.NewProc("SetClipboardData").Call(13, h)) != 0 {
			return true
		}
	}
	kernel.NewProc("GlobalFree").Call(h)
	return false
}
func (u *nativeUI) timer(id, ms uintptr) {
	if ms == 0 {
		user.NewProc("KillTimer").Call(u.a.hwnd, id)
		return
	}
	user.NewProc("SetTimer").Call(u.a.hwnd, id, ms, 0)
}
func (u *nativeUI) closeResults() {
	u.timer(lookupTimer, 0)
	u.lookupSeq++
	u.selected, u.firstCandidate = -1, 0
	u.results = false
	u.candidates = nil
	u.redraw()
}
func (u *nativeUI) clearQuery() {
	u.query = ""
	u.setValue("query", "")
	u.closeResults()
	if u.focused() == "query" {
		setFocus.Call(u.a.hwnd)
	}
}
func (u *nativeUI) choose(p store.Player) {
	u.closeResults()
	if !u.signedIn {
		u.startLogin(&p)
		return
	}
	u.searchPlayer(api.Input{ID: p.ID, Name: p.Name})
}
func (u *nativeUI) focusQuery() {
	if strings.TrimSpace(u.query) == "" {
		u.focus("query")
		return
	}
	u.lookup(true)
}
func (u *nativeUI) lookup(submit bool) {
	if submit && u.results && len(u.candidates) == 1 && strings.TrimSpace(u.query) != "" {
		u.choose(u.candidates[0])
		return
	}
	if submit && u.selected >= 0 && u.selected < len(u.candidates) {
		u.choose(u.candidates[u.selected])
		return
	}
	u.closeResults()
	q, seq := strings.TrimSpace(u.value("query")), u.lookupSeq
	u.fetch(u.ctx, "suggest", api.Input{Name: q}, func(data any, err error) {
		if seq != u.lookupSeq {
			return
		}
		if err != nil {
			if submit {
				u.toast(err.Error())
			}
			return
		}
		items := data.([]store.Player)
		if submit && q != "" && len(items) == 1 {
			u.choose(items[0])
			return
		}
		u.candidates = items
		u.results = q != "" || len(items) > 0
		u.redraw()
	})
}
func (u *nativeUI) scrollBy(delta int, mouse bool) {
	pos, limit := &u.scroll, u.maxScroll
	switch {
	case u.results:
		pos, limit = &u.firstCandidate, max(0, len(u.candidates)-u.visibleCandidates())
		delta = delta / 40
	case u.panel != "":
		pos = &u.scrollPanel
	case u.detail != nil:
		pos = &u.scoreScroll
	case u.drawer || (mouse && u.mx >= 0 && u.mx < u.railWidth):
		pos, limit = &u.railScroll, u.railMax
	}
	*pos = max(0, min(limit, *pos+delta))
	u.tab = ""
	u.redraw()
}

// Controls are painted in stacking order. Tab follows visual rows instead.
func (u *nativeUI) moveFocus(edit string, reverse bool) {
	var order []target
	for _, t := range u.hits {
		switch t.id {
		case "panelBackdrop", "scrim", "drag", "resize", "alpha", "clearQuery":
			continue
		}
		if t.run != nil && !strings.HasPrefix(t.id, "scroll-") && !strings.HasPrefix(t.id, "candidate-") {
			order = append(order, t)
		}
	}
	if len(order) == 0 {
		return
	}
	slices.SortStableFunc(order, func(a, b target) int {
		if n := cmp.Compare(a.y+a.h/2, b.y+b.h/2); n != 0 {
			return n
		}
		return cmp.Compare(a.x, b.x)
	})
	current := u.tab
	if edit != "" {
		current = "edit-" + edit
	}
	i := slices.IndexFunc(order, func(t target) bool { return t.id == current })
	if reverse {
		i = max(0, i) - 1
	} else {
		i++
	}
	id := order[(i+len(order))%len(order)].id
	if name, ok := strings.CutPrefix(id, "edit-"); ok {
		u.focus(name)
		return
	}
	setFocus.Call(u.a.hwnd)
	u.tab = id
	u.redraw()
}
func keyHeld(key uintptr) bool { return first(user.NewProc("GetKeyState").Call(key))&0x8000 != 0 }
func (u *nativeUI) key(m *winMessage) bool {
	if m.Msg != 0x100 && m.Msg != 0x104 {
		return false
	}
	edit := u.focused()
	if m.Hwnd != u.a.hwnd && edit == "" && !(m.W == 27 && u.panel == "scan" && first(user.NewProc("IsChild").Call(u.a.hwnd, m.Hwnd)) != 0) {
		return false
	}
	// Leave composition, including Enter/arrow keys, to the active input method.
	if edit != "" && u.edits[edit].composing {
		return false
	}
	// Local shortcuts only. Never intercept shortcuts inside a text edit.
	if u.mini && u.profile != nil && edit == "" {
		if m.W == 0x74 {
			u.refresh()
			return true
		}
		if keyHeld(0x12) && !keyHeld(0x11) && m.W >= '0' && m.W <= '3' {
			if m.L&(1<<30) == 0 {
				role := ""
				if m.W != '0' {
					role = roleKeys[m.W-'1']
				}
				u.selectMiniRole(role)
			}
			return true
		}
	}
	switch m.W {
	case 'K':
		if keyHeld(0x11) && u.panel == "archives" {
			u.focus(u.records.editID())
			return true
		}
		if keyHeld(0x11) && u.panel == "" && u.detail == nil {
			u.focus("query")
			return true
		}
	case 0x25:
		if keyHeld(0x12) && u.panel == "" && u.detail == nil && !u.mini {
			u.restore(-1)
			return true
		}
	case 27:
		switch {
		case u.results || edit == "query":
			u.closeResults()
			setFocus.Call(u.a.hwnd)
		case u.panel == "gallery":
			u.closeGallery()
		case u.panel == "archives":
			u.archiveBack()
		case u.panel == "logs" || u.panel == "about" || u.panel == "privacy":
			u.openSettings()
		case u.panel != "":
			u.closePanels()
		case u.detail != nil || u.detailBusy:
			u.closeDetail()
		case u.drawer:
			u.drawer = false
			u.redraw()
		case u.mini:
			u.a.hide()
		default:
			u.restore(-1)
		}
		return true
	case 9:
		u.closeResults()
		u.moveFocus(edit, keyHeld(16))
		return true
	case 13, 32:
		if m.W == 32 && edit != "" {
			return false
		}
		if edit == "archiveName" || edit == "archiveMatch" {
			u.searchArchives()
			return true
		}
		if edit == "query" {
			u.lookup(true)
			return true
		}
		if edit == "role" && u.value("token") == "" {
			u.focus("token")
			return true
		}
		if edit != "" {
			u.submitPanel()
			return true
		}
		for _, t := range u.hits {
			if t.run != nil && t.id == u.tab {
				t.run()
				return true
			}
		}
	case 38, 40:
		d := 1
		if m.W == 38 {
			d = -1
		}
		if edit == "query" && len(u.candidates) > 0 {
			if d < 0 && u.selected < 0 {
				u.selected = 0
			}
			u.selected = (u.selected + d + len(u.candidates)) % len(u.candidates)
			u.firstCandidate = max(0, min(u.selected, max(u.firstCandidate, u.selected-u.visibleCandidates()+1)))
			u.redraw()
			return true
		}
		if edit == "" {
			u.scrollBy(52*d, false)
			return true
		}
	case 33, 34, 35, 36:
		if edit == "" {
			u.scrollBy(map[uintptr]int{33: -320, 34: 320, 35: 1000000, 36: -1000000}[m.W], false)
			return true
		}
	}
	return false
}

func (u *nativeUI) message(msg uint32, w, l uintptr) (uintptr, bool) {
	hwnd := u.a.hwnd
	switch msg {
	case 0xf:
		u.paint()
		return 0, true
	case 0x14:
		return 1, true
	case 0x1a, 0x31a:
		u.applyTheme()
	case 0x133: // WM_CTLCOLOREDIT
		setTextColor.Call(w, uintptr(u.c.ink))
		gdi.NewProc("SetBkColor").Call(w, uintptr(u.c.surface))
		setBrushColor.Call(w, uintptr(u.c.surface))
		return first(stockObject.Call(18)), true
	case 0x111:
		if u.panel == "archives" && w>>16 == 0x300 {
			if e := u.edits[u.records.editID()]; e != nil && e.h == l {
				u.timer(archiveTimer, 200)
			}
		}
		if e := u.edits["query"]; e != nil && e.h == l && (w>>16 == 0x300 || w>>16 == 0x100) {
			u.query = u.value("query")
			u.closeResults()
			u.timer(lookupTimer, 160)
		}
		if w>>16 == 0x100 || w>>16 == 0x200 {
			u.tab = ""
			u.redraw()
		}
	case wmTimer:
		if w == motionTimer {
			if u.motion.armed {
				u.redraw()
			}
			return 0, true
		}
		u.timer(w, 0)
		switch w {
		case lookupTimer:
			if u.focused() == "query" && !u.edits["query"].composing {
				u.lookup(false)
			}
		case archiveTimer:
			if u.panel == "archives" {
				if e := u.edits[u.records.editID()]; e != nil && !e.composing {
					u.searchArchives()
				}
			}
		case toastTimer:
			u.notice = ""
			u.redraw()
		case tipTimer:
			u.tip = true
			u.redraw()
		}
	case 0x20: // WM_SETCURSOR
		if l&0xffff == 1 && w == hwnd && u.at(u.mx, u.my).run != nil {
			user.NewProc("SetCursor").Call(first(user.NewProc("LoadCursorW").Call(0, 32649)))
			return 1, true
		}
	case 0x2a3:
		u.hover, u.tip = "", false
		u.mx, u.my = -1, -1
		u.redraw()
	case 0x20a:
		u.scrollBy(-int(int16(w>>16))*96/120, true)
		return 0, true
	case 0x200, 0x201, 0x202:
		x, y := u.dip(int(int16(l))), u.dip(int(int16(l>>16)))
		if u.mx < 0 {
			trackLeave(hwnd)
		}
		u.mx, u.my = x, y
		t := u.at(x, y)
		if t.id != u.hover {
			u.hover, u.tip = t.id, false
			if t.hint != "" {
				u.timer(tipTimer, 450)
			}
			u.redraw()
		}
		if msg == 0x201 {
			u.tab = ""
			// The suggestion list covers only its own rectangle. Dismiss it
			// without consuming the click on an unrelated action.
			if !strings.HasPrefix(t.id, "candidate-") && t.id != "search" && t.id != "scroll-candidates" {
				u.closeResults()
			}
			if t.id == "drag" || t.id == "resize" {
				u.a.moveOrResize(sizing[t.id])
				return 0, true
			}
			setFocus.Call(hwnd)
			if t.run != nil {
				if strings.HasPrefix(t.id, "scroll-") {
					t.run()
				}
				u.down = t.id
				user.NewProc("SetCapture").Call(hwnd)
			}
			u.redraw()
		}
		if u.dragScroll != nil {
			u.dragScroll(y)
		}
		if u.down == "alpha" {
			u.alpha = 70 + min(30, max(0, (x-(u.area.w-147))*30/80))
			u.redraw()
		}
		if msg == 0x202 {
			down := u.down
			u.down = ""
			if down != "" {
				user.NewProc("ReleaseCapture").Call()
			}
			if down == "alpha" {
				alpha := u.alpha
				u.alpha = 0
				u.savePrefs(func(p *config.Settings) { p.Opacity = alpha }, nil)
			} else if t.id == down && t.run != nil && !strings.HasPrefix(down, "scroll-") {
				t.run()
			}
			u.redraw()
		}
		return 0, true
	case 0x215:
		if u.down == "alpha" {
			u.alpha = 0
		}
		u.dragScroll = nil
		u.down = ""
		u.redraw()
	}
	return 0, false
}

var (
	comctl       = windows.NewLazySystemDLL("comctl32.dll")
	editCallback = syscall.NewCallback(editProc)
	defSubclass  = comctl.NewProc("DefSubclassProc")
)

// A native edit owns the caret, selection, password masking and IME. Paint
// just the empty-field hint so it uses the same colors in both themes.
func editProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	result := first(defSubclass.Call(h, uintptr(msg), w, l))
	a := running
	if a == nil || a.quitting {
		return result
	}
	u, ok := a.main.(*nativeUI)
	if !ok {
		return result
	}
	for key, e := range u.edits {
		if e.h != h {
			continue
		}
		switch msg {
		case 0x10d, 0x10e: // WM_IME_STARTCOMPOSITION / END
			e.composing = msg == 0x10d
			if !e.composing && (key == "archiveName" || key == "archiveMatch") {
				u.timer(archiveTimer, 200)
			}
			if key == "query" {
				u.closeResults()
				if !e.composing {
					u.timer(lookupTimer, 160)
				}
			}
		case 7, 8:
			invalidate.Call(h, 0, 1)
		case 0xf:
			if first(getFocus.Call()) != h && first(user.NewProc("GetWindowTextLengthW").Call(h)) == 0 {
				dc := first(user.NewProc("GetDC").Call(h))
				if dc == 0 {
					break
				}
				var r Rect
				user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
				old := first(selectObject.Call(dc, e.font))
				setTextColor.Call(dc, uintptr(u.c.muted))
				gdi.NewProc("SetBkMode").Call(dc, 1)
				drawText.Call(dc, uintptr(unsafe.Pointer(wide(e.hint))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824)
				selectObject.Call(dc, old)
				user.NewProc("ReleaseDC").Call(h, dc)
			}
		}
		break
	}
	return result
}
