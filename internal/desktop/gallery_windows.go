// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"slices"
	"strconv"
	"strings"
)

// Indices follow the order of the nine illustrations in the resource set.
var rankNames = [...]string{"青铜", "白银", "黄金", "白金", "翡翠", "钻石", "大师", "宗师", "英杰"}

var rankOutfits = [...]struct{ name, detail string }{
	{"铜盔潜水员", "戴上铜制潜水盔，向深海出发。"},
	{"银甲骑士", "披上银甲，守在队友身前。"},
	{"太阳战士", "灿金战甲映着初升的太阳。"},
	{"白金舰长", "戴好舰长帽，掌舵穿过风浪。"},
	{"森林游侠", "藏身绿叶间，追踪林中的足迹。"},
	{"冰晶勇士", "冰晶在铠甲上凝成锋芒。"},
	{"星月法师", "把月光和星尘织成魔法。"},
	{"赤甲武士", "赤色战甲随海风扬起。"},
	{"天翼王冠", "展开双翼，让王冠掠过云端。"},
}

func rankIndex(rank string) int {
	name := strings.TrimSpace(rank)
	// Accept both "钻石 2" and "钻石2", never an arbitrary prefix.
	if n := len(name); n > 0 && name[n-1] >= '1' && name[n-1] <= '5' {
		name = strings.TrimSpace(name[:n-1])
	}
	return slices.Index(rankNames[:], name)
}

type galleryState struct {
	galleryRank  int
	galleryAbout bool
}

func (u *nativeUI) openGallery(rank string) {
	fromAbout, draft := u.panel == "about", u.draft
	u.openPanel("gallery")
	u.galleryState = galleryState{galleryRank: max(0, rankIndex(rank)), galleryAbout: fromAbout}
	if fromAbout {
		u.draft = draft
	}
}

func (u *nativeUI) closeGallery() {
	fromAbout, draft := u.galleryAbout, u.draft
	u.galleryState = galleryState{}
	if !fromAbout {
		u.closePanels()
		return
	}
	u.openPanel("about")
	u.draft = draft
}

func (u *nativeUI) drawGallery(w, h int) {
	const gap = 10
	width, height := min(940, w-24), min(630, h-24)
	x, y := (w-width)/2, (h-height)/2
	u.maxScroll = 0
	u.hit("panelBackdrop", "", 0, 0, w, h, u.closeGallery)
	u.hit("panelSurface", "", x, y, width, height, nil)
	u.box(x, y, width, height, 16, u.c.surface)
	u.text(x+20, y+12, 146, 34, -20, u.c.ink, "小鱿段位图鉴")
	u.text(x+174, y+14, width-308, 32, 13, u.c.muted, "原创装备 · 与游戏官方无关联")
	back := "返回战绩"
	if u.galleryAbout {
		back = "返回关于"
	}
	u.button("galleryClose", back, x+width-116, y+12, 96, 34, "soft", u.closeGallery)

	x, y, width, height = x+18, y+60, width-36, height-78
	left := width * 42 / 100
	u.drawRankPortrait(x, y, left, height)
	gx, gw := x+left+16, width-left-16
	for i, name := range rankNames {
		col, row := i%3, i/3
		xx, yy := gx+col*(gw+gap)/3, y+row*(height+gap)/3
		cw := gx + (col+1)*(gw+gap)/3 - gap - xx
		ch := y + (row+1)*(height+gap)/3 - gap - yy
		active := i == u.galleryRank
		hot := u.hit("gallery-"+strconv.Itoa(i), rankOutfits[i].name, xx, yy, cw, ch, func() { u.galleryRank = i; u.redraw() })
		fill, ink, size := u.c.soft, u.c.ink, 14
		if hot || active {
			fill, ink = u.c.tint, u.c.accent
		}
		if active {
			u.box(xx, yy, cw, ch, 11, u.c.accent)
			u.box(xx+2, yy+2, cw-4, ch-4, 9, fill)
			size = -14
		} else {
			u.box(xx, yy, cw, ch, 11, fill)
		}
		icon := min(cw-16, ch-34)
		u.rankArt(i, xx+(cw-icon)/2, yy+(ch-24-icon)/2, icon)
		u.center(xx, yy+ch-29, cw, 24, size, ink, name)
	}
}

func (u *nativeUI) drawRankPortrait(x, y, w, h int) {
	i := u.galleryRank
	name, gear := rankNames[i], rankOutfits[i]
	tier := tiers[name]
	u.box(x, y, w, h, 12, mixMiniColor(u.c.surface, tier, 0.08))
	diameter := min(w-22, h-90)
	top := y + (h-76-diameter)/2
	u.box(x+(w-diameter)/2, top, diameter, diameter, diameter/2, mixMiniColor(u.c.surface, tier, 0.18))
	size := diameter - 12
	u.rankArt(i, x+(w-size)/2, top+6, size)
	u.center(x+6, y+h-76, w-12, 32, -19, u.c.ink, name+" · "+gear.name)
	u.center(x+6, y+h-42, w-12, 24, 13, u.c.muted, gear.detail)
}
