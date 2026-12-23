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
	bitmap        *avatarBitmap
	link          string
	loaded, retry time.Time
	entry         knowledge.Portrait
}

func (p *guidePortraits) stop() {
	if p.cancel != nil {
		p.cancel()
	}
	p.ctx, p.cancel, p.pending = nil, nil, nil
}

func (p *guidePortraits) changeView() {
	// The shared index is the only read in flight while it is loading.
	// Changing from the list to a hero does not change that request.
	if !p.pending[""] {
		p.stop()
	}
}

func (p *guidePortraits) hasFailedImages() bool {
	for _, image := range p.images {
		if !image.retry.IsZero() {
			return true
		}
	}
	return false
}

func (u *nativeUI) refreshPortraits() {
	p := &u.guide.cache.portraits
	if u.panel != "guide" || u.guide.hero.Key != "" || len(p.pending) != 0 {
		return
	}
	if p.retry.IsZero() && p.hasFailedImages() && time.Since(p.indexed) < 24*time.Hour {
		// On a partial failure, the next draw retries only visible images.
		// An index refresh would also repeat a successful request.
		for key, image := range p.images {
			if !image.retry.IsZero() {
				image.retry = time.Time{}
				p.images[key] = image
			}
		}
	} else {
		p.retry = time.Time{}
		u.requestPortrait("")
	}
	u.redraw()
}

func (u *nativeUI) dropPortraitBitmap(key string) {
	if u.d2d != nil {
		id := iconKey{name: "hero-portrait-" + key}
		if old, ok := u.d2d.bitmaps[id]; ok {
			comRelease(old.bmp)
			delete(u.d2d.bitmaps, id)
		}
	}
}

func (u *nativeUI) requestPortrait(key string) {
	v, a := &u.guide, u.a
	p := &v.cache.portraits
	if u.panel != "guide" || a.quitting || a.minimized || p.pending[key] || p.pending[""] || len(p.pending) >= 4 || time.Now().Before(p.retry) {
		return
	}
	if p.ctx == nil {
		p.ctx, p.cancel = context.WithCancel(u.ctx)
		p.pending = make(map[string]bool)
	}
	if key == "" || p.index == nil || !p.indexed.IsZero() && time.Since(p.indexed) >= 24*time.Hour && len(p.pending) == 0 {
		key = ""
	} else if _, ok := p.index[key]; !ok {
		return
	}
	if old, ok := p.images[key]; ok && (time.Now().Before(old.retry) || old.bitmap != nil && old.entry == p.index[key]) {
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
				if photo.bitmap != nil {
					photo.loaded, photo.entry = at, entry
					u.dropPortraitBitmap(key)
					p.images[key] = photo
				} else {
					old := p.images[key]
					old.retry = at.Add(publicRetryDelay)
					p.images[key] = old
				}
			case len(index) == 0:
				p.retry = at.Add(publicRetryDelay)
			default:
				if p.images == nil {
					p.images = make(map[string]guidePhoto)
				}
				for hero, old := range p.images {
					if item, ok := index[hero]; !ok || item.GUID != p.index[hero].GUID {
						// Never reuse artwork across a changed or ambiguous identity.
						u.dropPortraitBitmap(hero)
						delete(p.images, hero)
					} else if !old.retry.IsZero() {
						old.retry = time.Time{}
						p.images[hero] = old
					}
				}
				p.index, p.indexed, p.retry = index, at, time.Time{}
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
