// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"unsafe"
)

//go:embed roles/*.png
var roleArt embed.FS

type iconKey struct {
	name string
	size int
	ink  colorRef
}

type iconCache struct {
	dpi     int
	ink     colorRef
	handles map[iconKey]uintptr
}

func (u *nativeUI) releaseIcons() {
	for _, h := range u.icons.handles {
		user.NewProc("DestroyIcon").Call(h)
	}
	u.icons = iconCache{}
	if u.d2d != nil {
		u.d2d.releaseBitmaps()
	}
}

func (u *nativeUI) drawRole(key string, x, y, size int) {
	u.drawRoleTinted(key, x, y, size, u.c.ink)
}

func (u *nativeUI) drawRoleTinted(key string, x, y, size int, ink colorRef) {
	for _, k := range roleKeys {
		if key == k {
			u.drawIconAsset(k, x, y, size, ink)
			return
		}
	}
}

func (u *nativeUI) roleIcon(i, x, y int) {
	u.drawIconAsset(roleKeys[i], x, y, 36, u.c.ink)
}

func (u *nativeUI) rankArt(index, x, y, size int) {
	if index >= 0 && index < len(rankNames) {
		u.drawIconAsset("rank-"+strconv.Itoa(index), x, y, size, 0)
	}
}

// Render once at the exact device size, including for 20 DIP match rows.
func (u *nativeUI) drawIconAsset(name string, x, y, logical int, ink colorRef) {
	if logical <= 0 || y+logical <= u.area.y || y >= u.area.y+u.area.h {
		return
	}
	if u.useD2D() {
		u.drawIconAssetD2D(name, x, y, logical, ink)
		return
	}
	if u.icons.handles == nil || u.icons.dpi != u.dpi || u.icons.ink != u.c.ink {
		u.releaseIcons()
		u.icons = iconCache{u.dpi, u.c.ink, make(map[iconKey]uintptr)}
	}
	key := iconKey{name: name, size: logical, ink: ink}
	h := u.icons.handles[key]
	if h == 0 {
		data, err := roleArt.ReadFile("roles/" + name + ".png")
		if err != nil || len(data) == 0 {
			return
		}
		size := u.px(logical)
		data = filteredIcon(data, size, ink)
		h = first(user.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0))
		if h == 0 {
			return
		}
		u.icons.handles[key] = h
	}
	user.NewProc("DrawIconEx").Call(u.dc, uintptr(u.px(x)), uintptr(u.px(y)), h, uintptr(u.px(logical)), uintptr(u.px(logical)), 0, 0, 3)
}

func (u *nativeUI) drawIconAssetD2D(name string, x, y, logical int, ink colorRef) {
	if u.d2d.bmpDPI != u.dpi {
		for k, v := range u.d2d.bitmaps {
			comRelease(v.bmp)
			delete(u.d2d.bitmaps, k)
		}
		u.d2d.bmpDPI = u.dpi
	}
	key := iconKey{name: name, size: logical, ink: ink}
	entry, ok := u.d2d.bitmaps[key]
	if !ok {
		data, err := roleArt.ReadFile("roles/" + name + ".png")
		if err != nil || len(data) == 0 {
			return
		}
		px := max(1, u.px(logical))
		bgra, dim := filteredIconBGRA(data, px, ink)
		if len(bgra) == 0 || dim <= 0 {
			return
		}
		bmp := u.d2d.createBitmap(dim, dim, bgra)
		if bmp == nil {
			return
		}
		entry = cachedBitmap{bmp: bmp, w: dim, h: dim}
		u.d2d.bitmaps[key] = entry
	}
	u.d2d.drawBitmap(entry.bmp, entry.w, entry.h, float32(x), float32(y), float32(logical), float32(logical), 0)
}

// The nine square badges have different transparent margins. Keep their
// centers and proportions, leaving a small inset even on 26px match rows.
func badgeBounds(src *image.RGBA) image.Rectangle {
	r := src.Bounds()
	inset := r.Dx() / 2
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			if src.Pix[y*src.Stride+4*x+3] > 8 {
				inset = min(inset, x, y, r.Dx()-1-x, r.Dy()-1-y)
			}
		}
	}
	return r.Inset(max(0, inset-r.Dx()/28))
}

func filterIconRGBA(data []byte, size int, ink colorRef) *image.RGBA {
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil || size <= 0 || im.Bounds().Dx() != im.Bounds().Dy() {
		return nil
	}
	src := image.NewRGBA(im.Bounds())
	bounds := src.Rect
	if ink != 0 {
		// Use the official monochrome role SVG's alpha as a theme-aware mask.
		fill := image.NewUniform(color.RGBA{byte(ink), byte(ink >> 8), byte(ink >> 16), 255})
		draw.DrawMask(src, bounds, fill, image.Point{}, im, bounds.Min, draw.Src)
	} else {
		draw.Draw(src, bounds, im, bounds.Min, draw.Src)
		bounds = badgeBounds(src)
	}
	return resizeSquare(src, bounds, size)
}

func resizeSquare(src *image.RGBA, bounds image.Rectangle, size int) *image.RGBA {
	size = min(size, bounds.Dx())
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	// In units of 1/size of a source pixel, every target pixel covers the
	// same area. Weight fractional edge pixels to preserve symmetry.
	width := bounds.Dx()
	area := width * width
	for y := 0; y < size; y++ {
		top, bottom := y*width, (y+1)*width
		for x := 0; x < size; x++ {
			left, right := x*width, (x+1)*width
			var rgba [4]int
			for yy := top / size; yy*size < bottom; yy++ {
				weightY := min(bottom, (yy+1)*size) - max(top, yy*size)
				for xx := left / size; xx*size < right; xx++ {
					weightX := min(right, (xx+1)*size) - max(left, xx*size)
					i := src.PixOffset(bounds.Min.X+xx, bounds.Min.Y+yy)
					for ch := range rgba {
						rgba[ch] += int(src.Pix[i+ch]) * weightX * weightY
					}
				}
			}
			for ch, v := range rgba {
				dst.Pix[y*dst.Stride+x*4+ch] = byte((v + area/2) / area)
			}
		}
	}
	return dst
}

func filteredIconBGRA(data []byte, size int, ink colorRef) ([]byte, int) {
	dst := filterIconRGBA(data, size, ink)
	if dst == nil {
		return nil, 0
	}
	// Go image.RGBA is already premultiplied; swap R and B for Direct2D BGRA8.
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+2] = dst.Pix[i+2], dst.Pix[i]
	}
	return dst.Pix, dst.Bounds().Dx()
}

// USER32 otherwise samples a single source pixel per destination pixel.
// Average the premultiplied colors before creating each cached small HICON,
// keeping outlines smooth without introducing a matte around transparent art.
func filteredIcon(data []byte, size int, ink colorRef) []byte {
	dst := filterIconRGBA(data, size, ink)
	if dst == nil {
		return data
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, dst) != nil {
		return data
	}
	return buf.Bytes()
}
