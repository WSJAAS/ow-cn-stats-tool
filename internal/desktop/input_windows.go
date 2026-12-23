package desktop

import (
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
	updateTimer  = 16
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
		limit := map[string]uintptr{"query": 4096, "role": 20, "token": 16384, "note": 64, "keyMain": 28, "keyMini": 28, "archiveName": 128, "archiveMatch": 128, "seasonID": 16, "patchQuery": 64, "guideSearch": 64}[id]
		sendMessage.Call(handle, 0xc5, limit, 0)
		comctl.NewProc("SetWindowSubclass").Call(handle, editCallback, 1, 0)
	}
	if e.hint != placeholder {
		e.hint = placeholder
		invalidate.Call(e.h, 0, 1)
	}
	e.used = true
	focused := first(getFocus.Call()) == e.h
	isSearch := (!u.mini && id == "query") || id == "archiveName" || id == "archiveMatch"
	radius := float32(7)
	if u.mini && id == "query" {
		radius = 6
	}
	if u.useD2D() {
		u.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), radius, u.c.inputBg, 1)
		if focused {
			u.d2d.strokeRoundRect(float32(x)-1.5, float32(y)-1.5, float32(w)+3, float32(h)+3, radius+1.5, 2.2, u.c.accentRing, 0.28)
			u.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), radius, 1.5, u.c.accent, 1.0)
		} else {
			border := u.c.edge
			if u.hover == "edit-"+id {
				border = u.c.edgeStrong
			}
			u.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), radius, 1.0, border, 1.0)
		}
	} else {
		border := u.c.edge
		if focused {
			border = u.c.accent
		}
		u.box(x, y, w, h, 7, border)
		u.box(x+1, y+1, w-2, h-2, 6, u.c.inputBg)
	}
	fontSize := 14
	if u.mini && id == "query" {
		fontSize = 13
	}
	f := u.font(fontSize)
	if f != e.font {
		sendMessage.Call(e.h, 0x30, f, 1)
		e.font = f
	}
	padLeft := 10
	if u.mini && id == "query" {
		padLeft = 8
	}
	if isSearch {
		iconCol := u.c.muted
		if focused {
			iconCol = u.c.accent
		}
		u.vectorIcon("search", x+9, y+(h-13)/2, 13, iconCol)
		padLeft = 27
	}
	editWidth := w - padLeft - 8
	if id == "query" && u.query != "" {
		clearW := 22
		editWidth -= clearW + 2
		u.iconButton("clearQuery", "close", "清空搜索", x+w-clearW-3, y+(h-20)/2, clearW, 20, "plain", 10, func() { u.clearQuery(); u.focus("query") })
	}
	editWidth = max(20, editWidth)
	editH := min(h-6, 20)
	r := u.rect(x+padLeft, y+(h-editH)/2, editWidth, editH)
	if r != e.r {
		procSetPos.Call(e.h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), noZOrder|noActivate)
		e.r = r
	}
	u.hit("edit-"+id, "", x, y, padLeft+editWidth+8, h, func() { u.focus(id) })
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
		u.focusNext = ""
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
func (u *nativeUI) scrollBy(delta int) {
	pos, limit := &u.scroll, u.maxScroll
	switch {
	case u.results:
		pos, limit = &u.firstCandidate, max(0, len(u.candidates)-u.visibleCandidates())
		delta = delta / 40
	case u.panel != "":
		pos = &u.scrollPanel
	case u.detail != nil:
		pos = &u.scoreScroll
	case u.drawer || (u.mx >= 0 && u.mx < u.railWidth):
		pos, limit = &u.railScroll, u.railMax
	}
	*pos = max(0, min(limit, *pos+delta))
	u.redraw()
}

// Only a focused EDIT owns text shortcuts. The parent window, native
// popups and the sign-in WebView keep their own Windows message handling.
func (u *nativeUI) key(m *winMessage) bool {
	if m.Msg != 0x100 || m.Hwnd == u.a.hwnd {
		return false
	}
	edit := u.focused()
	e := u.edits[edit]
	if e == nil || m.Hwnd != e.h || e.composing {
		return false
	}
	switch m.W {
	case 9, 27:
		u.closeResults()
		if m.W == 9 {
			next := map[string]string{"role": "token", "token": "role", "keyMain": "keyMini", "keyMini": "keyMain"}[edit]
			if next != "" && u.edits[next] != nil {
				u.focus(next)
				return true
			}
		}
		setFocus.Call(u.a.hwnd)
		return true
	case 13:
		switch edit {
		case "archiveName", "archiveMatch":
			u.searchArchives()
		case "guideSearch":
			u.submitGuide()
		case "query":
			u.lookup(true)
		case "role":
			if u.value("token") == "" {
				u.focus("token")
			} else {
				u.submitPanel()
			}
		default:
			u.submitPanel()
		}
		return true
	case 38, 40:
		if edit == "query" && len(u.candidates) > 0 {
			d := 1
			if m.W == 38 {
				d = -1
				if u.selected < 0 {
					u.selected = 0
				}
			}
			u.selected = (u.selected + d + len(u.candidates)) % len(u.candidates)
			u.firstCandidate = max(0, min(u.selected, max(u.firstCandidate, u.selected-u.visibleCandidates()+1)))
			u.redraw()
			return true
		}
	}
	return false
}

func (u *nativeUI) message(msg uint32, w, l uintptr) (uintptr, bool) {
	hwnd := u.a.hwnd
	switch msg {
	case 0x0006: // WM_ACTIVATE
		if u.panel == "guide" || u.panel == "patches" {
			if w&0xffff == 0 {
				u.timer(publicTimer, 0)
			} else {
				u.timer(publicTimer, 150) // Let activation and WM_SIZE finish before checking visibility.
			}
		}
	case 0xf:
		u.paint()
		return 0, true
	case 0x14:
		return 1, true
	case 0x1a, 0x31a:
		u.applyTheme()
	case 0x133: // WM_CTLCOLOREDIT
		setTextColor.Call(w, uintptr(u.c.ink))
		gdi.NewProc("SetBkColor").Call(w, uintptr(u.c.inputBg))
		setBrushColor.Call(w, uintptr(u.c.inputBg))
		return first(stockObject.Call(18)), true
	case 0x111:
		if u.panel == "guide" && w>>16 == 0x300 {
			if e := u.edits["guideSearch"]; e != nil && e.h == l {
				u.guide.query = u.value("guideSearch")
				u.scrollPanel = 0
				u.redraw()
			}
		}
		if u.panel == "patches" && w>>16 == 0x300 {
			if e := u.edits["patchQuery"]; e != nil && e.h == l {
				u.patches.query = u.value("patchQuery")
				u.scrollPanel = 0
				u.redraw()
			}
		}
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
		case publicTimer:
			u.checkVisiblePublicPage()
		case updateTimer:
			u.autoCheckUpdates()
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
		u.scrollBy(-int(int16(w>>16)) * 96 / 120)
		return 0, true
	case 0x203: // CS_DBLCLKS replaces the second WM_LBUTTONDOWN.
		return u.message(0x201, w, l)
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
			trackX, trackW := miniAlphaTrack(u.area.w)
			u.alpha = 70 + min(30, max(0, (x-trackX)*30/max(1, trackW)))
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
			if e.hint != "" && first(getFocus.Call()) != h && first(user.NewProc("GetWindowTextLengthW").Call(h)) == 0 {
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
