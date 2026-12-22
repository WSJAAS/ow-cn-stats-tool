// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"time"

	"ow-cn-stats-tool/internal/knowledge"
)

// Only visible cards ask for an image. A draw schedules at most four requests,
// and each completion repaints the current viewport instead of draining an old list.
type guidePortraits struct {
	index          map[string]knowledge.Portrait
	indexed, retry time.Time
	images         map[string]guidePhoto
	ctx            context.Context
	cancel         context.CancelFunc
	pending        map[string]bool
}

type guidePhoto struct {
	bitmap *avatarBitmap
	link   string
	loaded time.Time
}

func (p *guidePortraits) stop() {
	if p.cancel != nil {
		p.cancel()
	}
	p.ctx, p.cancel, p.pending = nil, nil, nil
}

func (u *nativeUI) requestPortrait(key string) {
	v, a := &u.guide, u.a
	p := &v.cache.portraits
	if u.panel != "guide" || a.quitting || p.pending[key] || p.pending[""] || len(p.pending) >= 4 || time.Now().Before(p.retry) {
		return
	}
	if p.ctx == nil {
		p.ctx, p.cancel = context.WithCancel(u.ctx)
		p.pending = make(map[string]bool)
	}
	if !p.indexed.IsZero() && time.Since(p.indexed) > 24*time.Hour && len(p.pending) == 0 {
		p.index, p.images = nil, nil
		p.indexed = time.Time{}
		if u.d2d != nil {
			u.d2d.releaseBitmaps()
		}
	}
	if p.index == nil {
		key = ""
	} else if _, ok := p.index[key]; !ok {
		return
	}
	if old, ok := p.images[key]; ok && (old.bitmap != nil || time.Since(old.loaded) < time.Minute) {
		return
	}
	entry, ctx, tr := p.index[key], p.ctx, a.publicTransport
	p.pending[key] = true
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		var index map[string]knowledge.Portrait
		var photo guidePhoto
		if key == "" {
			index, _ = knowledge.FetchPortraits(ctx, tr)
		} else {
			for i, link := range []string{entry.Icon, entry.Small} {
				if ctx.Err() != nil {
					return
				}
				if link == "" || i > 0 && link == entry.Icon {
					continue
				}
				if bitmap := loadBitmap(ctx, link, tr, true); bitmap != nil {
					photo.bitmap, photo.link = bitmap, link
					break
				}
			}
		}
		at := time.Now()
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != "guide" {
				return
			}
			delete(p.pending, key)
			switch {
			case key != "":
				photo.loaded = at
				p.images[key] = photo
			case len(index) == 0:
				p.retry = at.Add(time.Minute)
			default:
				p.index, p.indexed = index, at
				p.images = make(map[string]guidePhoto)
			}
			if v.tab == "trace" && (key == "" || key == v.hero.Key) {
				v.layout = patchLayout{}
			}
			u.redraw()
		})
	}()
}

func (u *nativeUI) guidePortrait(key, role string, x, y, size int) {
	u.requestPortrait(key)
	photo := u.guide.cache.portraits.images[key]
	if b := photo.bitmap; b != nil {
		if u.useD2D() {
			// Hero artwork has a separate cache from the active player's avatar.
			id := iconKey{name: "hero-portrait-" + key}
			entry := u.d2d.bitmaps[id]
			if entry.bmp == nil {
				entry = cachedBitmap{bmp: u.d2d.createBitmap(b.side, b.side, b.bgra), w: b.side, h: b.side}
				if entry.bmp != nil {
					u.d2d.bitmaps[id] = entry
				}
			}
			if u.d2d.drawBitmap(entry.bmp, entry.w, entry.h, float32(x), float32(y), float32(size), float32(size), 10) {
				return
			}
		} else if u.paintAvatar(x, y, size, b) {
			return
		}
	}
	u.box(x, y, size, size, 10, u.c.tint)
	u.drawRoleTinted(guideIcon(role), x+size/4, y+size/4, size/2, u.c.accent)
}
