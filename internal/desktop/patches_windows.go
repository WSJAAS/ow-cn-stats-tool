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

type patchView struct {
	cache                            []*patchMonth
	current                          *patchMonth
	source                           patchnotes.Source
	month                            string
	index                            int
	mode, query, problem             string
	request                          reportRequest
	loading, translating, translated bool
	layout                           patchLayout
}

func (v *patchView) original() *patchnotes.Note {
	if v.current == nil || v.index < 0 || v.index >= len(v.current.Notes) {
		return nil
	}
	return &v.current.Notes[v.index]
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
	for _, page := range v.cache {
		if page.source == src && (month == "" && page.latest || month == page.Month) {
			return page
		}
	}
	return nil
}

func (v *patchView) remember(p *patchMonth) {
	v.cache = slices.DeleteFunc(v.cache, func(old *patchMonth) bool {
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
	if len(v.cache) >= 8 {
		v.cache = v.cache[1:]
	}
	v.cache = append(v.cache, p)
}

func (u *nativeUI) openPatches() {
	u.openPanel("patches")
	u.loadPatches(patchnotes.CN, "", false)
}

func (u *nativeUI) choosePatch(i int) {
	v := &u.patches
	if v.current == nil || i < 0 || i >= len(v.current.Notes) {
		return
	}
	// A selection made while viewing a cached page takes precedence over
	// the in-flight refresh, even when another patch has the same date.
	if v.loading || v.translating {
		v.request.stop()
		v.loading, v.translating = false, false
	}
	v.index, v.mode = i, ""
	v.translated = v.canTranslate() && v.current.translation != nil
	u.scrollPanel = 0
	u.redraw()
}

func (u *nativeUI) loadPatches(src patchnotes.Source, month string, force bool) {
	u.requestPatches(src, month, force, nil)
}

func (u *nativeUI) refreshPatches() {
	v := &u.patches
	// Refresh keeps the selected announcement; Latest explicitly returns
	// to the head of the feed. A technical test can share a retail date.
	u.requestPatches(v.source, v.month, true, v.original())
}

func (u *nativeUI) requestPatches(src patchnotes.Source, month string, force bool, keep *patchnotes.Note) {
	if u.panel != "patches" || patchnotes.URL(src, month) == "" {
		return
	}
	v := &u.patches
	v.request.stop()
	p := v.cached(src, month)
	v.source, v.month, v.current = src, month, p
	v.loading, v.problem, v.translating = false, "", false
	if keep == nil || p == nil {
		v.index, v.mode = 0, ""
		v.translated = p != nil && p.translation != nil && v.canTranslate()
		v.layout = patchLayout{}
		u.scrollPanel = 0
	}
	u.redraw()
	if !force && p != nil && (month != "" || time.Since(p.loaded) < 15*time.Minute) {
		return
	}
	ctx := v.request.start(u.ctx)
	v.loading = true
	a := u.a
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		data, err := patchnotes.Fetch(ctx, src, month, a.publicTransport)
		a.postWorker(ctx, func() {
			if ctx.Err() != nil || a.quitting || u.panel != "patches" {
				return
			}
			v.request.stop()
			v.loading = false
			if err != nil {
				v.problem = "补丁加载失败，请稍后重试"
				if errors.Is(err, patchnotes.ErrNoNotes) {
					v.problem = "官网没有这个月的补丁记录"
				}
				if v.current != nil {
					v.problem = "刷新失败，正在显示上次读取的版本"
				}
				u.redraw()
				return
			}
			next := &patchMonth{Page: data, source: src, latest: month == "" || (p != nil && p.latest && month == patchNow()), loaded: time.Now()}
			v.remember(next)
			v.current = next
			if keep != nil {
				for i := range next.Notes {
					n := &next.Notes[i]
					if n.Date == keep.Date && n.Title == keep.Title {
						v.index = i
						v.translated = v.translated && next.translation != nil && v.canTranslate()
						if !slices.Contains(patchModes(n), v.mode) {
							v.mode = ""
						}
						u.redraw()
						return
					}
				}
			}
			u.choosePatch(0)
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

func patchNow() string {
	return time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01")
}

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
