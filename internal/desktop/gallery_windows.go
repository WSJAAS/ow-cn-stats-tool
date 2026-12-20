// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"slices"
	"strconv"
	"strings"
)

// Indices follow the competitive rankList in the official Dashen catalog.
var rankNames = [...]string{"青铜", "白银", "黄金", "白金", "翡翠", "钻石", "大师", "宗师", "英杰"}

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
	width, height := min(794, w-24), min(504, h-24)
	x, y := (w-width)/2, (h-height)/2
	u.maxScroll = 0
	u.hit("panelBackdrop", "", 0, 0, w, h, u.closeGallery)
	u.hit("panelSurface", "", x, y, width, height, nil)
	u.hit("windowDrag", "", 0, 0, w, 56, nil)
	u.hit("windowDrag", "", x, y, width, 54, nil)
	u.box(x, y, width, height, 16, u.c.surface)
	u.text(x+20, y+12, 146, 34, -20, u.c.ink, "段位一览")
	back := "返回战绩"
	if u.galleryAbout {
		back = "返回关于"
	}
	u.button("galleryClose", back, headingRight(w, x+width-20, y+12)-96, y+12, 96, 34, "soft", u.closeGallery)

	x, y, width, height = x+18, y+60, width-36, height-78
	left := width * 40 / 100
	u.drawRankPortrait(x, y, left, height)
	gx, gw := x+left+16, width-left-16
	for i, name := range rankNames {
		col, row := i%3, i/3
		xx, yy := gx+col*(gw+gap)/3, y+row*(height+gap)/3
		cw := gx + (col+1)*(gw+gap)/3 - gap - xx
		ch := y + (row+1)*(height+gap)/3 - gap - yy
		active := i == u.galleryRank
		hot := u.hit("gallery-"+strconv.Itoa(i), "", xx, yy, cw, ch, func() { u.galleryRank = i; u.redraw() })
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
		// Step by 8 DIP to bound the number of cached sizes while resizing.
		icon := min(cw-20, ch-42) / 8 * 8
		u.rankArt(i, xx+(cw-icon)/2, yy+(ch-26-icon)/2, icon)
		u.center(xx, yy+ch-32, cw, 24, size, ink, name)
	}
}

func (u *nativeUI) drawRankPortrait(x, y, w, h int) {
	i := u.galleryRank
	name := rankNames[i]
	u.box(x, y, w, h, 12, mixMiniColor(u.c.surface, tiers[name], 0.1))
	size := min(184, w-36, h-80)
	top := y + (h-size-56)/2
	u.rankArt(i, x+(w-size)/2, top, size)
	u.center(x, top+size+18, w, 34, -22, u.c.ink, name)
}
