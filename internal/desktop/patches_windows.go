// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"ow-cn-stats-tool/internal/patchnotes"
)

// Only pages loaded via the publisher's latest entry point can offer
// translation. A month's first post is not necessarily the latest patch.
type patchMonth struct {
	patchnotes.Page
	source           patchnotes.Source
	latest           bool
	loaded           time.Time
	translation      *patchnotes.Note
	translationIssue string
}

type patchFailure struct {
	source  patchnotes.Source
	month   string
	retry   time.Time
	problem string
	limited bool
}

// Keep failures separate from successful pages so an offline read never
// evicts usable material, extends its age, or silently removes its warning.
type patchCache struct {
	pages    []*patchMonth
	failures []patchFailure
}

const patchCacheLimit = 8

func (c *patchCache) failure(src patchnotes.Source, month string) *patchFailure {
	for i := range c.failures {
		f := &c.failures[i]
		if f.source == src && (f.month == month || f.limited && time.Now().Before(f.retry)) {
			return f
		}
	}
	return nil
}

func (c *patchCache) limited(v *patchView) bool {
	f := c.failure(v.source, v.month)
	return f != nil && f.limited && time.Now().Before(f.retry)
}

func (c *patchCache) failed(src patchnotes.Source, month string, err error) {
	f := patchFailure{source: src, month: month, problem: "补丁读取失败，请重试", retry: time.Now().Add(publicRetryDelay)}
	switch {
	case errors.Is(err, patchnotes.ErrNoNotes):
		f.problem = "该月没有补丁记录"
		f.retry = time.Now().Add(publicRefreshInterval)
	case errors.Is(err, patchnotes.ErrRateLimited):
		f.limited, f.problem = true, "请求频繁，请稍后重试"
	}
	c.failures = slices.DeleteFunc(c.failures, func(old patchFailure) bool {
		return old.source == src && (old.month == month || f.limited)
	})
	if len(c.failures) == patchCacheLimit {
		c.failures = c.failures[1:]
	}
	c.failures = append(c.failures, f)
}

type patchView struct {
	cache                            patchCache
	current                          *patchMonth
	source                           patchnotes.Source
	month                            string
	index                            int
	mode, query, problem             string
	request                          reportRequest
	loading, translating, translated bool
	keepSelection                    bool
	notice                           string
	layout                           patchLayout
}

func (v *patchView) original() *patchnotes.Note {
	if v.current == nil || v.index < 0 || v.index >= len(v.current.Notes) {
		return nil
	}
	return &v.current.Notes[v.index]
}

func (v *patchView) checkStatus() string {
	if v.notice != "" {
		return v.notice
	}
	if v.current == nil {
		return ""
	}
	stamp := checkedTime(v.current.loaded)
	if len(stamp) > len("15:04") {
		return "检查 " + stamp
	}
	return "上次检查 " + stamp
}

func (v *patchView) note() *patchnotes.Note {
	if v.translated && v.current != nil && v.index == 0 && v.current.translation != nil {
		return v.current.translation
	}
	return v.original()
}

func (v *patchView) canTranslate() bool {
	return v.current != nil && v.current.latest && v.index == 0 && v.original() != nil && !patchnotes.IsChinese(*v.original())
}

func (v *patchView) cached(src patchnotes.Source, month string) *patchMonth {
	var latest *patchMonth
	for _, page := range v.cache.pages {
		if page.source != src {
			continue
		}
		if month == page.Month {
			return page
		}
		// A known current month can remain visible during a latest lookup.
		// Only a successful lookup may give it the "latest" designation.
		if month == "" && (page.latest || page.Month == patchNow()) && (latest == nil || page.Month > latest.Month) {
			latest = page
		}
	}
	return latest
}

func (v *patchView) remember(p *patchMonth) {
	v.cache.failures = slices.DeleteFunc(v.cache.failures, func(f patchFailure) bool {
		return f.source == p.source && (f.month == p.Month || p.latest && f.month == "" || f.limited)
	})
	v.cache.pages = slices.DeleteFunc(v.cache.pages, func(old *patchMonth) bool {
		if old.source != p.source {
			return false
		}
		if old.Month == p.Month {
			if reflect.DeepEqual(p.Notes[0], old.Notes[0]) {
				p.translation, p.translationIssue = old.translation, old.translationIssue
			}
			return true
		}
		if p.latest {
			old.latest = false
		}
		return false
	})
	if len(v.cache.pages) >= patchCacheLimit {
		v.cache.pages = v.cache.pages[1:]
	}
	v.cache.pages = append(v.cache.pages, p)
}

func (u *nativeUI) openPatches() {
	u.openPanel("patches")
	u.loadPatches(patchnotes.CN, "", false)
	u.armPublicRefresh()
}

func (u *nativeUI) choosePatch(i int) {
	v := &u.patches
	if v.current == nil || i < 0 || i >= len(v.current.Notes) {
		return
	}
	// A translation belongs to a single announcement, but a pending
	// month read is still useful when the selection changes within it.
	if v.translating {
		v.request.stop()
		v.translating = false
	}
	v.keepSelection = true
	v.index, v.mode = i, ""
	v.translated = v.canTranslate() && v.current.translation != nil
	u.scrollPanel = 0
	u.redraw()
}

func (u *nativeUI) loadPatches(src patchnotes.Source, month string, force bool) {
	if u.panel != "patches" || patchnotes.URL(src, month) == "" {
		return
	}
	v := &u.patches
	if v.loading && v.source == src && v.month == month {
		return
	}
	v.request.stop()
	v.source, v.month = src, month
	v.current = v.cached(src, month)
	v.index, v.mode, v.problem, v.notice = 0, "", "", ""
	v.loading, v.translating, v.keepSelection = false, false, false
	v.translated = v.canTranslate() && v.current.translation != nil
	v.layout = patchLayout{}
	u.scrollPanel = 0
	u.updatePatchReader(force)
	u.redraw()
}

func (u *nativeUI) refreshPatches() {
	u.patches.keepSelection = true
	u.updatePatchReader(true)
}

// Same-day releases sometimes share a heading. Prefer the complete text
// and accept corrections by heading only when it identifies a single post.
func patchEdition(notes []patchnotes.Note, selected *patchnotes.Note) int {
	match, count := -1, 0
	for i := range notes {
		n := &notes[i]
		if n.Date != selected.Date || n.Title != selected.Title {
			continue
		}
		if reflect.DeepEqual(n, selected) {
			return i
		}
		match, count = i, count+1
	}
	if count == 1 {
		return match
	}
	return -1
}

func (u *nativeUI) updatePatchReader(force bool) {
	v := &u.patches
	if u.panel != "patches" {
		return
	}
	u.fetchPatchPage(v, force, func(next *patchMonth) {
		if next == nil {
			return
		}
		// Resolve at completion: the reader may have selected another note
		// during the request. A date alone cannot identify same-day releases.
		selected := v.original()
		v.current = next
		if selected != nil && v.keepSelection {
			if i := patchEdition(next.Notes, selected); i >= 0 {
				v.index = i
				v.translated = v.translated && next.translation != nil && v.canTranslate()
				if !slices.Contains(patchModes(v.original()), v.mode) {
					v.mode = ""
					u.scrollPanel = 0
				}
				return
			}
		}
		u.choosePatch(0)
	})
}

const publicRefreshInterval = 15 * time.Minute

// A numbered historical month is stable for this session. The two readers
// must recheck both "latest" and a manually selected current month.
func (v *patchView) needsUpdate() bool {
	if v.current == nil || v.month == "" && !v.current.latest {
		return true
	}
	month := patchNow()
	if v.month != "" && v.month < month {
		return false
	}
	// At a month boundary, resolve "latest" again even if the old page
	// was read only a few minutes ago.
	loaded := v.current.loaded.In(patchZone)
	return time.Since(loaded) >= publicRefreshInterval || loaded.Format("2006-01") != month
}

func (v *patchView) patchError(f *patchFailure) {
	v.problem = f.problem
	if v.current != nil && !f.limited {
		v.problem = "更新失败，保留上次内容"
	}
}

// The patch page and the encyclopedia share successful month data. Reading
// positions, filters and request lifetimes remain local to the active view.
func (u *nativeUI) fetchPatchPage(v *patchView, force bool, apply func(*patchMonth)) {
	src, month := v.source, v.month
	if v.loading || v.translating || patchnotes.URL(src, month) == "" {
		return
	}
	cache := &u.patches.cache
	if f := cache.failure(src, month); f != nil {
		if time.Now().Before(f.retry) && (!force || f.limited) {
			if v.problem == "" {
				v.patchError(f)
				apply(nil)
				u.redraw()
			}
			return
		}
	} else if !force && v.problem == "" && !v.needsUpdate() {
		return
	}
	panel, old := u.panel, v.current
	ctx := v.request.start(u.ctx)
	v.loading, v.notice = true, ""
	u.redraw()
	a := u.a
	var previous *patchnotes.Page
	if old != nil {
		previous = &old.Page
	}
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		data, err := patchnotes.Refresh(ctx, src, month, previous, a.publicTransport)
		at := time.Now()
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != panel || v.source != src || v.month != month {
				return
			}
			v.request.stop()
			v.loading = false
			if err != nil || (month == "" && old != nil && data.Month < old.Month) {
				cache.failed(src, month, err)
				v.patchError(cache.failure(src, month))
				apply(nil)
			} else {
				next := &patchMonth{Page: data, source: src, latest: month == "" || (old != nil && old.latest && month == patchNow()), loaded: at}
				v.problem = ""
				if old != nil {
					switch {
					case reflect.DeepEqual(old.Notes, next.Notes):
						next.Notes = old.Notes // preserve the existing text layout
						v.notice = "没有新改动"
					case next.Notes[0].Date > old.Notes[0].Date || patchEdition(next.Notes, &old.Notes[0]) > 0:
						v.notice = "有新公告"
					default:
						v.notice = "内容已更新"
					}
				}
				u.patches.remember(next)
				apply(next)
			}
			u.redraw()
		})
	}()
}

func (u *nativeUI) translatePatch() {
	v := &u.patches
	if u.panel != "patches" || v.loading || v.translating || !v.canTranslate() {
		return
	}
	p := v.current
	if p.translation != nil {
		v.translated = !v.translated
		u.scrollPanel = 0
		u.redraw()
		return
	}
	n := *v.original()
	ctx := v.request.start(u.ctx)
	v.translating = true
	u.redraw()
	a := u.a
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		note, err := patchnotes.Translate(ctx, n, a.publicTransport)
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != "patches" || v.current != p || v.index != 0 {
				return
			}
			v.request.stop()
			v.translating = false
			p.translation = &note
			p.translationIssue = ""
			if err != nil {
				p.translationIssue = err.Error()
			}
			v.translated = true
			u.scrollPanel = 0
			u.redraw()
		})
	}()
}

func (v *patchView) visibleMonth() string {
	if v.current != nil {
		return v.current.Month
	}
	if v.month != "" {
		return v.month
	}
	return patchNow()
}

var patchZone = time.FixedZone("CST", 8*3600)

func patchNow() string { return time.Now().In(patchZone).Format("2006-01") }

func (u *nativeUI) movePatchMonth(delta int) {
	v := &u.patches
	d, err := time.Parse("2006-01", v.visibleMonth())
	if err != nil {
		return
	}
	m := d.AddDate(0, delta, 0).Format("2006-01")
	if m >= patchnotes.FirstMonth(v.source) && m <= patchNow() {
		u.loadPatches(v.source, m, false)
	}
}

func (u *nativeUI) pickPatchMonth(year bool) {
	v := &u.patches
	src := v.source
	u.pickMonth(src, v.visibleMonth(), year, func(month string) { u.loadPatches(src, month, false) })
}

func (u *nativeUI) pickMonth(src patchnotes.Source, selected string, year bool, choose func(string)) {
	id := u.panelID
	start, end := patchnotes.FirstMonth(src), patchNow()
	var months, labels []string
	if year {
		for y := end[:4]; y >= start[:4]; {
			months = append(months, max(start, min(end, y+selected[4:])))
			labels = append(labels, y+" 年")
			d, _ := time.Parse("2006", y)
			y = d.AddDate(-1, 0, 0).Format("2006")
		}
	} else {
		for i := 12; i > 0; i-- {
			m := fmt.Sprintf("%s-%02d", selected[:4], i)
			if m >= start && m <= end {
				months = append(months, m)
				labels = append(labels, fmt.Sprintf("%d 月", i))
			}
		}
	}
	u.popup(labels, func(i int) {
		if id == u.panelID && i >= 0 && i < len(months) {
			choose(months[i])
		}
	})
}

func patchKind(n patchnotes.Note) string {
	s := strings.ToLower(n.Title)
	switch {
	case strings.Contains(s, "technical test") || strings.Contains(s, "技术测试"):
		return "技术测试"
	case strings.Contains(s, "hotfix") || strings.Contains(s, "热修"):
		return "在线修正"
	case strings.Contains(s, "试玩") || strings.Contains(s, "trial"):
		return "英雄试玩"
	}
	if len(n.Sections) > 0 {
		first := n.Sections[0].Title
		if label, ok := patchnotes.LocalChinese(first); ok {
			return label
		}
		if first != "" {
			return first
		}
	}
	return "正式服更新"
}

func patchModes(n *patchnotes.Note) []string {
	modes := []string{""}
	for _, sec := range n.Sections {
		if sec.Mode != "" && !slices.Contains(modes, sec.Mode) {
			modes = append(modes, sec.Mode)
		}
	}
	return modes
}
