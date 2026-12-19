package desktop

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// Window layout and hit testing share logical pixels. Only GDI and HWND
// boundaries use device pixels, including when moving across monitors.
type colorRef uintptr

func rgb(hex uint32) colorRef { return colorRef((hex&0xff)<<16 | hex&0xff00 | hex>>16) }

type palette struct {
	bg, surface, soft, edge, ink, muted, accent, tint, good, goodBg, bad, badBg, gold colorRef
}

var lightColors = palette{
	rgb(0xf2f6fb), rgb(0xffffff), rgb(0xf0f4f9), rgb(0xdce5ef), rgb(0x172d49), rgb(0x526982),
	rgb(0x225bd7), rgb(0xe6efff), rgb(0x08795b), rgb(0xd8f5e3), rgb(0xb8374e), rgb(0xffe1e4), rgb(0x8b5900)}
var darkColors = palette{
	rgb(0x101926), rgb(0x192638), rgb(0x223348), rgb(0x31465d), rgb(0xe5eefc), rgb(0xa1b4cd),
	rgb(0x8fb7ff), rgb(0x233f68), rgb(0x62e0b7), rgb(0x123f32), rgb(0xff93a2), rgb(0x502832), rgb(0xffcc63)}

func (u *nativeUI) applyTheme() {
	u.animations = !u.a.prefs.ReduceMotion && clientAnimationsEnabled()
	dark := u.a.prefs.Theme == "dark"
	if u.a.prefs.Theme == "system" {
		k, err := registry.OpenKey(registry.CURRENT_USER, "Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize", registry.QUERY_VALUE)
		if err == nil {
			v, _, e := k.GetIntegerValue("AppsUseLightTheme")
			k.Close()
			dark = e == nil && v == 0
		}
	}
	u.c = lightColors
	if dark {
		u.c = darkColors
	}
	u.a.background(dark)
	for _, e := range u.edits {
		invalidate.Call(e.h, 0, 1)
	}
	u.redraw()
}

type region struct{ x, y, w, h int }

func (r region) contains(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }
func (r region) intersect(b region) region {
	x, y := max(r.x, b.x), max(r.y, b.y)
	return region{x, y, min(r.x+r.w, b.x+b.w) - x, min(r.y+r.h, b.y+b.h) - y}
}

type target struct {
	region
	id, hint string
	run      func()
}
type canvas struct {
	dc               uintptr
	dpi              int
	area             region
	c                palette
	fonts            map[int]uintptr
	hits             []target
	mx, my           int
	hover, down, tab string
}
type paintStruct struct {
	dc              uintptr
	erase           int32
	rc              Rect
	restore, update int32
	reserved        [32]byte
}

var (
	invalidate    = user.NewProc("InvalidateRect")
	selectObject  = gdi.NewProc("SelectObject")
	deleteObject  = gdi.NewProc("DeleteObject")
	stockObject   = gdi.NewProc("GetStockObject")
	setBrushColor = gdi.NewProc("SetDCBrushColor")
	setTextColor  = gdi.NewProc("SetTextColor")
	drawText      = user.NewProc("DrawTextW")
	roundRect     = gdi.NewProc("RoundRect")
	fillRect      = user.NewProc("FillRect")
)

func (c *canvas) px(n int) int {
	if n < 0 {
		return -c.px(-n)
	}
	return (n*c.dpi + 48) / 96
}
func (c *canvas) dip(n int) int {
	if c.dpi <= 0 {
		return n
	}
	return (n*96 + c.dpi/2) / c.dpi
}
func (c *canvas) rect(x, y, w, h int) Rect {
	return Rect{int32(c.px(x)), int32(c.px(y)), int32(c.px(x + w)), int32(c.px(y + h))}
}
func (c *canvas) clip(x, y, w, h int) func() {
	old := c.area
	c.area = c.area.intersect(region{x, y, w, h})
	state := first(gdi.NewProc("SaveDC").Call(c.dc))
	r := c.rect(x, y, w, h)
	gdi.NewProc("IntersectClipRect").Call(c.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	return func() { gdi.NewProc("RestoreDC").Call(c.dc, state); c.area = old }
}

func (c *canvas) box(x, y, w, h, radius int, fill colorRef) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	r := c.rect(x, y, w, h)
	setBrushColor.Call(c.dc, uintptr(fill))
	if radius <= 0 {
		fillRect.Call(c.dc, uintptr(unsafe.Pointer(&r)), first(stockObject.Call(18)))
	} else {
		d := uintptr(c.px(2 * radius))
		roundRect.Call(c.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right)+1, uintptr(r.Bottom)+1, d, d)
	}
}
func (c *canvas) font(size int) uintptr {
	key := c.px(size)
	if f := c.fonts[key]; f != 0 {
		return f
	}
	height, weight := key, uintptr(400)
	if height < 0 {
		height = -height
		weight = 700
	}
	h := first(gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI")))))
	c.fonts[key] = h
	return h
}
func (c *canvas) label(x, y, w, h, size int, ink colorRef, value string, align uintptr) {
	if w <= 0 || h <= 0 || value == "" || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	selectObject.Call(c.dc, c.font(size))
	setTextColor.Call(c.dc, uintptr(ink))
	r := c.rect(x, y, w, h)
	value = strings.ReplaceAll(value, "\x00", "")
	drawText.Call(c.dc, uintptr(unsafe.Pointer(wide(value))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824|align) // NOPREFIX, SINGLELINE, VCENTER, END_ELLIPSIS
}
func (c *canvas) text(x, y, w, h, size int, ink colorRef, value string) {
	c.label(x, y, w, h, size, ink, value, 0)
}
func (c *canvas) center(x, y, w, h, size int, ink colorRef, value string) {
	c.label(x, y, w, h, size, ink, value, 1)
}
func (c *canvas) right(x, y, w, h, size int, ink colorRef, value string) {
	c.label(x, y, w, h, size, ink, value, 2)
}

func (c *canvas) hit(id, hint string, x, y, w, h int, fn func()) bool {
	r := c.area.intersect(region{x, y, w, h})
	if r.w <= 0 || r.h <= 0 {
		return false
	}
	c.hits = append(c.hits, target{r, id, hint, fn})
	return c.hover == id || c.tab == id
}
func (c *canvas) at(x, y int) target {
	for i := len(c.hits) - 1; i >= 0; i-- {
		if t := c.hits[i]; t.contains(x, y) {
			return t
		}
	}
	return target{}
}
func (c *canvas) button(id, label string, x, y, w, h int, style string, fn func()) {
	ink, fill := c.c.ink, c.c.soft
	plain := false
	switch style {
	case "primary":
		ink, fill = rgb(0xffffff), rgb(0x235edb)
	case "active":
		ink, fill = c.c.accent, c.c.tint
	case "link":
		ink, plain = c.c.accent, true
	case "plain":
		plain = true
	case "danger":
		ink, fill = c.c.bad, c.c.badBg
	}
	if fn == nil {
		ink, fill = c.c.muted, c.c.soft
	} else if c.hit(id, "", x, y, w, h, fn) {
		plain = false
		switch style {
		case "danger":
			ink, fill = rgb(0xffffff), rgb(0xb82945)
		case "primary", "active":
			ink, fill = rgb(0xffffff), rgb(0x174eba)
		default:
			ink, fill = c.c.accent, c.c.tint
		}
	}
	if !plain {
		c.box(x, y, w, h, 7, fill)
	}
	if c.down == id {
		y++
	}
	c.center(x+2, y, w-4, h, 13, ink, label)
}
func (u *nativeUI) scrollbar(x, y, h, total, offset int) {
	if total <= h || h < 1 {
		return
	}
	length := min(h, max(22, h*h/total))
	top := y + (h-length)*offset/(total-h)
	u.box(x, top, 4, length, 2, u.c.muted)
	if h == length {
		return
	}
	id := "scroll-content"
	pos := &u.scroll
	step := 1
	switch {
	case u.results && len(u.candidates) > 0 && total == len(u.candidates)*38:
		id = "scroll-candidates"
		pos = &u.firstCandidate
		step = 38
	case u.panel != "":
		pos = &u.scrollPanel
	case u.detail != nil:
		pos = &u.scoreScroll
	case x < u.railWidth:
		pos = &u.railScroll
		id = "scroll-rail"
	}
	u.hit(id, "", x-4, y, 12, h, func() {
		anchor := u.my - top
		if anchor < 0 || anchor >= length {
			anchor = length / 2
		}
		u.dragScroll = func(my int) {
			*pos = (total - h) * max(0, min(h-length, my-y-anchor)) / (h - length) / step
			u.redraw()
		}
	})
}

func (u *nativeUI) paint() {
	var ps paintStruct
	hwnd := u.a.hwnd
	screen := first(user.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps))))
	defer func() { user.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps))) }()
	var client Rect
	user.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
	if client.Right < 1 || client.Bottom < 1 || screen == 0 {
		return
	}
	width, height := uintptr(client.Right), uintptr(client.Bottom)
	u.dc = first(gdi.NewProc("CreateCompatibleDC").Call(screen))
	if u.dc == 0 {
		return
	}
	defer gdi.NewProc("DeleteDC").Call(u.dc)
	bitmap := first(gdi.NewProc("CreateCompatibleBitmap").Call(screen, width, height))
	if bitmap == 0 {
		return
	}
	defer deleteObject.Call(bitmap)
	old := first(selectObject.Call(u.dc, bitmap))
	defer selectObject.Call(u.dc, old)
	selectObject.Call(u.dc, first(stockObject.Call(18))) // DC_BRUSH
	selectObject.Call(u.dc, first(stockObject.Call(8)))  // NULL_PEN
	gdi.NewProc("SetBkMode").Call(u.dc, 1)
	u.dpi = int(dpiOf(hwnd))
	if !u.a.mini && u.panel != "scan" {
		factor := 100
		scale := u.a.prefs.Scale
		if u.panel == "settings" && u.draft.Scale != "" {
			scale = u.draft.Scale
		}
		switch scale {
		case "compact":
			factor = 90
		case "large":
			factor = 112
		case "auto":
			if u.dip(int(width)) >= 1500 {
				factor = 108
			}
		}
		u.dpi = min(u.dpi*factor/100, max(1, int(width)*96/672), max(1, int(height)*96/421))
	} else if u.a.mini {
		u.dpi = min(u.dpi, max(1, int(width)*96/328), max(1, int(height)*96/225))
	}
	w, h := u.dip(int(width)), u.dip(int(height))
	u.area = region{0, 0, w, h}
	u.hits = u.hits[:0]
	for _, e := range u.edits {
		e.used = false
	}
	u.box(0, 0, w+2, h+2, 0, u.c.bg)
	u.layout(w, h)
	if u.tab != "" {
		for _, t := range u.hits {
			if t.id == u.tab && t.run != nil {
				r := u.rect(t.x-1, t.y-1, t.w+2, t.h+2)
				setBrushColor.Call(u.dc, uintptr(u.c.accent))
				user.NewProc("FrameRect").Call(u.dc, uintptr(unsafe.Pointer(&r)), first(stockObject.Call(18)))
				break
			}
		}
	}
	for id, e := range u.edits {
		if !e.used {
			procDestroy.Call(e.h)
			delete(u.edits, id)
		}
	}
	if u.focusNext != "" && u.edits[u.focusNext] != nil {
		u.focus(u.focusNext)
	}
	if u.notice != "" && u.panel != "scan" {
		tw := min(w-24, max(160, 16*len([]rune(u.notice))+36))
		u.box((w-tw)/2, h-52, tw, 39, 9, rgb(0x20395b))
		u.center((w-tw)/2+10, h-52, tw-20, 39, 13, rgb(0xffffff), u.notice)
	} else if t := u.at(u.mx, u.my); t.hint != "" && t.id == u.hover && u.tip {
		lines := strings.Split(t.hint, "\n")
		tw, th := 0, len(lines)*21+14
		for _, line := range lines {
			tw = max(tw, min(w-20, len([]rune(line))*14+24))
		}
		x, y := min(w-tw-8, u.mx+10), min(h-th-8, u.my+22)
		if u.mini && y < t.y+t.h && t.y >= th+40 {
			y = t.y - th - 4
		}
		u.box(x, y, tw, th, 6, rgb(0x20395b))
		for i, line := range lines {
			u.text(x+10, y+7+i*21, tw-20, 21, 13, rgb(0xffffff), line)
		}
	}
	gdi.NewProc("BitBlt").Call(screen, 0, 0, width, height, u.dc, 0, 0, 0x00cc0020)
}

// The Win32 TRACKMOUSEEVENT structure has pointer-sized alignment.
type mouseTrack struct {
	size, flags uint32
	hwnd        uintptr
	hoverTime   uint32
}

func trackLeave(hwnd uintptr) {
	t := mouseTrack{flags: 2, hwnd: hwnd}
	t.size = uint32(unsafe.Sizeof(t))
	user.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&t)))
}
