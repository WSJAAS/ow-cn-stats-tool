// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"math"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	d2dDLL           = windows.NewLazySystemDLL("d2d1.dll")
	dwDLL            = windows.NewLazySystemDLL("dwrite.dll")
	d2dCreateFactory = d2dDLL.NewProc("D2D1CreateFactory")
	dwCreateFactory  = dwDLL.NewProc("DWriteCreateFactory")
)

var (
	// ID2D1Factory {06152247-6f50-465a-9245-118bfd3b6007}
	iidD2D1Factory = windows.GUID{
		Data1: 0x06152247, Data2: 0x6f50, Data3: 0x465a,
		Data4: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07},
	}
	// IDWriteFactory {b859ee5a-d838-4b5b-a2e8-1adc7d93db48}
	iidDWriteFactory = windows.GUID{
		Data1: 0xb859ee5a, Data2: 0xd838, Data3: 0x4b5b,
		Data4: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48},
	}
)

const (
	dxgiFormatBGRA8      = 87
	d2dAlphaPremul       = 1
	d2dAlphaIgnore       = 3
	d2dAATextClearType   = 1
	d2dAATextGrayscale   = 2
	d2dAAVisualPerPrim   = 0
	d2dInterpLinear      = 1
	d2dExtendClamp       = 0
	d2dFillAlternate     = 0
	d2dSweepCCW          = 0
	d2dSweepCW           = 1
	d2dArcSmall          = 0
	d2dArcLarge          = 1
	d2dCapRound          = 2
	d2dJoinRound         = 2
	dwriteAlignLeading   = 0
	dwriteAlignTrailing  = 1
	dwriteAlignCenter    = 2
	dwriteParaCenter     = 2
	dwriteNoWrap         = 1
	dwriteTrimChar       = 1
	dwriteWeightNormal   = 400
	dwriteWeightSemiBold = 600
	dwriteWeightBold     = 700
)

type d2dColorF struct{ r, g, b, a float32 }
type d2dPoint2F struct{ x, y float32 }
type d2dSizeF struct{ w, h float32 }
type d2dRectF struct{ left, top, right, bottom float32 }
type d2dRoundedRect struct {
	rect   d2dRectF
	rx, ry float32
}
type d2dEllipse struct {
	point  d2dPoint2F
	rx, ry float32
}
type d2dMatrix3x2 struct{ m11, m12, m21, m22, dx, dy float32 }
type d2dPixelFormat struct{ format, alphaMode uint32 }
type d2dRenderTargetProps struct {
	typ        uint32
	pixel      d2dPixelFormat
	dpiX, dpiY float32
	usage      uint32
	minLevel   uint32
}
type d2dBitmapProps struct {
	pixel      d2dPixelFormat
	dpiX, dpiY float32
}
type d2dBitmapBrushProps struct {
	extendX, extendY, interp uint32
}
type d2dBrushProps struct {
	opacity   float32
	transform d2dMatrix3x2
}
type d2dGradientStop struct {
	position float32
	color    d2dColorF
}
type d2dLinearGradProps struct {
	start, end d2dPoint2F
}
type d2dRadialGradProps struct {
	center, offset d2dPoint2F
	rx, ry         float32
}
type d2dArcSegment struct {
	point          d2dPoint2F
	size           d2dSizeF
	rotationAngle  float32
	sweepDirection uint32
	arcSize        uint32
}
type d2dStrokeStyleProps struct {
	startCap, endCap, dashCap, lineJoin uint32
	miterLimit                          float32
	dashStyle                           uint32
	dashOffset                          float32
}
type dwriteTrimming struct {
	granularity, delimiter, delimiterCount uint32
}

type textFormatKey struct {
	family string
	size10 int // font size in tenths of DIP
	weight uint32
	align  uint32
}

type cachedBitmap struct {
	bmp  *comObject
	w, h int
}

type d2dEngine struct {
	d2dFactory  *comObject
	dwFactory   *comObject
	rt          *comObject
	solid       *comObject
	bmpBrush    *comObject
	roundStroke *comObject

	formats  map[textFormatKey]*comObject
	bitmaps  map[iconKey]cachedBitmap
	bmpDPI   int
	logoBmp  map[int]cachedBitmap
	avatarB  *comObject
	avatarId *avatarBitmap

	monoFont  string
	glyphFont string

	memDC  uintptr
	memBmp uintptr
	memOld uintptr
	memW   int
	memH   int
	active bool
}

func packPoint(x, y float32) uintptr {
	return uintptr(uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32)
}

func packSizeU(w, h uint32) uintptr {
	return uintptr(uint64(w) | uint64(h)<<32)
}

func f32bits(v float32) uintptr {
	return uintptr(math.Float32bits(v))
}

func d2dColor(c colorRef, alpha float32) d2dColorF {
	return d2dColorF{
		r: float32(c&0xff) / 255.0,
		g: float32((c>>8)&0xff) / 255.0,
		b: float32((c>>16)&0xff) / 255.0,
		a: alpha,
	}
}

func comRelease(obj *comObject) {
	if obj != nil {
		obj.call(2)
	}
}

func (d *d2dEngine) init() bool {
	if d.d2dFactory == nil {
		var f *comObject
		hr, _, _ := d2dCreateFactory.Call(0, uintptr(unsafe.Pointer(&iidD2D1Factory)), 0, uintptr(unsafe.Pointer(&f)))
		if int32(hr) < 0 || f == nil {
			return false
		}
		d.d2dFactory = f
		props := d2dStrokeStyleProps{
			startCap: d2dCapRound, endCap: d2dCapRound, dashCap: d2dCapRound,
			lineJoin: d2dJoinRound, miterLimit: 10,
		}
		var ss *comObject
		if int32(f.call(11, uintptr(unsafe.Pointer(&props)), 0, 0, uintptr(unsafe.Pointer(&ss)))) >= 0 {
			d.roundStroke = ss
		}
	}
	if d.dwFactory == nil {
		var dw *comObject
		hr, _, _ := dwCreateFactory.Call(0, uintptr(unsafe.Pointer(&iidDWriteFactory)), uintptr(unsafe.Pointer(&dw)))
		if int32(hr) < 0 || dw == nil {
			return false
		}
		d.dwFactory = dw
		d.monoFont = "Consolas"
		if d.hasFont("Cascadia Mono") {
			d.monoFont = "Cascadia Mono"
		}
		d.glyphFont = "Segoe MDL2 Assets"
		if d.hasFont("Segoe Fluent Icons") {
			d.glyphFont = "Segoe Fluent Icons"
		}
	}
	if d.formats == nil {
		d.formats = make(map[textFormatKey]*comObject)
	}
	if d.bitmaps == nil {
		d.bitmaps = make(map[iconKey]cachedBitmap)
	}
	if d.logoBmp == nil {
		d.logoBmp = make(map[int]cachedBitmap)
	}
	if d.rt == nil {
		props := d2dRenderTargetProps{
			typ:   0,
			pixel: d2dPixelFormat{format: dxgiFormatBGRA8, alphaMode: d2dAlphaIgnore},
			dpiX:  96,
			dpiY:  96,
		}
		var rt *comObject
		if int32(d.d2dFactory.call(16, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&rt)))) < 0 || rt == nil {
			return false
		}
		d.rt = rt
		zero := d2dColorF{0, 0, 0, 1}
		var sb *comObject
		if int32(rt.call(8, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&sb)))) < 0 || sb == nil {
			d.dropTarget()
			return false
		}
		d.solid = sb
		bbProps := d2dBitmapBrushProps{extendX: d2dExtendClamp, extendY: d2dExtendClamp, interp: d2dInterpLinear}
		var bb *comObject
		if int32(rt.call(7, 0, uintptr(unsafe.Pointer(&bbProps)), 0, uintptr(unsafe.Pointer(&bb)))) < 0 || bb == nil {
			d.dropTarget()
			return false
		}
		d.bmpBrush = bb
	}
	return d.rt != nil && d.solid != nil
}

func (d *d2dEngine) hasFont(name string) bool {
	if d.dwFactory == nil {
		return false
	}
	var coll *comObject
	if int32(d.dwFactory.call(3, uintptr(unsafe.Pointer(&coll)), 0)) < 0 || coll == nil {
		return false
	}
	defer comRelease(coll)
	var index, exists uint32
	w := wide(name)
	hr := coll.call(5, uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))
	runtime.KeepAlive(w)
	return int32(hr) >= 0 && exists != 0
}

func (d *d2dEngine) ensureSurface(screenDC uintptr, w, h int) bool {
	if w < 1 || h < 1 {
		return false
	}
	if d.memDC != 0 && d.memW == w && d.memH == h {
		return true
	}
	d.releaseSurface()
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(screenDC))
	if dc == 0 {
		return false
	}
	header := avatarHeader{size: 40, width: int32(w), height: -int32(h), planes: 1, bits: 32}
	var bits uintptr
	bmp := first(gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0))
	if bmp == 0 {
		gdi.NewProc("DeleteDC").Call(dc)
		return false
	}
	old := first(selectObject.Call(dc, bmp))
	d.memDC, d.memBmp, d.memOld, d.memW, d.memH = dc, bmp, old, w, h
	return true
}

func (d *d2dEngine) releaseSurface() {
	if d.memDC != 0 {
		if d.memOld != 0 {
			selectObject.Call(d.memDC, d.memOld)
		}
		if d.memBmp != 0 {
			deleteObject.Call(d.memBmp)
		}
		gdi.NewProc("DeleteDC").Call(d.memDC)
	}
	d.memDC, d.memBmp, d.memOld, d.memW, d.memH = 0, 0, 0, 0, 0
}

func (d *d2dEngine) releaseBitmaps() {
	for k, v := range d.bitmaps {
		comRelease(v.bmp)
		delete(d.bitmaps, k)
	}
	for k, v := range d.logoBmp {
		comRelease(v.bmp)
		delete(d.logoBmp, k)
	}
	comRelease(d.avatarB)
	d.avatarB, d.avatarId = nil, nil
	d.bmpDPI = 0
}

func (d *d2dEngine) dropTarget() {
	d.releaseBitmaps()
	comRelease(d.bmpBrush)
	comRelease(d.solid)
	comRelease(d.rt)
	d.bmpBrush, d.solid, d.rt = nil, nil, nil
}

func (d *d2dEngine) close() {
	d.dropTarget()
	for k, f := range d.formats {
		comRelease(f)
		delete(d.formats, k)
	}
	comRelease(d.roundStroke)
	comRelease(d.dwFactory)
	comRelease(d.d2dFactory)
	d.roundStroke, d.dwFactory, d.d2dFactory = nil, nil, nil
	d.releaseSurface()
}

func (d *d2dEngine) beginFrame(targetDC uintptr, w, h, dpi int, clearBg colorRef) bool {
	if !d.init() || !d.ensureSurface(targetDC, w, h) {
		return false
	}
	sub := Rect{0, 0, int32(w), int32(h)}
	if int32(d.rt.call(57, d.memDC, uintptr(unsafe.Pointer(&sub)))) < 0 {
		d.dropTarget()
		if !d.init() || int32(d.rt.call(57, d.memDC, uintptr(unsafe.Pointer(&sub)))) < 0 {
			return false
		}
	}
	d.rt.call(48) // BeginDraw
	s := float32(dpi) / 96.0
	m := d2dMatrix3x2{m11: s, m22: s}
	d.rt.call(30, uintptr(unsafe.Pointer(&m))) // SetTransform
	d.rt.call(32, d2dAAVisualPerPrim)          // SetAntialiasMode
	d.rt.call(34, d2dAATextClearType)          // SetTextAntialiasMode
	bg := d2dColor(clearBg, 1)
	d.rt.call(47, uintptr(unsafe.Pointer(&bg))) // Clear
	d.active = true
	return true
}

func (d *d2dEngine) endFrame(screenDC uintptr) bool {
	if !d.active {
		return false
	}
	d.active = false
	hr := d.rt.call(49, 0, 0) // EndDraw
	if int32(hr) < 0 {
		d.dropTarget()
		return false
	}
	if screenDC != 0 && d.memDC != 0 {
		gdi.NewProc("BitBlt").Call(screenDC, 0, 0, uintptr(d.memW), uintptr(d.memH), d.memDC, 0, 0, 0x00cc0020)
	}
	return true
}

func (d *d2dEngine) setSolid(c colorRef, alpha float32) *comObject {
	col := d2dColor(c, alpha)
	d.solid.call(8, uintptr(unsafe.Pointer(&col)))
	return d.solid
}

func (d *d2dEngine) pushClip(x, y, w, h float32) {
	if !d.active {
		return
	}
	r := d2dRectF{x, y, x + w, y + h}
	d.rt.call(45, uintptr(unsafe.Pointer(&r)), d2dAAVisualPerPrim)
}

func (d *d2dEngine) popClip() {
	if !d.active {
		return
	}
	d.rt.call(46)
}

func (d *d2dEngine) fillRect(x, y, w, h float32, c colorRef, alpha float32) {
	if !d.active || w <= 0 || h <= 0 || alpha <= 0 {
		return
	}
	r := d2dRectF{x, y, x + w, y + h}
	d.rt.call(17, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(d.setSolid(c, alpha))))
}

func (d *d2dEngine) fillRoundRect(x, y, w, h, r float32, c colorRef, alpha float32) {
	if !d.active || w <= 0 || h <= 0 || alpha <= 0 {
		return
	}
	if r <= 0.1 {
		d.fillRect(x, y, w, h, c, alpha)
		return
	}
	r = min(r, min(w, h)/2)
	rr := d2dRoundedRect{rect: d2dRectF{x, y, x + w, y + h}, rx: r, ry: r}
	d.rt.call(19, uintptr(unsafe.Pointer(&rr)), uintptr(unsafe.Pointer(d.setSolid(c, alpha))))
}

func (d *d2dEngine) fillEllipse(cx, cy, rx, ry float32, c colorRef, alpha float32) {
	if !d.active || rx <= 0 || ry <= 0 || alpha <= 0 {
		return
	}
	e := d2dEllipse{point: d2dPoint2F{cx, cy}, rx: rx, ry: ry}
	d.rt.call(21, uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(d.setSolid(c, alpha))))
}

func (d *d2dEngine) drawLine(x0, y0, x1, y1, width float32, c colorRef, alpha float32, round bool) {
	if !d.active || width <= 0 || alpha <= 0 {
		return
	}
	var style uintptr
	if round && d.roundStroke != nil {
		style = uintptr(unsafe.Pointer(d.roundStroke))
	}
	// DrawLine: strokeWidth is arg #4 (stack slot on x64 ABI).
	d.rt.call(15, packPoint(x0, y0), packPoint(x1, y1), uintptr(unsafe.Pointer(d.setSolid(c, alpha))), f32bits(width), style)
}

func addRoundRectFigure(sink *comObject, x, y, w, h, r float32) {
	r = max(0, min(r, min(w, h)/2))
	if r <= 0.1 {
		sink.call(5, packPoint(x, y), 0) // BeginFigure(FILLED)
		sink.call(10, packPoint(x+w, y))
		sink.call(10, packPoint(x+w, y+h))
		sink.call(10, packPoint(x, y+h))
		sink.call(8, 1) // EndFigure(CLOSED)
		return
	}
	sink.call(5, packPoint(x+r, y), 0)
	sink.call(10, packPoint(x+w-r, y))
	a1 := d2dArcSegment{point: d2dPoint2F{x + w, y + r}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a1)))
	sink.call(10, packPoint(x+w, y+h-r))
	a2 := d2dArcSegment{point: d2dPoint2F{x + w - r, y + h}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a2)))
	sink.call(10, packPoint(x+r, y+h))
	a3 := d2dArcSegment{point: d2dPoint2F{x, y + h - r}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a3)))
	sink.call(10, packPoint(x, y+r))
	a4 := d2dArcSegment{point: d2dPoint2F{x + r, y}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a4)))
	sink.call(8, 1)
}

func addCircleFigure(sink *comObject, cx, cy, r float32) {
	sink.call(5, packPoint(cx-r, cy), 0)
	a1 := d2dArcSegment{point: d2dPoint2F{cx + r, cy}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a1)))
	a2 := d2dArcSegment{point: d2dPoint2F{cx - r, cy}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&a2)))
	sink.call(8, 1)
}

// strokeRoundRect builds an anti-aliased hollow rounded-rectangle path so
// strokes work with arbitrary thickness, alpha, and gradient fills without
// relying on register-passed float parameters.
func (d *d2dEngine) strokeRoundRectWithBrush(x, y, w, h, r, strokeW float32, brush *comObject) {
	if !d.active || brush == nil || w <= 0 || h <= 0 || strokeW <= 0 {
		return
	}
	if w <= 2*strokeW || h <= 2*strokeW {
		r = min(r, min(w, h)/2)
		rr := d2dRoundedRect{rect: d2dRectF{x, y, x + w, y + h}, rx: r, ry: r}
		d.rt.call(19, uintptr(unsafe.Pointer(&rr)), uintptr(unsafe.Pointer(brush)))
		return
	}
	var path *comObject
	if int32(d.d2dFactory.call(10, uintptr(unsafe.Pointer(&path)))) < 0 || path == nil {
		return
	}
	defer comRelease(path)
	var sink *comObject
	if int32(path.call(17, uintptr(unsafe.Pointer(&sink)))) < 0 || sink == nil {
		return
	}
	sink.call(3, d2dFillAlternate)
	addRoundRectFigure(sink, x, y, w, h, r)
	addRoundRectFigure(sink, x+strokeW, y+strokeW, w-2*strokeW, h-2*strokeW, max(0, r-strokeW))
	sink.call(9) // Close
	comRelease(sink)
	d.rt.call(23, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(brush)), 0)
}

func (d *d2dEngine) strokeRoundRect(x, y, w, h, r, strokeW float32, c colorRef, alpha float32) {
	if !d.active || alpha <= 0 {
		return
	}
	d.strokeRoundRectWithBrush(x, y, w, h, r, strokeW, d.setSolid(c, alpha))
}

func (d *d2dEngine) strokeCircle(cx, cy, r, strokeW float32, c colorRef, alpha float32) {
	if !d.active || r <= 0 || strokeW <= 0 || alpha <= 0 {
		return
	}
	rIn := r - strokeW
	if rIn <= 0.2 {
		d.fillEllipse(cx, cy, r, r, c, alpha)
		return
	}
	var path *comObject
	if int32(d.d2dFactory.call(10, uintptr(unsafe.Pointer(&path)))) < 0 || path == nil {
		return
	}
	defer comRelease(path)
	var sink *comObject
	if int32(path.call(17, uintptr(unsafe.Pointer(&sink)))) < 0 || sink == nil {
		return
	}
	sink.call(3, d2dFillAlternate)
	addCircleFigure(sink, cx, cy, r)
	addCircleFigure(sink, cx, cy, rIn)
	sink.call(9)
	comRelease(sink)
	d.rt.call(23, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(d.setSolid(c, alpha))), 0)
}

func (d *d2dEngine) newLinearBrush(x0, y0, x1, y1 float32, stops []d2dGradientStop) *comObject {
	if !d.active || len(stops) < 2 {
		return nil
	}
	var coll *comObject
	if int32(d.rt.call(9, uintptr(unsafe.Pointer(&stops[0])), uintptr(len(stops)), 0, d2dExtendClamp, uintptr(unsafe.Pointer(&coll)))) < 0 || coll == nil {
		return nil
	}
	defer comRelease(coll)
	props := d2dLinearGradProps{start: d2dPoint2F{x0, y0}, end: d2dPoint2F{x1, y1}}
	var brush *comObject
	if int32(d.rt.call(10, uintptr(unsafe.Pointer(&props)), 0, uintptr(unsafe.Pointer(coll)), uintptr(unsafe.Pointer(&brush)))) < 0 {
		return nil
	}
	runtime.KeepAlive(stops)
	return brush
}

func (d *d2dEngine) newRadialBrush(cx, cy, rx, ry float32, stops []d2dGradientStop) *comObject {
	if !d.active || len(stops) < 2 || rx <= 0 || ry <= 0 {
		return nil
	}
	var coll *comObject
	if int32(d.rt.call(9, uintptr(unsafe.Pointer(&stops[0])), uintptr(len(stops)), 0, d2dExtendClamp, uintptr(unsafe.Pointer(&coll)))) < 0 || coll == nil {
		return nil
	}
	defer comRelease(coll)
	props := d2dRadialGradProps{center: d2dPoint2F{cx, cy}, rx: rx, ry: ry}
	var brush *comObject
	if int32(d.rt.call(11, uintptr(unsafe.Pointer(&props)), 0, uintptr(unsafe.Pointer(coll)), uintptr(unsafe.Pointer(&brush)))) < 0 {
		return nil
	}
	runtime.KeepAlive(stops)
	return brush
}

func (d *d2dEngine) fillRoundRectLinear(x, y, w, h, r float32, horizontal bool, stops []d2dGradientStop) {
	if !d.active || w <= 0 || h <= 0 {
		return
	}
	x1, y1 := x, y+h
	if horizontal {
		x1, y1 = x+w, y
	}
	brush := d.newLinearBrush(x, y, x1, y1, stops)
	if brush == nil {
		return
	}
	defer comRelease(brush)
	if r <= 0.1 {
		rect := d2dRectF{x, y, x + w, y + h}
		d.rt.call(17, uintptr(unsafe.Pointer(&rect)), uintptr(unsafe.Pointer(brush)))
		return
	}
	r = min(r, min(w, h)/2)
	rr := d2dRoundedRect{rect: d2dRectF{x, y, x + w, y + h}, rx: r, ry: r}
	d.rt.call(19, uintptr(unsafe.Pointer(&rr)), uintptr(unsafe.Pointer(brush)))
}

func (d *d2dEngine) fillRoundRectRadial(x, y, w, h, r, cx, cy, rx, ry float32, stops []d2dGradientStop) {
	if !d.active || w <= 0 || h <= 0 {
		return
	}
	brush := d.newRadialBrush(cx, cy, rx, ry, stops)
	if brush == nil {
		return
	}
	defer comRelease(brush)
	r = min(r, min(w, h)/2)
	rr := d2dRoundedRect{rect: d2dRectF{x, y, x + w, y + h}, rx: r, ry: r}
	d.rt.call(19, uintptr(unsafe.Pointer(&rr)), uintptr(unsafe.Pointer(brush)))
}

// drawTopGlow draws the signature 1px tactical orange-to-cyan top hairline accent.
func (d *d2dEngine) drawTopGlow(x, y, w, h float32, c1, c2 colorRef, alpha float32) {
	if !d.active || w <= 16 || alpha <= 0 {
		return
	}
	stops := []d2dGradientStop{
		{0.0, d2dColor(c1, 0)},
		{0.28, d2dColor(c1, alpha)},
		{0.72, d2dColor(c2, alpha*0.85)},
		{1.0, d2dColor(c2, 0)},
	}
	d.fillRoundRectLinear(x, y, w, h, h/2, true, stops)
}

// drawShadow renders soft layered elevation without harsh hard-edge outlines.
func (d *d2dEngine) drawShadow(x, y, w, h, r float32, dark bool, level int) {
	if !d.active || w <= 0 || h <= 0 || level <= 0 {
		return
	}
	col := rgb(0x091120)
	base := float32(0.06)
	if dark {
		col = rgb(0x000000)
		base = 0.22
	}
	if level >= 2 {
		d.fillRoundRect(x-3, y+4, w+6, h+4, r+4, col, base*0.42)
		d.fillRoundRect(x-1, y+2, w+2, h+2, r+2, col, base*0.65)
	} else {
		d.fillRoundRect(x, y+1.5, w, h+1, r+1, col, base*0.75)
	}
}

// drawArcRing renders an anti-aliased circular progress ring with rounded caps.
func (d *d2dEngine) drawArcRing(cx, cy, radius, thickness, pct float32, trackCol colorRef, trackAlpha float32, fillCol colorRef, fillAlpha float32) {
	if !d.active || radius <= thickness || thickness <= 0 {
		return
	}
	d.strokeCircle(cx, cy, radius, thickness, trackCol, trackAlpha)
	pct = max(0, min(1, pct))
	if pct <= 0.005 {
		return
	}
	if pct >= 0.995 {
		d.strokeCircle(cx, cy, radius, thickness, fillCol, fillAlpha)
		return
	}
	rOut := radius
	rIn := radius - thickness
	capR := thickness / 2
	a0 := -math.Pi / 2
	da := float64(pct) * 2 * math.Pi
	a1 := a0 + da
	largeArc := uint32(d2dArcSmall)
	if da > math.Pi {
		largeArc = d2dArcLarge
	}
	pt := func(rad float32, ang float64) d2dPoint2F {
		return d2dPoint2F{cx + rad*float32(math.Cos(ang)), cy + rad*float32(math.Sin(ang))}
	}
	p0Out, p1Out := pt(rOut, a0), pt(rOut, a1)
	p0In, p1In := pt(rIn, a0), pt(rIn, a1)

	var path *comObject
	if int32(d.d2dFactory.call(10, uintptr(unsafe.Pointer(&path)))) < 0 || path == nil {
		return
	}
	defer comRelease(path)
	var sink *comObject
	if int32(path.call(17, uintptr(unsafe.Pointer(&sink)))) < 0 || sink == nil {
		return
	}
	sink.call(5, packPoint(p0Out.x, p0Out.y), 0)
	arcOut := d2dArcSegment{point: p1Out, size: d2dSizeF{rOut, rOut}, sweepDirection: d2dSweepCW, arcSize: largeArc}
	sink.call(14, uintptr(unsafe.Pointer(&arcOut)))
	capEnd := d2dArcSegment{point: p1In, size: d2dSizeF{capR, capR}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&capEnd)))
	arcIn := d2dArcSegment{point: p0In, size: d2dSizeF{rIn, rIn}, sweepDirection: d2dSweepCCW, arcSize: largeArc}
	sink.call(14, uintptr(unsafe.Pointer(&arcIn)))
	capStart := d2dArcSegment{point: p0Out, size: d2dSizeF{capR, capR}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
	sink.call(14, uintptr(unsafe.Pointer(&capStart)))
	sink.call(8, 1)
	sink.call(9)
	comRelease(sink)
	d.rt.call(23, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(d.setSolid(fillCol, fillAlpha))), 0)
}

func (d *d2dEngine) textFormat(family string, size float32, weight, align uint32) *comObject {
	if d.dwFactory == nil {
		return nil
	}
	key := textFormatKey{family: family, size10: int(math.Round(float64(size) * 10)), weight: weight, align: align}
	if f := d.formats[key]; f != nil {
		return f
	}
	fam := wide(family)
	loc := wide("zh-CN")
	var tf *comObject
	// CreateTextFormat: fontSize is arg #6 (stack slot on x64 ABI).
	hr := d.dwFactory.call(15,
		uintptr(unsafe.Pointer(fam)),
		0,
		uintptr(weight),
		0, // DWRITE_FONT_STYLE_NORMAL
		5, // DWRITE_FONT_STRETCH_NORMAL
		f32bits(size),
		uintptr(unsafe.Pointer(loc)),
		uintptr(unsafe.Pointer(&tf)),
	)
	runtime.KeepAlive(fam)
	runtime.KeepAlive(loc)
	if int32(hr) < 0 || tf == nil {
		return nil
	}
	tf.call(3, uintptr(align))   // SetTextAlignment
	tf.call(4, dwriteParaCenter) // SetParagraphAlignment
	tf.call(5, dwriteNoWrap)     // SetWordWrapping
	var sign *comObject
	if int32(d.dwFactory.call(20, uintptr(unsafe.Pointer(tf)), uintptr(unsafe.Pointer(&sign)))) >= 0 && sign != nil {
		trim := dwriteTrimming{granularity: dwriteTrimChar}
		tf.call(9, uintptr(unsafe.Pointer(&trim)), uintptr(unsafe.Pointer(sign)))
		comRelease(sign)
	}
	d.formats[key] = tf
	return tf
}

func (d *d2dEngine) drawText(x, y, w, h, size float32, bold, mono bool, align uint32, c colorRef, alpha float32, value string) {
	if !d.active || w <= 0 || h <= 0 || value == "" || alpha <= 0 {
		return
	}
	value = strings.ReplaceAll(value, "\x00", "")
	utf16, err := windows.UTF16FromString(value)
	if err != nil || len(utf16) <= 1 {
		return
	}
	n := len(utf16) - 1
	family := "Microsoft YaHei UI"
	if mono && d.monoFont != "" {
		family = d.monoFont
	}
	weight := uint32(dwriteWeightNormal)
	if bold {
		weight = dwriteWeightSemiBold
		if size >= 17 {
			weight = dwriteWeightBold
		}
	}
	// Map legacy GDI negative pixel heights to crisp DirectWrite DIP sizes.
	dipSize := size * 0.89
	if mono {
		dipSize = size * 0.86
	}
	tf := d.textFormat(family, max(8.5, dipSize), weight, align)
	if tf == nil {
		return
	}
	rect := d2dRectF{x, y, x + w, y + h}
	d.rt.call(27,
		uintptr(unsafe.Pointer(&utf16[0])),
		uintptr(n),
		uintptr(unsafe.Pointer(tf)),
		uintptr(unsafe.Pointer(&rect)),
		uintptr(unsafe.Pointer(d.setSolid(c, alpha))),
		1, // D2D1_DRAW_TEXT_OPTIONS_CLIP
		0, // DWRITE_MEASURING_MODE_NATURAL
	)
	runtime.KeepAlive(utf16)
}

func (d *d2dEngine) drawGlyph(x, y, w, h, size float32, c colorRef, alpha float32, glyph string) {
	if !d.active || glyph == "" || alpha <= 0 {
		return
	}
	utf16, err := windows.UTF16FromString(glyph)
	if err != nil || len(utf16) <= 1 {
		return
	}
	tf := d.textFormat(d.glyphFont, size, dwriteWeightNormal, dwriteAlignCenter)
	if tf == nil {
		return
	}
	rect := d2dRectF{x, y, x + w, y + h}
	d.rt.call(27,
		uintptr(unsafe.Pointer(&utf16[0])),
		uintptr(len(utf16)-1),
		uintptr(unsafe.Pointer(tf)),
		uintptr(unsafe.Pointer(&rect)),
		uintptr(unsafe.Pointer(d.setSolid(c, alpha))),
		1,
		0,
	)
	runtime.KeepAlive(utf16)
}

func (d *d2dEngine) createBitmap(w, h int, premulBGRA []byte) *comObject {
	if !d.init() || w <= 0 || h <= 0 || len(premulBGRA) < w*h*4 {
		return nil
	}
	props := d2dBitmapProps{
		pixel: d2dPixelFormat{format: dxgiFormatBGRA8, alphaMode: d2dAlphaPremul},
		dpiX:  96,
		dpiY:  96,
	}
	var bmp *comObject
	hr := d.rt.call(4, packSizeU(uint32(w), uint32(h)), uintptr(unsafe.Pointer(&premulBGRA[0])), uintptr(w*4), uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&bmp)))
	runtime.KeepAlive(premulBGRA)
	if int32(hr) < 0 {
		return nil
	}
	return bmp
}

func (d *d2dEngine) drawBitmap(bmp *comObject, bw, bh int, x, y, w, h, radius float32) bool {
	if !d.active || bmp == nil || d.bmpBrush == nil || bw <= 0 || bh <= 0 || w <= 0 || h <= 0 {
		return false
	}
	d.bmpBrush.call(11, uintptr(unsafe.Pointer(bmp))) // SetBitmap
	m := d2dMatrix3x2{m11: w / float32(bw), m22: h / float32(bh), dx: x, dy: y}
	d.bmpBrush.call(5, uintptr(unsafe.Pointer(&m))) // SetTransform
	if radius > 0.1 {
		r := min(radius, min(w, h)/2)
		rr := d2dRoundedRect{rect: d2dRectF{x, y, x + w, y + h}, rx: r, ry: r}
		d.rt.call(19, uintptr(unsafe.Pointer(&rr)), uintptr(unsafe.Pointer(d.bmpBrush)))
	} else {
		rect := d2dRectF{x, y, x + w, y + h}
		d.rt.call(17, uintptr(unsafe.Pointer(&rect)), uintptr(unsafe.Pointer(d.bmpBrush)))
	}
	d.bmpBrush.call(11, 0) // release bitmap ref held by brush
	return true
}

// drawVectorIcon renders crisp, DPI-independent geometric UI icons via Direct2D.
func (d *d2dEngine) drawVectorIcon(name string, x, y, size float32, c colorRef, alpha float32) {
	if !d.active || size <= 0 || alpha <= 0 {
		return
	}
	cx, cy := x+size/2, y+size/2
	s := size / 16.0
	sw := max(1.2, 1.45*s)
	switch name {
	case "search":
		r := 4.4 * s
		d.strokeCircle(cx-1.3*s, cy-1.3*s, r, sw, c, alpha)
		d.drawLine(cx+1.9*s, cy+1.9*s, cx+5.4*s, cy+5.4*s, sw*1.1, c, alpha, true)
	case "menu":
		for _, dy := range []float32{-4, 0, 4} {
			d.drawLine(cx-5.5*s, cy+dy*s, cx+5.5*s, cy+dy*s, sw, c, alpha, true)
		}
	case "minimize":
		d.drawLine(cx-5*s, cy, cx+5*s, cy, sw, c, alpha, true)
	case "close":
		d.drawLine(cx-4.2*s, cy-4.2*s, cx+4.2*s, cy+4.2*s, sw, c, alpha, true)
		d.drawLine(cx+4.2*s, cy-4.2*s, cx-4.2*s, cy+4.2*s, sw, c, alpha, true)
	case "expand":
		// Diagonal expand arrows for mini -> main
		d.drawLine(cx-4.6*s, cy+4.6*s, cx-0.8*s, cy+0.8*s, sw, c, alpha, true)
		d.drawLine(cx-4.6*s, cy+4.6*s, cx-4.6*s, cy+1.2*s, sw, c, alpha, true)
		d.drawLine(cx-4.6*s, cy+4.6*s, cx-1.2*s, cy+4.6*s, sw, c, alpha, true)
		d.drawLine(cx+4.6*s, cy-4.6*s, cx+0.8*s, cy-0.8*s, sw, c, alpha, true)
		d.drawLine(cx+4.6*s, cy-4.6*s, cx+1.2*s, cy-4.6*s, sw, c, alpha, true)
		d.drawLine(cx+4.6*s, cy-4.6*s, cx+4.6*s, cy-1.2*s, sw, c, alpha, true)
	case "quick":
		// Compact bookmark/list icon
		for _, dy := range []float32{-4, 0, 4} {
			d.fillEllipse(cx-4.6*s, cy+dy*s, 1.1*s, 1.1*s, c, alpha)
			d.drawLine(cx-1.6*s, cy+dy*s, cx+5.2*s, cy+dy*s, sw, c, alpha, true)
		}
	case "self":
		// Minimalist user silhouette
		d.strokeCircle(cx, cy-2.8*s, 2.6*s, sw, c, alpha)
		d.drawLine(cx-4.5*s, cy+4.6*s, cx-2.6*s, cy+1.8*s, sw, c, alpha, true)
		d.drawLine(cx-2.6*s, cy+1.8*s, cx+2.6*s, cy+1.8*s, sw, c, alpha, true)
		d.drawLine(cx+2.6*s, cy+1.8*s, cx+4.5*s, cy+4.6*s, sw, c, alpha, true)
	case "copy":
		// Two overlapping rounded rectangles
		d.strokeRoundRect(cx-4.8*s, cy-4.8*s, 6.8*s, 7.6*s, 1.6*s, sw*0.9, c, alpha*0.75)
		d.strokeRoundRect(cx-1.8*s, cy-2.2*s, 6.8*s, 7.6*s, 1.6*s, sw, c, alpha)
	case "settings":
		// Crisp minimalist gear: subtle inner ring + 6 short balanced teeth
		d.strokeCircle(cx, cy, 3.1*s, sw*0.9, c, alpha)
		for i := 0; i < 6; i++ {
			ang := float64(i) * math.Pi / 3
			cs, sn := float32(math.Cos(ang)), float32(math.Sin(ang))
			d.drawLine(cx+3.9*s*cs, cy+3.9*s*sn, cx+5.1*s*cs, cy+5.1*s*sn, sw*0.95, c, alpha, true)
		}
	case "refresh":
		d.drawArcRing(cx, cy, 5.2*s, sw, 0.75, c, 0, c, alpha)
		d.drawLine(cx+1.8*s, cy-5.0*s, cx-0.8*s, cy-5.0*s, sw, c, alpha, true)
		d.drawLine(cx-0.5*s, cy-5.0*s, cx-0.5*s, cy-2.5*s, sw, c, alpha, true)
	case "star", "starFill":
		if name == "starFill" {
			d.drawStar(cx, cy, 5.8*s, 2.6*s, c, alpha, true)
		} else {
			d.drawStar(cx, cy, 5.6*s, 2.5*s, c, alpha, false)
		}
	case "opacity":
		// Clean contrast circle: anti-aliased ring + filled right half-disc
		d.strokeCircle(cx, cy, 5.0*s, sw*0.9, c, alpha)
		var path *comObject
		if int32(d.d2dFactory.call(10, uintptr(unsafe.Pointer(&path)))) >= 0 && path != nil {
			var sink *comObject
			if int32(path.call(17, uintptr(unsafe.Pointer(&sink)))) >= 0 && sink != nil {
				r := 3.6 * s
				sink.call(5, packPoint(cx, cy-r), 0)
				arc := d2dArcSegment{point: d2dPoint2F{cx, cy + r}, size: d2dSizeF{r, r}, sweepDirection: d2dSweepCW, arcSize: d2dArcSmall}
				sink.call(14, uintptr(unsafe.Pointer(&arc)))
				sink.call(8, 1)
				sink.call(9)
				comRelease(sink)
				d.rt.call(23, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(d.setSolid(c, alpha*0.9))), 0)
			}
			comRelease(path)
		}
	case "pin":
		d.strokeCircle(cx, cy-1.8*s, 3.0*s, sw*0.9, c, alpha)
		d.drawLine(cx, cy+1.3*s, cx, cy+5.4*s, sw, c, alpha, true)
	case "mini":
		// Picture-in-picture overlay icon
		d.strokeRoundRect(cx-5.8*s, cy-4.4*s, 11.6*s, 8.8*s, 1.8*s, sw*0.85, c, alpha)
		d.fillRoundRect(cx+0.2*s, cy-0.2*s, 4.2*s, 3.2*s, 0.9*s, c, alpha)
	case "back":
		d.drawLine(cx+2.0*s, cy-4.0*s, cx-2.4*s, cy, sw, c, alpha, true)
		d.drawLine(cx-2.4*s, cy, cx+2.0*s, cy+4.0*s, sw, c, alpha, true)
	case "grip":
		for row := 0; row < 3; row++ {
			for col := 0; col < 2; col++ {
				d.fillEllipse(cx-2.2*s+float32(col)*4.4*s, cy-4.0*s+float32(row)*4.0*s, 1.15*s, 1.15*s, c, alpha)
			}
		}
	case "resize":
		// Three clean anti-aliased corner dots
		d.fillEllipse(cx+3.6*s, cy+3.6*s, 1.1*s, 1.1*s, c, alpha)
		d.fillEllipse(cx-0.2*s, cy+3.6*s, 1.1*s, 1.1*s, c, alpha*0.8)
		d.fillEllipse(cx+3.6*s, cy-0.2*s, 1.1*s, 1.1*s, c, alpha*0.8)
	case "chevronRight":
		d.drawLine(cx-1.8*s, cy-3.8*s, cx+2.2*s, cy, sw, c, alpha, true)
		d.drawLine(cx+2.2*s, cy, cx-1.8*s, cy+3.8*s, sw, c, alpha, true)
	}
}

func (d *d2dEngine) drawStar(cx, cy, rOut, rIn float32, c colorRef, alpha float32, filled bool) {
	var pts [10]d2dPoint2F
	for i := 0; i < 10; i++ {
		ang := -math.Pi/2 + float64(i)*math.Pi/5
		r := rOut
		if i%2 == 1 {
			r = rIn
		}
		pts[i] = d2dPoint2F{cx + r*float32(math.Cos(ang)), cy + r*float32(math.Sin(ang))}
	}
	if !filled {
		for i := 0; i < 10; i++ {
			n := (i + 1) % 10
			d.drawLine(pts[i].x, pts[i].y, pts[n].x, pts[n].y, max(1.1, rOut*0.22), c, alpha, true)
		}
		return
	}
	var path *comObject
	if int32(d.d2dFactory.call(10, uintptr(unsafe.Pointer(&path)))) < 0 || path == nil {
		return
	}
	defer comRelease(path)
	var sink *comObject
	if int32(path.call(17, uintptr(unsafe.Pointer(&sink)))) < 0 || sink == nil {
		return
	}
	sink.call(5, packPoint(pts[0].x, pts[0].y), 0)
	for i := 1; i < 10; i++ {
		sink.call(10, packPoint(pts[i].x, pts[i].y))
	}
	sink.call(8, 1)
	sink.call(9)
	comRelease(sink)
	d.rt.call(23, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(d.setSolid(c, alpha))), 0)
}

func hiconToPremulBGRA(hicon uintptr, size int) []byte {
	if hicon == 0 || size <= 0 {
		return nil
	}
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(0))
	if dc == 0 {
		return nil
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	header := avatarHeader{size: 40, width: int32(size), height: -int32(size), planes: 1, bits: 32}
	var bits uintptr
	bmp := first(gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0))
	if bmp == 0 || bits == 0 {
		return nil
	}
	defer deleteObject.Call(bmp)
	old := first(selectObject.Call(dc, bmp))
	defer selectObject.Call(dc, old)
	if first(user.NewProc("DrawIconEx").Call(dc, 0, 0, hicon, uintptr(size), uintptr(size), 0, 0, 3)) == 0 {
		return nil
	}
	// Complete batched GDI drawing before reading the DIB's backing memory.
	gdi.NewProc("GdiFlush").Call()
	n := size * size * 4
	out := make([]byte, n)
	copy(out, unsafe.Slice((*byte)(address(bits)), n))
	// Check whether the icon carried an alpha channel; if every alpha byte is 0
	// but RGB pixels exist (legacy 1-bit mask icons), synthesize opaque alpha.
	hasAlpha := false
	for i := 3; i < n; i += 4 {
		if out[i] != 0 {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha {
		for i := 0; i < n; i += 4 {
			if out[i]|out[i+1]|out[i+2] != 0 {
				out[i+3] = 255
			}
		}
	}
	return out
}
