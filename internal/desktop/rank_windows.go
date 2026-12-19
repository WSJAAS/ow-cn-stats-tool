package desktop

import (
	"strings"
	"unsafe"
)

// Use the same tier colors as the original rank cards. Render the shield
// directly in device pixels; there is no external image or font dependency.
var tiers = map[string]colorRef{
	"青铜": rgb(0xa36c44), "白银": rgb(0x8294ae), "黄金": rgb(0xc48a23),
	"白金": rgb(0x278caa), "翡翠": rgb(0x169371), "钻石": rgb(0x4689de),
	"大师": rgb(0x8d59cf), "宗师": rgb(0xc6637c), "英杰": rgb(0xd04466),
}

func rankColor(rank string) (string, colorRef) {
	tier, _, _ := strings.Cut(strings.TrimSpace(rank), " ")
	if color, ok := tiers[tier]; ok {
		return tier, color
	}
	return "", rgb(0x8597af)
}

func (c *canvas) emblem(x, y int, rank string) {
	if y+40 < c.area.y || y >= c.area.y+c.area.h {
		return
	}
	tier, fill := rankColor(rank)
	poly := func(ink colorRef, coords ...int) {
		var pts [10]point
		for i := 0; i < len(coords); i += 2 {
			pts[i/2] = point{int32(c.px(x + coords[i])), int32(c.px(y + coords[i+1]))}
		}
		setBrushColor.Call(c.dc, uintptr(ink))
		gdi.NewProc("Polygon").Call(c.dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(coords)/2))
	}
	white := rgb(0xffffff)
	poly(fill, 18, 2, 33, 9, 30, 28, 18, 38, 6, 28, 3, 9)
	poly((fill>>1&0x7f7f7f)+(fill>>2&0x3f3f3f), 18, 2, 33, 9, 30, 28, 18, 38)
	switch tier {
	case "":
		c.box(x+12, y+19, 12, 2, 0, white)
	case "青铜", "白银":
		poly(white, 10, 14, 18, 20, 26, 14, 26, 17, 18, 23, 10, 17)
		if tier == "白银" {
			poly(white, 12, 22, 18, 26, 24, 22, 24, 25, 18, 29, 12, 25)
		}
	case "黄金", "白金", "翡翠", "钻石":
		poly(white, 18, 9, 26, 19, 18, 30, 10, 19)
		if tier != "黄金" {
			poly(fill, 18, 12, 23, 19, 18, 27, 13, 19)
		}
		if tier == "白金" || tier == "翡翠" {
			poly(white, 18, 15, 21, 19, 18, 24, 15, 19)
		}
		if tier == "钻石" {
			c.box(x+17, y+10, 2, 18, 0, white)
			c.box(x+11, y+18, 14, 2, 0, white)
		}
	default:
		poly(white, 18, 8, 21, 16, 29, 19, 21, 22, 18, 30, 15, 22, 7, 19, 15, 16)
		if tier == "宗师" || tier == "英杰" {
			poly(white, 10, 11, 18, 5, 26, 11, 26, 13, 18, 8, 10, 13)
		}
		if tier == "英杰" {
			c.box(x+16, y+17, 4, 4, 2, fill)
		}
	}
}
