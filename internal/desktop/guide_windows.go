// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/knowledge"
	"ow-cn-stats-tool/internal/patchnotes"
)

// A bounded, in-memory cache keyed exclusively by the bundled roster.
// Untrusted responses, player identifiers and debug projections are never saved.
type guideCache struct {
	portraits  guidePortraits
	inputs     map[string]knowledge.Inputs
	workshop   []knowledge.WorkshopHero
	workshopAt time.Time
}

type guideEntry uint8

const (
	guideFromToolbar guideEntry = iota
	guideFromSettings
	guideFromProfile
)

type guideView struct {
	cache         guideCache
	entry         guideEntry
	query, role   string
	listScroll    int
	hero          knowledge.Hero
	book          abilityBook
	tab, previous string
	request       reportRequest
	busy          int
	partial       bool
	failedSources []string // debug only; no transport errors
	profile       knowledge.Profile
	trace         []knowledge.Evidence
	history       patchView
	changes       []knowledge.Change
	layout        patchLayout
}

func (v *guideView) close() {
	v.cache.portraits.stop()
	v.request.stop()
	v.history.request.stop()
	*v = guideView{cache: v.cache}
}

func (u *nativeUI) knownHero(name string) bool {
	_, ok := knowledge.Find(name)
	return ok
}

func (u *nativeUI) openGuide(name string) {
	if u.panel == "settings" {
		if u.panelBusy {
			return
		}
		u.openSettingsPage("guide")
		u.guide.entry = guideFromSettings
		return
	}
	if name == "" {
		u.openPanel("guide")
		u.guide.entry = guideFromToolbar
		return
	}
	if h, ok := knowledge.Find(name); ok {
		u.openPanel("guide")
		u.guide.entry = guideFromProfile
		u.chooseGuide(h)
	}
}

func (u *nativeUI) backGuide() {
	v := &u.guide
	switch {
	case v.tab == "trace":
		u.guideTab(v.previous)
	case v.tab == "changes" && v.book.drilled:
		u.guideTab("book")
		u.scrollPanel = v.book.scroll
	case v.entry == guideFromProfile:
		u.closePanels()
	case v.hero.Key != "":
		entry, query, role, scroll := v.entry, v.query, v.role, v.listScroll
		v.close()
		v.entry, v.query, v.role = entry, query, role
		u.scrollPanel = scroll
		u.redraw()
	case v.entry == guideFromSettings:
		u.openSettings()
	default:
		u.closePanels()
	}
}

func (u *nativeUI) disableDebug() {
	u.a.debug = false
	v := &u.guide
	v.trace = nil
	v.failedSources = nil
	v.layout = patchLayout{}
	if v.tab == "trace" {
		v.tab = v.previous
		if v.tab == "" || v.tab == "trace" {
			v.tab = "book"
		}
		u.scrollPanel = 0
	}
	u.hits = nil
	u.hover, u.tip = "", false
	u.redraw()
}

func (v *guideView) filtered() []knowledge.Hero {
	return slices.DeleteFunc(knowledge.Roster(), func(h knowledge.Hero) bool {
		return v.role != "" && h.Role != v.role || !knowledge.Matches(h, v.query)
	})
}

func (u *nativeUI) submitGuide() {
	v := &u.guide
	if u.panel != "guide" || v.hero.Key != "" {
		return
	}
	if h, ok := knowledge.Find(v.query); ok && (v.role == "" || v.role == h.Role) {
		u.chooseGuide(h)
	} else if items := v.filtered(); len(items) == 1 {
		u.chooseGuide(items[0])
	}
}

func (u *nativeUI) chooseGuide(h knowledge.Hero) {
	v := &u.guide
	if u.panel != "guide" || v.hero.Key != "" {
		return
	}
	v.hero, v.listScroll, v.tab = h, u.scrollPanel, "book"
	v.book = abilityBook{skills: h.Abilities()}
	if match, ok := h.MatchAbility(v.query); ok {
		v.book.selectSkill(h, match.Name)
	} else if len(v.book.skills) > 0 {
		v.book.selectSkill(h, v.book.skills[0].Name)
	}
	v.cache.portraits.stop()
	u.scrollPanel = 0
	u.destroyEdits()
	u.loadGuide(false)
}

func (u *nativeUI) guideTab(tab string) {
	v := &u.guide
	if u.panel != "guide" || v.hero.Key == "" || tab == v.tab {
		return
	}
	switch tab {
	case "trace":
		if !u.a.debug {
			return
		}
		v.previous = v.tab
	case "book", "skills", "perks", "stadium", "changes":
		if v.book.drilled && tab != "changes" {
			v.book.filter, v.history.mode = "", ""
			v.book.drilled = false
		}
	default:
		return
	}
	v.tab = tab
	v.layout = patchLayout{}
	u.scrollPanel = 0
	if tab == "changes" && v.history.source == "" {
		u.guideMonth("", false)
	}
	u.redraw()
}

var mapChinese = kernel.NewProc("LCMapStringW")

// Convert the writing system locally. Preserve returned strings on failure.
func simplified(text string) string {
	src, err := windows.UTF16FromString(text)
	if err != nil || len(src) < 2 {
		return text
	}
	dst := make([]uint16, 2*len(src))
	n := first(mapChinese.Call(0x0804, 0x02000000, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)-1), uintptr(unsafe.Pointer(&dst[0])), uintptr(len(dst))))
	if n == 0 {
		return text
	}
	return windows.UTF16ToString(dst[:n])
}

func (u *nativeUI) presentGuide() {
	v := &u.guide
	id := ""
	if u.a.debug && u.a.catalog != nil {
		id = u.a.catalog.HeroID(v.hero.Name)
	}
	v.profile, v.trace = knowledge.Present(v.hero, v.cache.inputs[v.hero.Key], id, u.a.debug, simplified)
	v.layout = patchLayout{}
	u.redraw()
}

// Do not wait for the slowest provider to show a result. Apply only on the
// window thread, checking the selection's lifetime *after* leaving the queue.
func (u *nativeUI) loadGuide(force bool) {
	v, a := &u.guide, u.a
	h := v.hero
	if u.panel != "guide" || h.Key == "" || v.busy != 0 {
		return
	}
	if v.cache.inputs == nil {
		v.cache.inputs = make(map[string]knowledge.Inputs)
	}
	in := v.cache.inputs[h.Key]
	v.partial = false
	v.failedSources = nil
	failed := func(source string) {
		v.partial = true
		if a.debug {
			v.failedSources = append(v.failedSources, source)
		}
	}
	if force {
		p := &v.cache.portraits
		p.retry = time.Time{}
		if p.images[h.Key].bitmap == nil {
			delete(p.images, h.Key)
		}
	}
	ctx := v.request.start(u.ctx)
	tr := a.publicTransport
	type apply func(*knowledge.Inputs) bool
	start := func(source string, fetch func() apply) {
		v.busy++
		a.cleanup.Add(1)
		go func() {
			defer a.cleanup.Done()
			accept := fetch()
			a.postWorker(ctx, func() {
				if ctx.Err() != nil || a.quitting || u.panel != "guide" || v.hero.Key != h.Key {
					return
				}
				cur := v.cache.inputs[h.Key]
				if accept == nil || !accept(&cur) {
					failed(source)
				}
				v.cache.inputs[h.Key] = cur
				v.busy--
				if v.busy == 0 {
					v.request.stop()
				}
				u.presentGuide()
			})
		}()
	}
	if force || time.Since(in.StatsAt) >= 15*time.Minute {
		start("OverFast", func() apply {
			stats, err := knowledge.FetchStats(ctx, h, tr)
			if err != nil {
				return nil
			}
			at := time.Now()
			return func(data *knowledge.Inputs) bool { data.Stats, data.StatsAt = stats, at; return true }
		})
	}
	if force || time.Since(in.EntityAt) >= time.Hour {
		start("Wikidata", func() apply {
			entity, err := knowledge.FetchEntity(ctx, h, tr)
			if err != nil {
				return nil
			}
			at := time.Now()
			return func(data *knowledge.Inputs) bool { data.Entity, data.EntityAt = entity, at; return true }
		})
	}
	match := func(data *knowledge.Inputs) bool {
		row, ok := knowledge.WorkshopMatch(h, v.cache.workshop)
		if ok {
			data.Workshop, data.WorkshopAt = row, v.cache.workshopAt
		}
		return ok
	}
	if force || time.Since(v.cache.workshopAt) >= time.Hour {
		start("Workshop.codes", func() apply {
			rows, err := knowledge.FetchWorkshop(ctx, tr)
			if err != nil {
				return nil
			}
			at := time.Now()
			return func(data *knowledge.Inputs) bool { v.cache.workshop, v.cache.workshopAt = rows, at; return match(data) }
		})
	} else {
		if !match(&in) {
			failed("Workshop.codes")
		}
		v.cache.inputs[h.Key] = in
	}
	if v.busy == 0 {
		v.request.stop()
	}
	u.presentGuide()
}

// The current Chinese month is requested only when the reader opens changes.
// Share the patch reader's bounded cache, but keep its navigation independent.
func (u *nativeUI) guideMonth(month string, force bool) {
	u.readGuideMonth(month, force, "")
}

func (u *nativeUI) readGuideMonth(month string, force bool, mode string) {
	v, a := &u.guide, u.a
	if u.panel != "guide" || v.tab != "changes" || patchnotes.URL(patchnotes.CN, month) == "" {
		return
	}
	hist := &v.history
	hist.request.stop()
	p := u.patches.cached(patchnotes.CN, month)
	if force && month == hist.month {
		mode = hist.mode
	}
	*hist = patchView{source: patchnotes.CN, month: month, current: p, mode: mode}
	update := func() {
		v.changes = nil
		if hist.current != nil {
			v.changes = knowledge.Changes(v.hero, hist.current.Page)
		}
		if (hist.current != nil || hist.problem != "") && !slices.Contains(v.modes(), hist.mode) {
			hist.mode = ""
		}
		v.layout = patchLayout{}
		u.redraw()
	}
	u.scrollPanel = 0
	update()
	if !force && p != nil && (month != "" && month < patchNow() || time.Since(p.loaded) < 15*time.Minute) {
		return
	}
	ctx := hist.request.start(u.ctx)
	hist.loading = true
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		data, err := patchnotes.Fetch(ctx, patchnotes.CN, month, a.publicTransport)
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != "guide" {
				return
			}
			hist.request.stop()
			hist.loading = false
			if err != nil {
				hist.problem = "读取失败，请稍后刷新"
				if errors.Is(err, patchnotes.ErrNoNotes) {
					hist.problem = "该月没有补丁记录"
				}
				if hist.current != nil {
					hist.problem = "刷新失败，保留上次结果"
				}
			} else {
				hist.current = &patchMonth{Page: data, source: patchnotes.CN, latest: month == "" || p != nil && p.latest && month == patchNow(), loaded: time.Now()}
				u.patches.remember(hist.current)
			}
			update()
		})
	}()
}

func (v *guideView) modes() []string {
	modes := []string{""}
	for _, change := range v.offlineAdjustments() {
		if !slices.Contains(modes, change.Mode) {
			modes = append(modes, change.Mode)
		}
	}
	for _, change := range v.changes {
		if v.matchesSkill(change) && !slices.Contains(modes, change.Mode) {
			modes = append(modes, change.Mode)
		}
	}
	return modes
}

func (u *nativeUI) openEvidence(link string) {
	v := &u.guide
	if !u.a.debug || u.panel != "guide" || v.tab != "trace" || link == "" || v.hero.Key == "" {
		return
	}
	switch link {
	case knowledge.EntityURL(v.hero.QID), knowledge.StatsURL(v.hero.Key), knowledge.WorkshopURL, knowledge.PortraitIndexURL, v.hero.CNHeroURL():
	case v.cache.portraits.images[v.hero.Key].link:
		if !knowledge.AllowedPortrait(link) {
			return
		}
	default:
		p := v.history.current
		if p == nil || p.URL != link || !patchnotes.AllowedURL(link) {
			return
		}
	}
	if err := windows.ShellExecute(windows.Handle(u.a.hwnd), wide("open"), wide(link), nil, nil, windows.SW_SHOWNORMAL); err != nil {
		u.toast("无法打开来源页面，请检查默认浏览器设置")
	}
}
