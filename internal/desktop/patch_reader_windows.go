// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unsafe"

	"ow-cn-stats-tool/internal/patchnotes"
)

func (u *nativeUI) drawPatches(w, h int) {
	u.hit("windowDrag", "", 0, 0, w, 58, nil)
	u.box(0, 0, w, 58, 0, u.c.chrome)
	u.hairline(0, 57, w, 1, u.c.divider)
	v := &u.patches
	width := min(1240, w-32)
	x := (w - width) / 2
	right := headingRight(w, x+width, 13)
	u.backButton("patchBack", x, 13)
	u.text(x+84, 0, right-x-392, 57, -18, u.c.ink, "补丁说明")
	for i, src := range []patchnotes.Source{patchnotes.CN, patchnotes.Global} {
		style := "plain"
		if v.source == src {
			style = "active"
		}
		u.button("patch-"+string(src), []string{"国服中文", "国际服"}[i], right-306+i*72, 13, 72, 32, style, func() {
			if v.source != src {
				u.loadPatches(src, "", false)
			}
		})
	}
	latest := func() { u.loadPatches(v.source, "", true) }
	if v.loading && v.month == "" {
		latest = nil
	}
	u.button("patchLatest", "最新", right-152, 13, 50, 32, "soft", latest)
	var reload func()
	label := "刷新"
	if v.cache.limited(v) {
		label = "稍候"
	} else if !v.loading && !v.translating {
		reload = u.refreshPatches
		if v.problem != "" {
			label = "重试"
		}
	} else if v.loading {
		label = "刷新中"
	}
	u.button("patchReload", label, right-98, 13, 50, 32, "soft", reload)
	u.button("patchSite", "官网", right-46, 13, 46, 32, "link", func() {
		link := patchnotes.URL(v.source, v.month)
		if v.current != nil {
			link = v.current.URL
		}
		u.openProjectPage(link)
	})
	side := min(224, max(178, width/5))
	u.drawPatchList(x, 72, side, h-86)
	x, w = x+side+12, width-side-12
	u.borderBox(x, 72, w, h-86, 10, u.c.surface, u.c.edge)
	n := v.note()
	if n == nil {
		u.maxScroll, u.scrollPanel = 0, 0
		label := "正在读取官网补丁说明…"
		if !v.loading && v.problem != "" {
			label = v.problem
		}
		u.center(x+12, h/2, w-24, 30, 15, u.c.sub, label)
		if reload != nil {
			u.button("patchRetry", "重新加载", x+w/2-48, h/2+40, 96, 32, "active", reload)
		}
		return
	}
	x, w = x+16, w-32
	y := u.drawPatchFilters(x, 84, w, n)
	u.hairline(x, y, w, 1, u.c.divider)
	u.drawPatchText(x, y+5, w, h-y-27, n)
}

func (u *nativeUI) drawPatchList(x, y, w, h int) {
	v := &u.patches
	m := v.visibleMonth()
	u.borderBox(x, y, w, h, 10, u.c.surface, u.c.edge)
	var prev, next func()
	if m > patchnotes.FirstMonth(v.source) {
		prev = func() { u.movePatchMonth(-1) }
	}
	if m < patchNow() {
		next = func() { u.movePatchMonth(1) }
	}
	u.button("patchPrev", "‹", x+6, y+10, 26, 30, "plain", prev)
	u.button("patchYear", m[:4]+" ▾", x+32, y+10, (w-64)/2+3, 30, "soft", func() { u.pickPatchMonth(true) })
	u.button("patchMonth", strings.TrimLeft(m[5:], "0")+"月 ▾", x+w/2+6, y+10, (w-64)/2-6, 30, "soft", func() { u.pickPatchMonth(false) })
	u.button("patchNext", "›", x+w-32, y+10, 26, 30, "plain", next)
	u.hairline(x+10, y+50, w-20, 1, u.c.divider)
	if v.current == nil {
		return
	}
	count := len(v.current.Notes)
	// Keeping status in the existing sidebar row prevents a failed check
	// from moving the announcement text or changing the scroll range.
	if v.problem != "" && !v.loading {
		u.text(x+12, y+54, w-24, 26, 12, u.c.bad, v.problem)
	} else {
		u.text(x+12, y+54, 54, 26, 12, u.c.muted, fmt.Sprintf("共 %d 条", count))
		status, ink := v.checkStatus(), u.c.muted
		if v.loading {
			status = "检查中…"
		} else if v.notice == "有新公告" {
			ink = u.c.accent
		}
		u.right(x+66, y+54, w-78, 26, 12, ink, status)
	}
	u.hit("patchChecked", "上次成功检查 "+v.current.loaded.Local().Format("2006-01-02 15:04:05"), x+8, y+54, w-16, 26, nil)
	rows := max(1, (h-88)/64)
	if rows < count {
		rows = max(1, (h-126)/64)
	}
	start := v.index / rows * rows
	for i := start; i < min(count, start+rows); i++ {
		note := v.current.Notes[i]
		yy := y + 82 + (i-start)*64
		hot := u.hit("patchVersion-"+strconv.Itoa(i), note.Title, x+8, yy, w-16, 58, func() { u.choosePatch(i) })
		ink := u.c.ink
		if i == v.index {
			u.borderBox(x+8, yy, w-16, 58, 7, u.c.tint, u.c.accentRing)
			ink = u.c.accent
		} else if hot {
			u.box(x+8, yy, w-16, 58, 7, u.c.soft)
		}
		u.monoText(x+18, yy+4, w-35, 25, -15, ink, note.Date)
		if i == 0 && v.current.latest {
			badge, color := "最新", u.c.accent
			if v.problem != "" || v.loading && v.needsUpdate() {
				badge, color = "缓存", u.c.muted
			}
			u.right(x+w-66, yy+5, 46, 23, -11, color, badge)
		}
		u.text(x+18, yy+29, w-36, 23, 12, u.c.sub, patchKind(note))
	}
	if count > rows {
		var up, down func()
		if start > 0 {
			up = func() { u.choosePatch(start - rows) }
		}
		if start+rows < count {
			down = func() { u.choosePatch(start + rows) }
		}
		u.button("patchUp", "上一组", x+8, y+h-37, (w-22)/2, 28, "soft", up)
		u.button("patchDown", "下一组", x+w/2+3, y+h-37, (w-22)/2, 28, "soft", down)
	}
}

func (u *nativeUI) drawPatchFilters(x, y, w int, n *patchnotes.Note) int {
	v := &u.patches
	translate := v.canTranslate()
	controls := 0
	if translate {
		label, action := "译成中文", u.translatePatch
		if v.translated {
			label = "查看原文"
		} else if v.current.translation != nil {
			label = "查看译文"
		}
		if v.translating || v.loading {
			label, action = "读取中…", nil
		}
		u.button("patchTranslate", label, x+w-90, y, 90, 32, "primary", action)
		controls = 102
	}
	title := n.Title
	if title == "" {
		title = n.Date + " · " + patchKind(*n)
	}
	u.text(x, y, w-controls, 32, -18, u.c.ink, title)
	u.hit("patchTitle", title, x, y, w-controls, 32, nil)
	y += 39
	searchW := min(224, w/3)
	u.edit("patchQuery", v.query, "搜索英雄或改动", x+w-searchW, y, searchW, 30, false)
	if v.query != "" {
		u.button("patchClear", "清空", x+w-searchW-48, y, 44, 30, "link", func() { u.setValue("patchQuery", "") })
	}
	modes := patchModes(n)
	available := w - searchW - 12
	if v.query != "" {
		available -= 48
	}
	labels := slices.Clone(modes)
	labels[0] = "全部"
	need := 0
	for _, s := range labels {
		need += max(48, len([]rune(s))*14+20) + 5
	}
	if need > available {
		label := v.mode
		if label == "" {
			label = "全部模式"
		}
		u.button("patchModes", label+"  ▾", x, y, min(142, available), 30, "active", func() {
			seq := u.panelID
			u.popup(labels, func(i int) {
				if seq == u.panelID && v.note() == n && i >= 0 && i < len(modes) {
					v.mode = modes[i]
					u.scrollPanel = 0
					u.redraw()
				}
			})
		})
	} else {
		left := x
		for i, label := range labels {
			style := "plain"
			if v.mode == modes[i] {
				style = "active"
			}
			itemW := max(48, len([]rune(label))*14+20)
			u.button("patchMode-"+modes[i], label, left, y, itemW, 30, style, func() { v.mode = modes[i]; u.scrollPanel = 0; u.redraw() })
			left += itemW + 5
		}
	}
	y += 38
	hint, ink := "", u.c.muted
	switch {
	case v.translating:
		hint = "正在翻译，原文仍可阅读…"
	case v.translated && v.current.translationIssue != "":
		hint, ink = v.current.translationIssue, u.c.bad
		u.button("patchRetryTranslation", "重试", x+w-52, y, 52, 25, "link", func() {
			v.current.translation = nil
			v.translated = false
			u.translatePatch()
		})
		w -= 58
	case v.translated:
		hint = "中文译文仅供参考，数值以官网原文为准。"
	case translate:
		hint = "点击“译成中文”后，未匹配的公开英文段落会交给 MyMemory 翻译。"
	}
	if hint != "" {
		u.text(x, y, w, 26, 12, ink, hint)
		u.hit("patchHint", hint, x, y, w, 26, nil)
		y += 31
	}
	return y + 3
}

// Layout is invalidated by content, filter, font scale and width, not scroll
// or hover. Off-screen paragraphs require no per-frame text measurements.
type patchLayout struct {
	note              *patchnotes.Note
	mode, query       string
	width, dpi, total int
	rows              []patchRow
}
type patchRow struct {
	text, kind, mode  string
	top, height, size int
	first             bool
}

func (u *nativeUI) drawPatchText(x, y, w, h int, n *patchnotes.Note) {
	v := &u.patches
	l := &v.layout
	query := strings.ToLower(strings.TrimSpace(v.query))
	if l.note != n || l.width != w || l.dpi != u.dpi || l.mode != v.mode || l.query != query {
		*l = patchLayout{note: n, width: w, dpi: u.dpi, mode: v.mode, query: query}
		for _, section := range n.Sections {
			if v.mode != "" && section.Mode != v.mode {
				continue
			}
			lines := matchPatchLines(section, query)
			if len(lines) == 0 && query != "" && !strings.Contains(strings.ToLower(section.Title), query) {
				continue
			}
			if section.Title != "" {
				l.add(u, section.Title, "section", section.Mode)
			}
			for _, line := range lines {
				l.add(u, line.Text, line.Kind, "")
			}
		}
		l.total += 12
	}
	u.drawPatchRows(x, y, w, h, l, "这个版本和模式下没有匹配的改动")
}

func (u *nativeUI) drawPatchRows(x, y, w, h int, l *patchLayout, empty string) {
	u.maxScroll = max(0, l.total-h)
	u.scrollPanel = min(u.scrollPanel, u.maxScroll)
	if len(l.rows) == 0 {
		u.center(x, y, w, h, 14, u.c.muted, empty)
		return
	}
	done := u.clip(x, y, w, h)
	for _, row := range l.rows {
		yy := y + row.top - u.scrollPanel
		if yy >= y+h {
			break
		}
		if yy+row.height <= y {
			continue
		}
		pad, ink := 0, u.c.sub
		switch row.kind {
		case "section":
			ink = u.c.ink
			pad = 84
			if row.first {
				u.pill(x, yy+3, 74, 24, 5, u.c.tint, u.c.accentRing, u.c.accent, -12, false, row.mode)
			}
		case "hero":
			ink = u.c.cyan
			if row.first {
				u.hairline(x, yy-3, w-6, 1, u.c.divider)
			}
		case "ability":
			ink = u.c.ink
		case "dev":
			ink = u.c.muted
			pad = 12
			u.box(x+1, yy+1, 2, row.height, 0, u.c.edgeStrong)
		case "bullet":
			pad = 18
			if row.first {
				u.box(x+3, yy+10, 5, 5, 2, u.c.accent)
			}
		}
		u.text(x+pad, yy, w-pad-6, row.height, row.size, ink, row.text)
	}
	done()
	u.scrollbar(x+w+6, y, h, l.total, u.scrollPanel)
}

func (l *patchLayout) add(u *nativeUI, text, kind, mode string) {
	size, lineH, top, pad := 15, 24, 4, 0
	switch kind {
	case "section":
		size, lineH, top, pad = -17, 30, 14, 84
	case "hero":
		size, lineH, top = -17, 29, 14
	case "ability":
		size, top = -15, 9
	case "dev":
		size, top, pad = 14, 8, 12
	case "bullet":
		pad, top = 18, 1
	}
	l.total += top
	for j, line := range u.patchWrap(text, l.width-pad-10, size) {
		l.rows = append(l.rows, patchRow{line, kind, mode, l.total, lineH, size, j == 0})
		l.total += lineH
	}
}

// When matching a hero or ability, show the changes beneath it. For a
// matching detail, keep its headings so that numbers remain attributable.
func matchPatchLines(s patchnotes.Section, q string) []patchnotes.Line {
	matches := func(text string) bool { return strings.Contains(strings.ToLower(text), q) }
	if q == "" || matches(s.Title) {
		return s.Lines
	}
	var out []patchnotes.Line
	hero, ability, printed := -1, -1, -1
	include := func(i int) {
		if i > printed {
			out = append(out, s.Lines[i])
			printed = i
		}
	}
	showHero, showAbility := false, false
	for i, line := range s.Lines {
		match := matches(line.Text)
		switch line.Kind {
		case "hero":
			hero, ability = i, -1
			showHero, showAbility = match, false
		case "ability":
			ability = i
			showAbility = match
		}
		if showHero || showAbility || match {
			include(hero)
			include(ability)
			include(i)
		}
	}
	return out
}

var patchExtent = gdi.NewProc("GetTextExtentExPointW")

// The existing label helper deliberately draws single lines. Measure using
// the same UI font, break at word boundaries, and never split a UTF-16 pair.
func (u *nativeUI) patchWrap(text string, w, size int) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\x00", ""))
	if text == "" {
		return nil
	}
	old := first(selectObject.Call(u.dc, u.font(size)))
	defer selectObject.Call(u.dc, old)
	chars := utf16.Encode([]rune(text))
	var lines []string
	for len(chars) > 0 {
		var count int32
		var extent point
		ok := first(patchExtent.Call(u.dc, uintptr(unsafe.Pointer(&chars[0])), uintptr(min(len(chars), 4096)), uintptr(u.px(max(1, w))), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&extent))))
		k := int(count)
		if ok == 0 || k < 1 {
			k = min(len(chars), max(1, w/18))
		}
		if k < len(chars) {
			if chars[k] >= 0xdc00 && chars[k] <= 0xdfff {
				k--
			}
			if k == 0 {
				k = 2
			}
			if k < len(chars) && chars[k] < 128 && chars[k] != ' ' {
				for j := k - 1; j > k/2; j-- {
					if chars[j] == ' ' || chars[j] >= 0x3000 && chars[j] < 0xd800 {
						k = j + 1
						break
					}
				}
			}
		}
		if s := strings.TrimSpace(string(utf16.Decode(chars[:k]))); s != "" {
			lines = append(lines, s)
		}
		chars = chars[k:]
	}
	return lines
}
