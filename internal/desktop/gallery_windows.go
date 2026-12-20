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
	u.hit("panelBackdrop", "", 0, 0, w, h, u.goBack)
	u.hit("panelSurface", "", x, y, width, height, nil)
	u.hit("windowDrag", "", 0, 0, w, 56, nil)
	u.hit("windowDrag", "", x, y, width, 54, nil)
	u.elevatedCard(x, y, width, height, 12, true)
	u.backButton("galleryClose", x+18, y+12)
	u.text(x+104, y+12, 146, 32, -20, u.c.ink, "段位一览")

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
		tierCol := tiers[name]
		fill, border, ink, size := u.c.soft, u.c.edge, u.c.ink, 13
		if active {
			fill, border, ink, size = mixMiniColor(u.c.surface, tierCol, 0.14), tierCol, tierCol, -14
			if u.c.dark {
				ink = u.c.ink
			}
		} else if hot {
			fill, border = u.c.elevated, tierCol
		}
		u.borderBox(xx, yy, cw, ch, 9, fill, border)
		if active {
			strength := float32(0.20)
			if u.c.dark {
				strength = 0.30
			}
			u.rankGlow(xx+1, yy+1, cw-2, ch-2, 8, tierCol, float32(xx+cw/2), float32(yy+ch/2-8), float32(cw)*0.55, float32(ch)*0.55, strength)
			if u.useD2D() {
				u.d2d.strokeRoundRect(float32(xx), float32(yy), float32(cw), float32(ch), 9, 1.5, tierCol, 0.95)
			}
		}
		// Step by 8 DIP to bound the number of cached sizes while resizing.
		icon := min(cw-20, ch-42) / 8 * 8
		u.rankArt(i, xx+(cw-icon)/2, yy+(ch-26-icon)/2, icon)
		u.center(xx, yy+ch-30, cw, 22, size, ink, name)
	}
}

func (u *nativeUI) drawRankPortrait(x, y, w, h int) {
	i := u.galleryRank
	name := rankNames[i]
	tierCol := tiers[name]
	bg := mixMiniColor(u.c.soft, tierCol, 0.08)
	u.borderBox(x, y, w, h, 10, bg, mixMiniColor(u.c.edge, tierCol, 0.45))
	strength := float32(0.28)
	if u.c.dark {
		strength = 0.42
	}
	u.rankGlow(x+1, y+1, w-2, h-2, 9, tierCol, float32(x+w/2), float32(y+h/2-18), float32(w)*0.58, float32(h)*0.48, strength)
	if u.useD2D() {
		u.d2d.drawTopGlow(float32(x+12), float32(y)+0.5, float32(w-24), 1.5, tierCol, u.c.cyan, 0.72)
	}
	size := min(184, w-36, h-88)
	top := y + (h-size-64)/2
	u.rankArt(i, x+(w-size)/2, top, size)
	u.center(x, top+size+16, w, 32, -22, u.c.ink, name)
	u.monoCenter(x, top+size+48, w, 20, 11, u.c.muted, "COMPETITIVE TIER "+strconv.Itoa(i+1)+" / 9")
}
