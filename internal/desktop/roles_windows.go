// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	"image/png"
	"strconv"
	"unsafe"
)

//go:embed roles/*.png
var roleArt embed.FS

type roleIcon struct {
	handle uintptr
	size   int
}

func (icon *roleIcon) close() {
	if icon.handle != 0 {
		user.NewProc("DestroyIcon").Call(icon.handle)
	}
	*icon = roleIcon{}
}
func (u *nativeUI) releaseRoles() {
	for i := range u.squids {
		u.squids[i].close()
	}
	for i := range u.rankIcons {
		for j := range u.rankIcons[i] {
			u.rankIcons[i][j].close()
		}
	}
}

// Windows decodes the same transparent PNG payload used by an ICO entry.
// Retain one HICON per role, rebuilding only on a DPI change.
func (u *nativeUI) drawRole(key string, x, y, size int) {
	for i, k := range roleKeys {
		if key == k {
			u.paintRole(i, x, y, size)
			return
		}
	}
}
func (u *nativeUI) roleIcon(i, x, y int) { u.paintRole(i, x, y, 36) }
func (u *nativeUI) paintRole(i, x, y, logical int) {
	u.drawMascot(&u.squids[i], roleKeys[i], x, y, logical, 36)
}

func (u *nativeUI) rankArt(index, x, y, size int) {
	if index < 0 || index >= len(u.rankIcons) {
		return
	}
	slot, resolution := 0, 36
	if size > 40 {
		slot, resolution = 1, 128
	}
	if size > 148 {
		slot, resolution = 2, 320
	}
	u.drawMascot(&u.rankIcons[index][slot], "rank-"+strconv.Itoa(index), x, y, size, resolution)
}

func (u *nativeUI) drawMascot(icon *roleIcon, name string, x, y, logical, resolution int) {
	if y+logical <= u.area.y || y >= u.area.y+u.area.h {
		return
	}
	size := u.px(resolution)
	if icon.size != size {
		icon.close()
		icon.size = size
		data, err := roleArt.ReadFile("roles/" + name + ".png")
		if err == nil && len(data) > 0 {
			data = filteredIcon(data, size)
			icon.handle = first(user.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0))
		}
	}
	if icon.handle != 0 {
		user.NewProc("DrawIconEx").Call(u.dc, uintptr(u.px(x)), uintptr(u.px(y)), icon.handle, uintptr(u.px(logical)), uintptr(u.px(logical)), 0, 0, 3)
	}
}

// USER32 otherwise samples a single source pixel per destination pixel.
// Average the premultiplied colors before creating each cached small HICON,
// keeping outlines smooth without introducing a matte around transparent art.
func filteredIcon(data []byte, size int) []byte {
	if size <= 0 || size > 240 {
		return data
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil || min(im.Bounds().Dx(), im.Bounds().Dy()) <= size {
		return data
	}
	src := image.NewRGBA(im.Bounds())
	draw.Draw(src, src.Rect, im, im.Bounds().Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		top, bottom := y*src.Rect.Dy()/size, (y+1)*src.Rect.Dy()/size
		for x := 0; x < size; x++ {
			left, right := x*src.Rect.Dx()/size, (x+1)*src.Rect.Dx()/size
			var rgba [4]int
			for yy := top; yy < bottom; yy++ {
				for i := yy*src.Stride + left*4; i < yy*src.Stride+right*4; i += 4 {
					for ch := range rgba {
						rgba[ch] += int(src.Pix[i+ch])
					}
				}
			}
			n := (right - left) * (bottom - top)
			for ch, v := range rgba {
				dst.Pix[y*dst.Stride+x*4+ch] = byte((v + n/2) / n)
			}
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, dst) != nil {
		return data
	}
	return buf.Bytes()
}
