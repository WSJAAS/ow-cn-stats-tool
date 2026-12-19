// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"runtime"
	"testing"
	"unsafe"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
)

// Only use an in-memory 32-bit DIB. No HWND, screen capture or user data.
func mascotCanvas(t *testing.T) *nativeUI {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(0))
	if dc == 0 {
		t.Fatal("CreateCompatibleDC failed")
	}
	t.Cleanup(func() { gdi.NewProc("DeleteDC").Call(dc) })
	header := avatarHeader{size: 40, width: 800, height: -520, planes: 1, bits: 32}
	var bits uintptr
	bmp := first(gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0))
	if bmp == 0 {
		t.Fatal("CreateDIBSection failed")
	}
	old := first(selectObject.Call(dc, bmp))
	selectObject.Call(dc, first(stockObject.Call(18)))
	selectObject.Call(dc, first(stockObject.Call(8)))
	gdi.NewProc("SetBkMode").Call(dc, 1)
	u := &nativeUI{canvas: canvas{dc: dc, dpi: 96, area: region{0, 0, 800, 520}, fonts: map[int]uintptr{}, c: lightColors}}
	t.Cleanup(func() {
		u.releaseRoles()
		selectObject.Call(dc, first(stockObject.Call(17)))
		for _, font := range u.fonts {
			deleteObject.Call(font)
		}
		selectObject.Call(dc, old)
		deleteObject.Call(bmp)
	})
	return u
}

func TestMascotPNGs(t *testing.T) {
	names := []string{"tank", "dps", "healer"}
	for i := 0; i < 9; i++ {
		names = append(names, fmt.Sprintf("rank-%d", i))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			data, err := roleArt.ReadFile("roles/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			rgba := image.NewRGBA(img.Bounds())
			draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
			clear, solid := false, false
			for i := 3; i < len(rgba.Pix); i += 4 {
				clear = clear || rgba.Pix[i] == 0
				solid = solid || rgba.Pix[i] == 255
				if clear && solid {
					break
				}
			}
			if !clear || !solid {
				t.Error("expected both transparent background and opaque illustration")
			}
		})
	}
}

func TestMascotIconsGDI(t *testing.T) {
	u := mascotCanvas(t)
	pixel := gdi.NewProc("GetPixel")
	for _, dpi := range []int{96, 144} {
		u.dpi = dpi
		var icons []*roleIcon
		samples := map[[256]uintptr]string{}
		check := func(name string, icon *roleIcon, size int, paint func()) {
			t.Helper()
			u.box(0, 0, size, size, 0, u.c.surface)
			paint()
			if icon.handle == 0 || icon.size != u.px(size) {
				t.Fatalf("%s: no HICON at %d DPI, size %d", name, dpi, size)
			}
			// Compare the displayed pixels, not file hashes or metadata.
			var grid [256]uintptr
			visible := false
			for i := range grid {
				x, y := ((i%16)*2+1)*u.px(size)/32, ((i/16)*2+1)*u.px(size)/32
				grid[i] = first(pixel.Call(u.dc, uintptr(x), uintptr(y)))
				visible = visible || grid[i] != uintptr(u.c.surface)
			}
			if !visible {
				t.Fatalf("blank drawing: %s", name)
			}
			if size == 36 {
				if other, ok := samples[grid]; ok {
					t.Fatalf("identical icons: %s and %s", other, name)
				}
				samples[grid] = name
			}
			before := icon.handle
			paint()
			if before != icon.handle {
				t.Fatalf("%s replaced a cached HICON", name)
			}
			icons = append(icons, icon)
		}
		for i, name := range roleKeys {
			check(name, &u.squids[i], 36, func() { u.roleIcon(i, 0, 0) })
		}
		for i, name := range rankNames {
			for slot, size := range []int{36, 128, 320} {
				check(name, &u.rankIcons[i][slot], size, func() { u.rankArt(i, 0, 0, size) })
			}
		}
		handles := make([]uintptr, len(icons))
		for i, icon := range icons {
			handles[i] = icon.handle
		}
		u.releaseRoles()
		for i, icon := range icons {
			if *icon != (roleIcon{}) {
				t.Fatalf("slot %d not reset after release", i)
			}
			if duplicate := first(user.NewProc("CopyIcon").Call(handles[i])); duplicate != 0 {
				user.NewProc("DestroyIcon").Call(duplicate)
				t.Fatalf("slot %d still owns a live HICON after release", i)
			}
		}
		t.Logf("%d DPI: %d distinct icons, %d cached handles released", dpi, len(samples), len(icons))
	}
}

func TestMascotOutcomeRows(t *testing.T) {
	u := mascotCanvas(t)
	pixel := gdi.NewProc("GetPixel")
	for theme, colors := range map[string]palette{"light": lightColors, "dark": darkColors} {
		u.c = colors
		for _, result := range []string{"胜", "负", "平"} {
			bg, _ := u.outcome(result)
			r, g, b := int(bg&255), int(bg>>8&255), int(bg>>16&255)
			green := g > max(r, b)
			red := r > max(g, b) && g <= b
			yellow := min(r, g) > b && r >= g
			if !map[string]bool{"胜": green, "负": red, "平": yellow}[result] || bg == colors.surface {
				t.Fatalf("%s %s: unexpected RGB %d/%d/%d", theme, result, r, g, b)
			}
			// With no role reported, its area must contain only the outcome tint,
			// never a second layer of win/loss/draw lettering or a colored badge.
			m := dashen.Match{ID: "test", Result: result}
			u.rows = []reportRow{{Match: m}}
			u.drawMatchRow(0, 0, 720, 49, 0, matchColumns(680))
			u.drawMiniRow(360, 60, 26, m, 1, false)
			u.records.data = archive.Page{Matches: []archive.Match{{Match: m, Mode: "sport"}}, Total: 1}
			u.drawArchiveRows(0, 100, 720, 180)
			for _, a := range []region{{14, 10, 27, 28}, {12, 63, 23, 20}, {242, 137, 29, 29}} {
				for y := a.y; y < a.y+a.h; y++ {
					for x := a.x; x < a.x+a.w; x++ {
						if got := first(pixel.Call(u.dc, uintptr(x), uintptr(y))); got != uintptr(bg) {
							t.Fatalf("%s %s: unexpected pixel at %d,%d: got %#x want %#x", theme, result, x, y, got, bg)
						}
					}
				}
			}
		}
	}
}
