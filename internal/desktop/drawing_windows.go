// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"math"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// Window layout and hit testing share logical pixels. Direct2D scales logical
// DIP coordinates at full subpixel precision, while child HWNDs use device pixels.
type colorRef uintptr

func rgb(hex uint32) colorRef { return colorRef((hex&0xff)<<16 | hex&0xff00 | hex>>16) }

// Style B (Tactical Overwatch / Esports) dual theme tokens.
type palette struct {
	dark                                         bool
	bg, chrome, surface, elevated, soft, inputBg colorRef
	edge, edgeStrong, divider                    colorRef
	ink, sub, muted                              colorRef
	accent, accentHover, tint, accentRing        colorRef
	cyan, cyanBg                                 colorRef
	good, goodBg, goodEdge                       colorRef
	bad, badBg, badEdge                          colorRef
	draw, drawBg, drawEdge                       colorRef
	gold, goldBg                                 colorRef
	track                                        colorRef
}

var lightColors = palette{
	dark:        false,
	bg:          rgb(0xeceff5),
	chrome:      rgb(0xffffff),
	surface:     rgb(0xffffff),
	elevated:    rgb(0xffffff),
	soft:        rgb(0xf3f5fa),
	inputBg:     rgb(0xf5f7fb),
	edge:        rgb(0xdce3f0),
	edgeStrong:  rgb(0xc3cfe3),
	divider:     rgb(0xe7edf6),
	ink:         rgb(0x111b2e),
	sub:         rgb(0x354563),
	muted:       rgb(0x5b6c89),
	accent:      rgb(0xea580c),
	accentHover: rgb(0xc2410c),
	tint:        rgb(0xfff1e6),
	accentRing:  rgb(0xf97316),
	cyan:        rgb(0x0284c7),
	cyanBg:      rgb(0xe6f4fe),
	good:        rgb(0x0d8a72),
	goodBg:      rgb(0xe6f9f5),
	goodEdge:    rgb(0xb2e7dc),
	bad:         rgb(0xc81e45),
	badBg:       rgb(0xffecef),
	badEdge:     rgb(0xf7c1ce),
	draw:        rgb(0xb45309),
	drawBg:      rgb(0xfef6dc),
	drawEdge:    rgb(0xf5da8d),
	gold:        rgb(0xb45309),
	goldBg:      rgb(0xfef3c7),
	track:       rgb(0xdce3f0),
}

var darkColors = palette{
	dark:        true,
	bg:          rgb(0x0a0f1a),
	chrome:      rgb(0x0f1727),
	surface:     rgb(0x131d31),
	elevated:    rgb(0x19253d),
	soft:        rgb(0x1a2640),
	inputBg:     rgb(0x0c1322),
	edge:        rgb(0x243556),
	edgeStrong:  rgb(0x324873),
	divider:     rgb(0x1e2d4b),
	ink:         rgb(0xf4f7ff),
	sub:         rgb(0xc2d1eb),
	muted:       rgb(0x879dc2),
	accent:      rgb(0xf97316),
	accentHover: rgb(0xfb923c),
	tint:        rgb(0x2d211b),
	accentRing:  rgb(0xf97316),
	cyan:        rgb(0x38bdf8),
	cyanBg:      rgb(0x122a40),
	good:        rgb(0x2dd4bf),
	goodBg:      rgb(0x103028),
	goodEdge:    rgb(0x1e524a),
	bad:         rgb(0xfb7185),
	badBg:       rgb(0x2d1624),
	badEdge:     rgb(0x59263c),
	draw:        rgb(0xfbbf24),
	drawBg:      rgb(0x2c2414),
	drawEdge:    rgb(0x59461c),
	gold:        rgb(0xfcd34d),
	goldBg:      rgb(0x302612),
	track:       rgb(0x223150),
}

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
	dc          uintptr
	d2d         *d2dEngine
	gdiRetry    bool
	dpi         int
	area        region
	c           palette
	fonts       map[int]uintptr
	hits        []target
	mx, my      int
	hover, down string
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

func (c *canvas) useD2D() bool { return c.d2d != nil && c.d2d.active }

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
	if c.useD2D() {
		c.d2d.pushClip(float32(x), float32(y), float32(w), float32(h))
		return func() { c.d2d.popClip(); c.area = old }
	}
	state := first(gdi.NewProc("SaveDC").Call(c.dc))
	r := c.rect(x, y, w, h)
	gdi.NewProc("IntersectClipRect").Call(c.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	return func() { gdi.NewProc("RestoreDC").Call(c.dc, state); c.area = old }
}

func (c *canvas) box(x, y, w, h, radius int, fill colorRef) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), fill, 1)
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

func (c *canvas) borderBox(x, y, w, h, radius int, fill, border colorRef) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), fill, 1)
		c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), 1.0, border, 1)
		return
	}
	c.box(x, y, w, h, radius, border)
	c.box(x+1, y+1, w-2, h-2, max(0, radius-1), fill)
}

func (c *canvas) card(x, y, w, h, radius int, topGlow bool) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.drawShadow(float32(x), float32(y), float32(w), float32(h), float32(radius), c.c.dark, 1)
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), c.c.surface, 1)
		c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), 1.0, c.c.edge, 1)
		if topGlow {
			alpha := float32(0.55)
			if c.c.dark {
				alpha = 0.72
			}
			inset := float32(min(radius, 10))
			c.d2d.drawTopGlow(float32(x)+inset, float32(y)+0.5, float32(w)-2*inset, 1.25, c.c.accent, c.c.cyan, alpha)
		}
		return
	}
	c.box(x, y, w, h, radius, c.c.surface)
}

func (c *canvas) elevatedCard(x, y, w, h, radius int, topGlow bool) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.drawShadow(float32(x), float32(y), float32(w), float32(h), float32(radius), c.c.dark, 2)
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), c.c.elevated, 1)
		c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), 1.0, c.c.edgeStrong, 1)
		if topGlow {
			alpha := float32(0.55)
			if c.c.dark {
				alpha = 0.75
			}
			inset := float32(min(radius, 12))
			c.d2d.drawTopGlow(float32(x)+inset, float32(y)+0.5, float32(w)-2*inset, 1.4, c.c.accent, c.c.cyan, alpha)
		}
		return
	}
	c.box(x, y, w, h, radius, c.c.surface)
}

func (c *canvas) hairline(x, y, w, h int, col colorRef) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.fillRect(float32(x), float32(y), float32(w), float32(h), col, 1)
		return
	}
	c.box(x, y, w, h, 0, col)
}

func (c *canvas) progressBar(x, y, w, h int, ratio float64, fill, fill2 colorRef) {
	if w < 2 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	ratio = max(0, min(1, ratio))
	r := float32(h) / 2
	if c.useD2D() {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), r, c.c.track, 1)
		fw := float32(w) * float32(ratio)
		if fw >= 1 {
			if fill2 != 0 && fill2 != fill {
				c.d2d.fillRoundRectLinear(float32(x), float32(y), max(float32(h), fw), float32(h), r, true, []d2dGradientStop{
					{0, d2dColor(fill, 1)},
					{1, d2dColor(fill2, 1)},
				})
			} else {
				c.d2d.fillRoundRect(float32(x), float32(y), max(float32(h), fw), float32(h), r, fill, 1)
			}
		}
		return
	}
	c.box(x, y, w, h, h/2, c.c.track)
	if fw := int(math.Round(float64(w) * ratio)); fw > 0 {
		c.box(x, y, fw, h, h/2, fill)
	}
}

func (c *canvas) dualCompareBar(x, y, w, h, share int, valid bool) {
	if w < 4 || h < 2 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	r := float32(h) / 2
	if !c.useD2D() {
		if !valid {
			c.box(x, y, w, h, h/2, c.c.track)
			return
		}
		c.box(x, y, w, h, h/2, c.c.bad)
		if share > 0 {
			c.box(x, y, w*share/100, h, h/2, c.c.cyan)
		}
		return
	}
	if !valid {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), r, c.c.track, 1)
		return
	}
	c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), r, c.c.bad, 0.92)
	if share > 0 {
		aw := float32(w) * float32(min(100, share)) / 100.0
		c.d2d.fillRoundRect(float32(x), float32(y), aw, float32(h), r, c.c.cyan, 0.95)
		if share < 100 && aw > 3 && float32(w)-aw > 3 {
			// Crisp 1.5px tactical separator between ally cyan and enemy crimson.
			c.d2d.fillRect(float32(x)+aw-0.75, float32(y)-0.5, 1.5, float32(h)+1, c.c.surface, 1)
		}
	}
}

func (c *canvas) arcRing(cx, cy, radius, thickness float32, pct float64, fill colorRef) {
	if !c.useD2D() {
		return
	}
	c.d2d.drawArcRing(cx, cy, radius, thickness, float32(pct), c.c.track, 1, fill, 1)
}

func (c *canvas) rankGlow(x, y, w, h, radius int, tier colorRef, cx, cy, rx, ry, strength float32) {
	if !c.useD2D() || strength <= 0 || w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	c.d2d.fillRoundRectRadial(float32(x), float32(y), float32(w), float32(h), float32(radius), cx, cy, rx, ry, []d2dGradientStop{
		{0.0, d2dColor(tier, strength)},
		{0.65, d2dColor(tier, strength*0.28)},
		{1.0, d2dColor(tier, 0)},
	})
}

func (c *canvas) pill(x, y, w, h, radius int, fill, border, ink colorRef, size int, mono bool, label string) {
	if w < 1 || h < 1 || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), fill, 1)
		if border != 0 {
			c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), float32(radius), 1.0, border, 0.85)
		}
	} else {
		c.box(x, y, w, h, radius, fill)
	}
	if mono {
		c.monoCenter(x+2, y, w-4, h, size, ink, label)
	} else {
		c.center(x+2, y, w-4, h, size, ink, label)
	}
}

// These Windows 10/11 Segoe MDL2 Assets glyphs keep icon-only controls
// visible when Direct2D cannot initialize or has lost its render target.
var fallbackGlyphs = map[string]string{
	"menu": "\uE700", "search": "\uE721", "minimize": "\uE921", "close": "\uE8BB", "expand": "\uE740",
	"quick": "\uE81C", "self": "\uE77B", "copy": "\uE8C8", "settings": "\uE713",
	"refresh": "\uE72C", "star": "\uE734", "starFill": "\uE735", "opacity": "\uE706",
	"grip": "\uE784", "resize": "\uE788", "chevronRight": "\uE76C", "back": "\uE76B",
}

func (c *canvas) systemGlyph(x, y, w, h, size int, col colorRef, glyph string) {
	if glyph == "" {
		return
	}
	height := c.px(size)
	key := 10000 + height
	if c.fonts[key] == 0 {
		c.fonts[key] = first(gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe MDL2 Assets")))))
	}
	selectObject.Call(c.dc, c.fonts[key])
	setTextColor.Call(c.dc, uintptr(col))
	r := c.rect(x, y, w, h)
	drawText.Call(c.dc, uintptr(unsafe.Pointer(wide(glyph))), 1, uintptr(unsafe.Pointer(&r)), 0x25)
}

func (c *canvas) vectorIcon(name string, x, y, size int, col colorRef) {
	if y+size < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if !c.useD2D() {
		c.systemGlyph(x-1, y-1, size+2, size+2, size, col, fallbackGlyphs[name])
		return
	}
	c.d2d.drawVectorIcon(name, float32(x), float32(y), float32(size), col, 1)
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

func (c *canvas) drawLabel(x, y, w, h, size int, mono bool, ink colorRef, value string, align uintptr) {
	if w <= 0 || h <= 0 || value == "" || y+h < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	if c.useD2D() {
		bold := size < 0
		pxSize := float32(size)
		if bold {
			pxSize = -pxSize
		}
		dwAlign := uint32(dwriteAlignLeading)
		switch align {
		case 1:
			dwAlign = dwriteAlignCenter
		case 2:
			dwAlign = dwriteAlignTrailing
		}
		c.d2d.drawText(float32(x), float32(y), float32(w), float32(h), pxSize, bold, mono, dwAlign, ink, 1, value)
		return
	}
	selectObject.Call(c.dc, c.font(size))
	setTextColor.Call(c.dc, uintptr(ink))
	r := c.rect(x, y, w, h)
	value = strings.ReplaceAll(value, "\x00", "")
	drawText.Call(c.dc, uintptr(unsafe.Pointer(wide(value))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824|align)
}

func (c *canvas) label(x, y, w, h, size int, ink colorRef, value string, align uintptr) {
	c.drawLabel(x, y, w, h, size, false, ink, value, align)
}
func (c *canvas) text(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, false, ink, value, 0)
}
func (c *canvas) center(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, false, ink, value, 1)
}
func (c *canvas) right(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, false, ink, value, 2)
}
func (c *canvas) monoText(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, true, ink, value, 0)
}
func (c *canvas) monoCenter(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, true, ink, value, 1)
}
func (c *canvas) monoRight(x, y, w, h, size int, ink colorRef, value string) {
	c.drawLabel(x, y, w, h, size, true, ink, value, 2)
}

func (c *canvas) hit(id, hint string, x, y, w, h int, fn func()) bool {
	r := c.area.intersect(region{x, y, w, h})
	if r.w <= 0 || r.h <= 0 {
		return false
	}
	c.hits = append(c.hits, target{r, id, hint, fn})
	return c.hover == id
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
	ink, fill, border := c.c.ink, c.c.soft, c.c.edge
	plain := false
	primaryGrad := false
	size := 13
	switch style {
	case "primary":
		ink, fill, border, primaryGrad, size = rgb(0xffffff), c.c.accent, c.c.accent, true, -13
	case "active":
		ink, fill, border, size = c.c.accent, c.c.tint, c.c.accentRing, -13
	case "link":
		ink, plain, border = c.c.cyan, true, 0
	case "plain":
		ink, plain, border = c.c.sub, true, 0
	case "danger":
		ink, fill, border = c.c.bad, c.c.badBg, c.c.badEdge
	}
	hot := false
	if fn == nil {
		ink, fill, border, primaryGrad = c.c.muted, c.c.soft, c.c.divider, false
	} else if c.hit(id, "", x, y, w, h, fn) {
		hot = true
		plain = false
		switch style {
		case "danger":
			ink, fill, border = rgb(0xffffff), rgb(0xc81e45), rgb(0xf43f5e)
		case "primary":
			ink, fill, border = rgb(0xffffff), c.c.accentHover, c.c.accentHover
		case "active":
			ink, fill, border = rgb(0xffffff), c.c.accent, c.c.accentHover
		case "link":
			ink, fill, border = c.c.cyan, c.c.cyanBg, c.c.cyan
		default:
			ink, fill, border = c.c.ink, c.c.elevated, c.c.edgeStrong
			if !c.c.dark {
				fill = c.c.tint
				border = c.c.accentRing
				ink = c.c.accent
			}
		}
	}
	if !plain {
		if c.useD2D() {
			if primaryGrad {
				c1, c2 := c.c.accent, rgb(0xfb923c)
				if hot {
					c1, c2 = c.c.accentHover, c.c.accent
				}
				c.d2d.fillRoundRectLinear(float32(x), float32(y), float32(w), float32(h), 6, true, []d2dGradientStop{
					{0, d2dColor(c1, 1)},
					{1, d2dColor(c2, 1)},
				})
			} else {
				c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), 6, fill, 1)
				if border != 0 {
					a := float32(0.85)
					if style == "active" {
						a = 0.55
						if hot {
							a = 1.0
						}
					}
					c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), 6, 1.0, border, a)
				}
			}
		} else {
			c.box(x, y, w, h, 6, fill)
		}
	}
	ty := y
	if c.down == id {
		ty++
	}
	c.center(x+2, ty, w-4, h, size, ink, label)
}

func (c *canvas) iconButton(id, icon, hint string, x, y, w, h int, style string, iconSize int, fn func()) {
	ink, fill, border := c.c.muted, c.c.soft, colorRef(0)
	plain := true
	switch style {
	case "active":
		ink, fill, border, plain = c.c.accent, c.c.tint, c.c.accentRing, false
	case "danger":
		ink = c.c.bad
	case "soft":
		ink, fill, border, plain = c.c.sub, c.c.soft, c.c.edge, false
	}
	hot := false
	if fn == nil {
		ink = c.c.edgeStrong
	} else if c.hit(id, hint, x, y, w, h, fn) {
		hot = true
		plain = false
		switch style {
		case "danger":
			ink, fill, border = rgb(0xffffff), rgb(0xc81e45), rgb(0xf43f5e)
		case "active":
			ink, fill, border = rgb(0xffffff), c.c.accent, c.c.accent
		default:
			ink, fill, border = c.c.ink, c.c.soft, c.c.edgeStrong
			if style == "close" {
				ink, fill, border = rgb(0xffffff), rgb(0xc42b1c), rgb(0xc42b1c)
			}
		}
	}
	if !plain && !c.useD2D() {
		c.box(x, y, w, h, 6, fill)
	} else if !plain {
		c.d2d.fillRoundRect(float32(x), float32(y), float32(w), float32(h), 6, fill, 1)
		if border != 0 {
			a := float32(0.75)
			if hot {
				a = 0.95
			}
			c.d2d.strokeRoundRect(float32(x), float32(y), float32(w), float32(h), 6, 1.0, border, a)
		}
	}
	iy := y + (h-iconSize)/2
	if c.down == id {
		iy++
	}
	c.vectorIcon(icon, x+(w-iconSize)/2, iy, iconSize, ink)
}

func (u *nativeUI) scrollbar(x, y, h, total, offset int) {
	if total <= h || h < 1 {
		return
	}
	length := min(h, max(24, h*h/total))
	top := y + (h-length)*offset/(total-h)
	if u.useD2D() {
		alpha := float32(0.38)
		if u.dragScroll != nil || strings.HasPrefix(u.hover, "scroll-") {
			alpha = 0.72
		}
		u.d2d.fillRoundRect(float32(x), float32(top), 4, float32(length), 2, u.c.muted, alpha)
	} else {
		u.box(x, top, 4, length, 2, u.c.muted)
	}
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
	width, height := int(client.Right), int(client.Bottom)
	u.dpi = int(dpiOf(hwnd))
	if !u.a.mini && u.panel != "scan" {
		factor := 100
		scale := u.a.prefs.Scale
		if u.panel == "preferences" && u.draft.Scale != "" {
			scale = u.draft.Scale
		}
		switch scale {
		case "compact":
			factor = 90
		case "large":
			factor = 112
		case "auto":
			if u.dip(width) >= 1500 {
				factor = 108
			}
		}
		u.dpi = min(u.dpi*factor/100, max(1, width*96/672), max(1, height*96/421))
	} else if u.a.mini {
		u.dpi = min(u.dpi, max(1, width*96/328), max(1, height*96/225))
	}
	w, h := u.dip(width), u.dip(height)
	u.area = region{0, 0, w, h}
	u.hits = u.hits[:0]
	for _, e := range u.edits {
		e.used = false
	}

	if u.d2d == nil {
		u.d2d = &d2dEngine{}
	}
	usedD2D := !u.gdiRetry && u.d2d.beginFrame(screen, width, height, u.dpi, u.c.bg)
	u.gdiRetry = false
	var fallbackMem, fallbackBmp, fallbackOld uintptr
	if usedD2D {
		u.dc = u.d2d.memDC
	} else {
		fallbackMem = first(gdi.NewProc("CreateCompatibleDC").Call(screen))
		if fallbackMem == 0 {
			return
		}
		defer gdi.NewProc("DeleteDC").Call(fallbackMem)
		fallbackBmp = first(gdi.NewProc("CreateCompatibleBitmap").Call(screen, uintptr(width), uintptr(height)))
		if fallbackBmp == 0 {
			return
		}
		defer deleteObject.Call(fallbackBmp)
		fallbackOld = first(selectObject.Call(fallbackMem, fallbackBmp))
		defer selectObject.Call(fallbackMem, fallbackOld)
		u.dc = fallbackMem
		selectObject.Call(u.dc, first(stockObject.Call(18)))
		selectObject.Call(u.dc, first(stockObject.Call(8)))
		gdi.NewProc("SetBkMode").Call(u.dc, 1)
		u.box(0, 0, w+2, h+2, 0, u.c.bg)
	}

	u.drawWithPreview(w, h)
	if !u.mini {
		u.drawWindowButtons(w)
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
	u.drawOverlayFeedback(w, h)

	if usedD2D {
		if !u.d2d.endFrame(screen) {
			// Paint one complete fallback frame without spinning if the GPU
			// stays unavailable. The next user action can recreate Direct2D.
			u.gdiRetry = true
			u.redraw()
		}
	} else {
		gdi.NewProc("BitBlt").Call(screen, 0, 0, uintptr(width), uintptr(height), u.dc, 0, 0, 0x00cc0020)
	}
}

func (u *nativeUI) drawOverlayFeedback(w, h int) {
	if u.notice != "" && u.panel != "scan" {
		tw := min(w-24, max(168, 15*len([]rune(u.notice))+40))
		tx, ty := (w-tw)/2, h-52
		if u.useD2D() {
			u.d2d.drawShadow(float32(tx), float32(ty), float32(tw), 38, 9, true, 2)
			bg, border, ink := rgb(0x162238), u.c.accent, rgb(0xf4f7ff)
			if !u.c.dark {
				bg, border, ink = rgb(0x111b2e), u.c.accent, rgb(0xffffff)
			}
			u.d2d.fillRoundRect(float32(tx), float32(ty), float32(tw), 38, 9, bg, 0.96)
			u.d2d.strokeRoundRect(float32(tx), float32(ty), float32(tw), 38, 9, 1.0, border, 0.7)
			u.center(tx+10, ty, tw-20, 38, 13, ink, u.notice)
		} else {
			u.box(tx, ty, tw, 38, 9, rgb(0x162238))
			u.center(tx+10, ty, tw-20, 38, 13, rgb(0xffffff), u.notice)
		}
		return
	}
	t := u.at(u.mx, u.my)
	if t.hint == "" || t.id != u.hover || !u.tip {
		return
	}
	lines := strings.Split(t.hint, "\n")
	tw, th := 0, len(lines)*20+14
	for _, line := range lines {
		tw = max(tw, min(w-20, len([]rune(line))*13+26))
	}
	x, y := max(6, min(w-tw-8, u.mx+10)), max(6, min(h-th-8, u.my+20))
	if u.mini && y < t.y+t.h && t.y >= th+32 {
		y = t.y - th - 4
	}
	if u.useD2D() {
		u.d2d.drawShadow(float32(x), float32(y), float32(tw), float32(th), 7, true, 2)
		bg, border, ink := rgb(0x141f34), rgb(0x324873), rgb(0xf4f7ff)
		if !u.c.dark {
			bg, border, ink = rgb(0x111b2e), rgb(0x2a3b60), rgb(0xffffff)
		}
		u.d2d.fillRoundRect(float32(x), float32(y), float32(tw), float32(th), 7, bg, 0.97)
		u.d2d.strokeRoundRect(float32(x), float32(y), float32(tw), float32(th), 7, 1.0, border, 0.9)
		for i, line := range lines {
			u.text(x+10, y+7+i*20, tw-20, 20, 12, ink, line)
		}
		return
	}
	u.box(x, y, tw, th, 6, rgb(0x162238))
	for i, line := range lines {
		u.text(x+10, y+7+i*20, tw-20, 20, 12, rgb(0xffffff), line)
	}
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
