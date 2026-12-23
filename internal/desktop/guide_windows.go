// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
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
	portraits     guidePortraits
	inputs        map[string]guideInput
	workshop      []knowledge.WorkshopHero
	workshopAt    time.Time
	workshopRetry time.Time
	workshopReq   reportRequest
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
	busy, total   int
	partial       bool
	failedSources []string // debug only; no transport errors
	profile       knowledge.Profile
	trace         []knowledge.Evidence
	history       patchView
	changes       []knowledge.Change
	layout        patchLayout
}

func (v *guideView) close() {
	v.cache.workshopReq.stop()
	v.cache.portraits.stop()
	v.leaveHero()
}

func (v *guideView) leaveHero() {
	v.cache.portraits.changeView()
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
		v.leaveHero()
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
	v.cache.portraits.changeView()
	u.scrollPanel = 0
	u.destroyEdits()
	u.loadGuide(false)
	u.armPublicRefresh()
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
	if tab == "changes" {
		if v.history.source == "" {
			u.guideMonth("", false)
		} else {
			u.updateGuideMonth(false)
		}
	} else if tab != "trace" {
		u.loadGuide(false)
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
	in := v.cache.inputs[v.hero.Key]
	v.partial, v.failedSources = false, nil
	for part, retry := range in.retryAt {
		if !retry.IsZero() {
			v.partial = true
			if u.a.debug {
				v.failedSources = append(v.failedSources, guideProviders[part])
			}
		}
	}
	v.profile, v.trace = knowledge.Present(v.hero, in.Inputs, id, u.a.debug, simplified)
	if v.tab != "changes" && v.tab != "book" {
		v.layout = patchLayout{}
	}
	u.redraw()
}

// The current Chinese month is requested only when the reader opens changes.
// Share the patch reader's bounded cache, but keep its navigation independent.
func (u *nativeUI) guideMonth(month string, force bool) {
	u.readGuideMonth(month, force, "")
}

func (u *nativeUI) readGuideMonth(month string, force bool, mode string) {
	v := &u.guide
	if u.panel != "guide" || v.tab != "changes" || patchnotes.URL(patchnotes.CN, month) == "" {
		return
	}
	hist := &v.history
	same := hist.source == patchnotes.CN && hist.month == month
	if !same {
		hist.request.stop()
		*hist = patchView{source: patchnotes.CN, month: month, current: u.patches.cached(patchnotes.CN, month)}
	}
	if !same || !force {
		hist.mode = mode
		u.scrollPanel = 0
		v.updateChanges()
		u.redraw()
	}
	u.updateGuideMonth(force)
}

func (u *nativeUI) updateGuideMonth(force bool) {
	v := &u.guide
	u.fetchPatchPage(&v.history, force, func(next *patchMonth) {
		if next != nil {
			v.history.current = next
		}
		v.updateChanges()
	})
}

func (v *guideView) updateChanges() {
	hist := &v.history
	v.changes = nil
	if hist.current != nil {
		v.changes = knowledge.Changes(v.hero, hist.current.Page)
	}
	if (hist.current != nil || hist.problem != "") && !slices.Contains(v.modes(), hist.mode) {
		hist.mode = ""
	}
	if v.tab == "changes" || v.tab == "trace" {
		v.layout = patchLayout{}
	}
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
