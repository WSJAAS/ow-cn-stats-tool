// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"time"

	"ow-cn-stats-tool/internal/knowledge"
)

const (
	guideStats = iota
	guideEntity
	guideWorkshop
	guideParts
)

var guideProviders = [guideParts]string{"OverFast", "Wikidata", "Workshop.codes"}

// A failed check is independent of the time of the last usable value. Keep
// both across navigation; manual retry bypasses the automatic retry delay.
type guideInput struct {
	knowledge.Inputs
	retryAt [guideParts]time.Time
}

const publicRetryDelay = time.Minute

func (c *guideCache) matchWorkshop(h knowledge.Hero, in *guideInput) {
	if c.workshopAt.After(in.WorkshopAt) {
		if row, ok := knowledge.WorkshopMatch(h, c.workshop); ok {
			in.Workshop, in.WorkshopAt = row, c.workshopAt
			in.retryAt[guideWorkshop] = time.Time{}
		} else {
			// A missing/ambiguous row cannot be fixed by repeatedly fetching
			// a still-fresh shared feed. Keep this hero's previous good data.
			in.retryAt[guideWorkshop] = c.workshopAt.Add(time.Hour)
		}
	}
	if !c.workshopRetry.IsZero() {
		in.retryAt[guideWorkshop] = c.workshopRetry
	}
}

func (u *nativeUI) finishGuideRead(in guideInput) {
	v := &u.guide
	v.cache.inputs[v.hero.Key] = in
	v.busy--
	if v.busy == 0 {
		v.request.stop()
	}
	u.presentGuide()
}

// A new hero cancels its predecessor's personal entry and stats, but can
// join a pending roster-wide read. Only the UI thread updates cached data.
func (u *nativeUI) loadGuide(force bool) {
	v, a := &u.guide, u.a
	h := v.hero
	if u.panel != "guide" || h.Key == "" || v.busy != 0 {
		return
	}
	if v.cache.inputs == nil {
		v.cache.inputs = make(map[string]guideInput)
	}
	in := v.cache.inputs[h.Key]
	v.cache.matchWorkshop(h, &in)
	v.cache.inputs[h.Key] = in
	now := time.Now()
	due := func(part int, last time.Time, lifetime time.Duration) bool {
		retry := in.retryAt[part]
		if force {
			return !v.partial || !retry.IsZero()
		}
		if !retry.IsZero() {
			return !now.Before(retry)
		}
		return last.IsZero() || now.Sub(last) >= lifetime
	}
	stats := due(guideStats, in.StatsAt, publicRefreshInterval)
	entity := due(guideEntity, in.EntityAt, time.Hour)
	workshop := v.cache.workshopReq.cancel != nil || due(guideWorkshop, v.cache.workshopAt, time.Hour)
	if !stats && !entity && !workshop {
		if v.profile.Name == "" {
			u.presentGuide()
		}
		return
	}

	ctx := v.request.start(u.ctx)
	tr := a.publicTransport
	type apply func(*knowledge.Inputs, time.Time)
	start := func(part int, fetch func() apply) {
		v.busy++
		a.cleanup.Add(1)
		go func() {
			defer a.cleanup.Done()
			accept := fetch()
			at := time.Now()
			a.postWorker(ctx, func() {
				if ctx.Err() != nil || a.quitting || u.panel != "guide" || v.hero.Key != h.Key {
					return
				}
				cur := v.cache.inputs[h.Key]
				if accept == nil {
					cur.retryAt[part] = at.Add(publicRetryDelay)
				} else {
					accept(&cur.Inputs, at)
					cur.retryAt[part] = time.Time{}
				}
				u.finishGuideRead(cur)
			})
		}()
	}
	if stats {
		start(guideStats, func() apply {
			data, err := knowledge.FetchStats(ctx, h, tr)
			// A response with a role but no skills can still be valid JSON.
			// Don't let it erase a previously usable online entry.
			if err != nil || len(in.Stats.Abilities) > 0 && len(data.Abilities) == 0 {
				return nil
			}
			return func(dst *knowledge.Inputs, at time.Time) { dst.Stats, dst.StatsAt = data, at }
		})
	}
	if entity {
		seed := h
		if in.Entity.QID == h.QID && in.Entity.Revision != "" {
			seed = in.Entity
		}
		start(guideEntity, func() apply {
			data, err := knowledge.FetchEntity(ctx, seed, tr)
			if err != nil {
				return nil
			}
			return func(dst *knowledge.Inputs, at time.Time) { dst.Entity, dst.EntityAt = data, at }
		})
	}
	if workshop {
		u.loadWorkshop()
	}
	v.total = v.busy
	u.presentGuide()
}

func (u *nativeUI) loadWorkshop() {
	v, a := &u.guide, u.a
	c := &v.cache
	v.busy++
	if c.workshopReq.cancel != nil {
		return
	}
	ctx, tr := c.workshopReq.start(u.ctx), a.publicTransport
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		rows, err := knowledge.FetchWorkshop(ctx, tr)
		at := time.Now()
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != "guide" {
				return
			}
			c.workshopReq.stop()
			if err != nil {
				c.workshopRetry = at.Add(publicRetryDelay)
			} else {
				c.workshop, c.workshopAt, c.workshopRetry = rows, at, time.Time{}
			}
			if v.hero.Key != "" {
				in := c.inputs[v.hero.Key]
				c.matchWorkshop(v.hero, &in)
				u.finishGuideRead(in)
			}
		})
	}()
}
