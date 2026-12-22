// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Missing statistics propagate through sums and ratios. Zero is a real value.
func statNumber(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%")), 64)
	if err != nil || math.IsInf(n, 0) {
		return math.NaN()
	}
	return n
}

func statInt(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "—"
	}
	s := strconv.FormatFloat(math.Floor(n+0.5), 'f', 0, 64)
	start := 0
	if s[0] == '-' {
		start++
	}
	for i := len(s) - 3; i > start; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func fmtInt(s string) string { return statInt(statNumber(s)) }

// JS toFixed rounds exact decimal ties away from zero. For a binary float,
// a tie after d decimal places is also a half-integer when scaled by 2^d.
func fixedStat(n float64, digits int) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "—"
	}
	if math.Abs(math.Remainder(math.Ldexp(n, digits), 1)) == 0.5 {
		n = math.Nextafter(n, math.Copysign(math.Inf(1), n))
	}
	return strconv.FormatFloat(n, 'f', digits, 64)
}

func fmtPct(s string) string {
	v := fixedStat(statNumber(s), 1)
	if v == "—" {
		return v
	}
	return strings.TrimSuffix(v, ".0") + "%"
}

func matchDate(s string) string {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n < 1e11 {
			n *= 1000
		}
		if math.Abs(n) <= 8.64e15 {
			return time.UnixMilli(int64(n)).Format("01/02 15:04")
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Local().Format("01/02 15:04")
		}
	}
	return "—"
}

func matchDuration(s string) string {
	n := statNumber(s)
	if math.IsNaN(n) || n < 0 || n >= math.MaxInt64 {
		return ""
	}
	sec := int64(math.Round(n))
	return fmt.Sprintf("%d′%02d″", sec/60, sec%60)
}

func matchScore(m dashen.Match) string {
	if m.Home == "" || m.Away == "" {
		return "—"
	}
	return m.Home + " : " + m.Away
}

func kdaText(s dashen.Stats) string {
	return dash(s.Kill) + " / " + dash(s.Assist) + " / " + dash(s.Death)
}

func kdaRatio(s dashen.Stats) float64 {
	return (statNumber(s.Kill) + statNumber(s.Assist)) / math.Max(statNumber(s.Death), 1)
}

type matchSummary struct {
	wins, losses, draws, streak int
	streakType, winRate, kda    string
	heroes                      []string
	counts                      map[string]int
}

var compareNames = kernel.NewProc("CompareStringEx")

func summarize(rows []dashen.Match) matchSummary {
	sum := matchSummary{winRate: "—", kda: "—", counts: make(map[string]int)}
	var kills, assists, deaths float64
	complete := false
	for i, m := range rows {
		switch m.Result {
		case "胜":
			sum.wins++
		case "负":
			sum.losses++
		case "平":
			sum.draws++
		}
		if i == 0 && (m.Result == "胜" || m.Result == "负") {
			sum.streakType = m.Result
		}
		if i == sum.streak && sum.streakType != "" && m.Result == sum.streakType {
			sum.streak++
		}
		k, a, d := statNumber(m.Kill), statNumber(m.Assist), statNumber(m.Death)
		if !math.IsNaN(k + a + d) {
			kills += k
			assists += a
			deaths += d
			complete = true
		}
		if m.Hero != "" {
			if sum.counts[m.Hero] == 0 {
				sum.heroes = append(sum.heroes, m.Hero)
			}
			sum.counts[m.Hero]++
		}
	}
	if played := sum.wins + sum.losses + sum.draws; played > 0 {
		sum.winRate = statInt(100*float64(sum.wins)/float64(played)) + "%"
	}
	if complete {
		sum.kda = fixedStat((kills+assists)/math.Max(1, deaths), 2)
	}
	slices.SortFunc(sum.heroes, func(a, b string) int {
		if n := cmp.Compare(sum.counts[b], sum.counts[a]); n != 0 {
			return n
		}
		// The previous hero picker used localeCompare(..., "zh-CN").
		if order := first(compareNames.Call(uintptr(unsafe.Pointer(wide("zh-CN"))), 0, uintptr(unsafe.Pointer(wide(a))), ^uintptr(0), uintptr(unsafe.Pointer(wide(b))), ^uintptr(0), 0, 0, 0)); order != 0 {
			return int(order) - 2
		}
		return strings.Compare(a, b)
	})
	return sum
}

func matchIndices(rows []reportRow, result, hero string) []int {
	out := make([]int, 0, len(rows))
	for i, m := range rows {
		if (result == "" || m.Result == result) && (hero == "" || m.Hero == hero) {
			out = append(out, i)
		}
	}
	return out
}

var scoreColumns = []struct {
	key, label string
	value      func(dashen.Stats) float64
}{
	{"kda", "击 / 助 / 死", kdaRatio},
	{"finalHit", "最后一击", func(s dashen.Stats) float64 { return statNumber(s.FinalHit) }},
	{"damage", "伤害", func(s dashen.Stats) float64 { return statNumber(s.Damage) }},
	{"heal", "治疗", func(s dashen.Stats) float64 { return statNumber(s.Heal) }},
	{"resist", "抵挡", func(s dashen.Stats) float64 { return statNumber(s.Resist) }},
	{"taken", "承伤", func(s dashen.Stats) float64 { return statNumber(s.Taken) }},
	{"received", "受疗", func(s dashen.Stats) float64 { return statNumber(s.Received) }},
}

func scoreOrder(team []dashen.Participant, key string, ascending bool) []dashen.Participant {
	for _, col := range scoreColumns {
		if col.key != key {
			continue
		}
		ordered := slices.Clone(team)
		slices.SortStableFunc(ordered, func(a, b dashen.Participant) int {
			x, y := col.value(a.Stats), col.value(b.Stats)
			if math.IsNaN(x) || math.IsNaN(y) {
				// Missing values sort last in both directions.
				if math.IsNaN(x) == math.IsNaN(y) {
					return 0
				}
				if math.IsNaN(x) {
					return 1
				}
				return -1
			}
			if ascending {
				return cmp.Compare(x, y)
			}
			return cmp.Compare(y, x)
		})
		return ordered
	}
	return team
}

func (u *nativeUI) sortBy(key string) {
	switch {
	case u.sortKey != key:
		u.sortKey, u.ascending = key, false
	case !u.ascending:
		u.ascending = true
	default:
		u.sortKey, u.ascending = "", false
	}
}

type scoreSide struct {
	key, title string
	team       []dashen.Participant
	bans       []string
	totals     map[string]float64
}

type scoreAnalysis struct {
	sides           [2]scoreSide
	peak, record    map[string]float64
	party           []string
	partySide       string
	hoverGroup      int
	partialParty    bool
	hasParty, hasMe bool
}

func analyzeScore(d *dashen.Detail, subject string) scoreAnalysis {
	a := scoreAnalysis{
		sides: [2]scoreSide{
			{key: "team", title: "查看方", team: d.Team, bans: d.Bans},
			{key: "enemy", title: "对方", team: d.Enemy, bans: d.EnemyBans},
		},
		peak: make(map[string]float64), record: make(map[string]float64),
	}
	count := len(d.Team) + len(d.Enemy)
	ties := make(map[string]int)
	missing := make(map[string]bool)
	for i := range a.sides {
		side := &a.sides[i]
		side.totals = make(map[string]float64)
		for _, p := range side.team {
			if p.IsMe {
				a.party, a.partySide, a.hasMe, side.title = p.PartyWith, side.key, true, "我方"
			} else if !a.hasMe && subject != "" && p.ID == subject {
				a.party, a.partySide = p.PartyWith, side.key
			}
			a.hasParty = a.hasParty || p.PartyGroup > 0
			a.partialParty = a.partialParty || p.PartyPartial
			side.totals["kill"] += statNumber(p.Kill)
			side.totals["assist"] += statNumber(p.Assist)
			side.totals["death"] += statNumber(p.Death)
			for _, col := range scoreColumns[1:] {
				v := col.value(p.Stats)
				key := col.key
				side.totals[key] += v
				switch {
				case math.IsNaN(v):
					missing[key] = true
				case v > a.peak[key]:
					a.peak[key] = v
					ties[key] = 1
				case v == a.peak[key]:
					ties[key]++
				}
			}
		}
	}
	for k, n := range a.peak {
		if count > 1 && !missing[k] && ties[k] == 1 {
			a.record[k] = n
		}
	}
	return a
}

func (s scoreSide) total(k string) float64 {
	if len(s.team) == 0 {
		return math.NaN()
	}
	return s.totals[k]
}

func scoreShare(a, b float64) (int, bool) {
	if math.IsNaN(a+b) || a+b <= 0 {
		return 0, false
	}
	return int(math.Round(a / (a + b) * 100)), true
}

func scoreTip(p dashen.Participant, team []dashen.Participant) string {
	names := reportPartyNames(p, team)
	if len(names) > 0 {
		return p.Name + "\n开黑队友 " + strings.Join(names, "、")
	}
	return p.Name
}

// The row and header share column boundaries, even while match details load.
func matchColumns(w int) [7]int {
	extra := max(0, w-552)
	hero, kda, hits, n := 72+extra/7, 96+extra/7, 60+extra/10, 56+extra/10
	return [7]int{w - hero - kda - hits - 3*n, hero, kda, hits, n, n, n}
}

// Results share one tactical semantic palette in live, mini and archived views.
func (u *nativeUI) outcome(result string) (bg, ink colorRef) {
	switch result {
	case "胜":
		return u.c.goodBg, u.c.good
	case "负":
		return u.c.badBg, u.c.bad
	case "平":
		return u.c.drawBg, u.c.draw
	}
	return u.c.surface, u.c.muted
}

func (u *nativeUI) outcomeEdge(result string) colorRef {
	switch result {
	case "胜":
		return u.c.goodEdge
	case "负":
		return u.c.badEdge
	case "平":
		return u.c.drawEdge
	}
	return u.c.edge
}

func (u *nativeUI) outcomeRow(x, y, w, h int, result string, hot bool) colorRef {
	bg, ink := u.outcome(result)
	edge := u.outcomeEdge(result)
	if hot {
		bg = mixMiniColor(bg, ink, 0.14)
	}
	if u.useD2D() {
		rh := float32(h - 3)
		if result == "胜" || result == "负" || result == "平" {
			endCol := u.c.surface
			if hot {
				endCol = mixMiniColor(u.c.surface, ink, 0.08)
			}
			u.d2d.fillRoundRectLinear(float32(x), float32(y), float32(w), rh, 7, true, []d2dGradientStop{
				{0.0, d2dColor(bg, 1)},
				{0.68, d2dColor(endCol, 0.96)},
				{1.0, d2dColor(endCol, 1)},
			})
			borderA := float32(0.85)
			if hot {
				borderA = 1.0
				edge = ink
			}
			u.d2d.strokeRoundRect(float32(x), float32(y), float32(w), rh, 7, 1.0, edge, borderA)
			// Left 3px rounded semantic glow bar.
			u.d2d.fillRoundRect(float32(x)+1, float32(y)+5, 3, max(4, rh-10), 1.5, ink, 0.95)
		} else {
			fill := u.c.surface
			if hot {
				fill = u.c.soft
			}
			u.d2d.fillRoundRect(float32(x), float32(y), float32(w), rh, 7, fill, 1)
			u.d2d.strokeRoundRect(float32(x), float32(y), float32(w), rh, 7, 1.0, u.c.edge, 0.8)
		}
		return bg
	}
	u.box(x, y, w, h-1, 5, bg)
	return bg
}

func (u *nativeUI) drawMatches(x, y, w int) int {
	const rowH = 49
	indices := matchIndices(u.rows, u.result, u.hero)
	top, body, footer := 44, 68, 8
	if len(u.rows) > 0 {
		top += 36
	}
	if len(indices) > 0 {
		body = 30 + len(indices)*rowH
	}
	paging := !u.previewing && (len(u.rows) > 0 || u.page > 1)
	if paging {
		footer = 46
	}
	u.matchOffset = max(0, y+u.scroll-u.area.y)
	// Only the rows scroll behind the pinned filters and column labels. Use
	// the same clipping rectangle for drawing and pointer targets.
	head := max(y, u.area.y)
	u.card(x, head, w, y+top+body+footer-head, 10, false)
	u.box(x+14, head+15, 3, 14, 2, u.c.cyan)
	title := "近期对局"
	if u.scroll >= 58 && u.profile != nil {
		title = u.profile.Player.Name
	}
	if head > y && !u.previewing {
		u.button("seasonPinned", dashen.SeasonLabel(u.season())+"  ▾", x+23, head+8, 94, 28, "active", u.openSeasons)
		u.text(x+127, head, w-535, 44, -14, u.c.ink, title)
	} else {
		u.text(x+23, head, w-430, 44, -15, u.c.ink, title)
	}
	status := ""
	if u.previewing {
		status = "本机记录"
		if u.profileBusy || u.listBusy {
			status += " · 更新中"
		}
	} else if u.listBusy {
		status = fmt.Sprintf("读取%s%s第 %d 页…", dashen.SeasonLabel(u.targetSeason()), modeLabel(u.targetMode()), u.targetList().page)
	} else if u.result != "" || u.hero != "" {
		status = fmt.Sprintf("已筛选 %d / %d 场", len(indices), len(u.rows))
		u.button("clearMatchFilter", "清除筛选", x+w-228, head+8, 82, 28, "link", func() { u.result, u.hero = "", ""; u.scroll = min(u.scroll, u.matchOffset); u.redraw() })
	} else if paging {
		status = fmt.Sprintf("第 %d 页", u.page)
		if u.end {
			status += " · 已到底"
		}
	}
	gap := 144
	if !u.listBusy && (u.result != "" || u.hero != "") {
		gap = 232
	}
	u.right(x+w-gap-184, head, 184, 44, 12, u.c.muted, status)
	// Tactical segmented mode selector.
	u.borderBox(x+w-138, head+7, 124, 30, 7, u.c.inputBg, u.c.edge)
	for i, mode := range []string{"sport", "leisure"} {
		style := "plain"
		if mode == u.targetMode() {
			style = "primary"
		}
		u.button("mode-"+mode, modeLabel(mode), x+w-136+i*60, head+9, 60, 26, style, func() {
			if u.profile != nil && u.targetMode() != mode {
				u.loadMatches(mode, 1, false)
			}
		})
	}
	if len(u.rows) > 0 {
		u.drawMatchSummary(x+12, head+42, w-24)
	}
	if len(indices) > 0 {
		cols := matchColumns(w - 40)
		u.borderBox(x+8, head+top, w-16, 28, 6, u.c.soft, u.c.divider)
		left := x + 16
		for i, label := range []string{"位置 / 地图", "英雄 / 比分", "击杀 / 助攻 / 死亡", "最后一击", "伤害", "治疗", "抵挡"} {
			if i == 2 && cols[i] < 110 {
				label = "击 / 助 / 死"
			}
			if i < 3 {
				u.text(left, head+top, cols[i]-4, 28, -11, u.c.muted, label)
			} else {
				u.right(left, head+top, cols[i], 28, -11, u.c.muted, label)
			}
			left += cols[i]
		}
		done := u.clip(x, head+top+30, w, u.area.h)
		for i, index := range indices {
			u.drawMatchRow(x, y+top+30+i*rowH, w, rowH, index, cols)
		}
		done()
	} else {
		msg := dashen.SeasonLabel(u.season()) + "暂无" + modeLabel(u.mode) + "对局"
		switch {
		case len(u.rows) > 0:
			msg = "本页没有符合筛选条件的对局"
		case u.listBusy:
			msg = "正在读取对局…"
		case u.reportError != "":
			msg = "暂时无法显示对局"
		}
		u.center(x, head+top, w, body, 14, u.c.muted, msg)
	}
	y += top + body
	if paging {
		var prev, next func()
		if u.page > 1 && !u.listBusy {
			prev = func() { u.loadMatches(u.mode, u.page-1, false) }
		}
		if !u.end && !u.listBusy {
			next = func() { u.loadMatches(u.mode, u.page+1, false) }
		}
		u.button("prev", "上一页", x+w/2-128, y+8, 80, 30, "soft", prev)
		u.monoCenter(x+w/2-48, y+8, 96, 30, 12, u.c.muted, fmt.Sprintf("第 %d 页", u.page))
		u.button("next", "下一页", x+w/2+48, y+8, 80, 30, "soft", next)
	}
	return y + footer
}

func modeLabel(mode string) string {
	if mode == "leisure" {
		return "休闲"
	}
	return "竞技"
}

func (u *nativeUI) drawMatchSummary(x, y, w int) {
	rows := make([]dashen.Match, len(u.rows))
	for i, row := range u.rows {
		rows[i] = row.Match
	}
	s := summarize(rows)
	label := fmt.Sprintf("本页 %d 场", len(rows))
	if s.winRate != "—" {
		label += " · 胜率 " + s.winRate
	}
	if s.kda != "—" {
		label += " · 综合 KDA " + s.kda
	}
	room := w
	if len(rows) > 1 && !u.previewing {
		right := x + w
		filterY := y

		if len(s.heroes) > 1 || u.hero != "" {
			right -= 116
			current := u.hero
			if current == "" {
				current = "全部英雄"
			}
			u.button("heroFilter", current+"  ▾", right, filterY, 116, 30, "soft", func() {
				items := []string{"全部英雄"}
				for _, hero := range s.heroes {
					items = append(items, fmt.Sprintf("%s (%d)", hero, s.counts[hero]))
				}
				u.popup(items, func(i int) {
					u.hero = ""
					u.scroll = min(u.scroll, u.matchOffset)
					if i > 0 {
						u.hero = s.heroes[i-1]
					}
					u.redraw()
				})
			})
			right -= 8
		}
		right -= 170
		style := "plain"
		if u.result == "" {
			style = "active"
		}
		u.button("result-all", "全部", right, filterY, 46, 30, style, func() { u.setResultFilter("") })
		for i, result := range []string{"胜", "负", "平"} {
			count := []int{s.wins, s.losses, s.draws}[i]
			left := right + 50 + 40*i
			bg, ink := u.outcome(result)
			edge := u.outcomeEdge(result)
			hot := u.hit("result-"+result, fmt.Sprintf("%s · %d 场", result, count), left, y, 36, 30, func() { u.setResultFilter(result) })
			if hot {
				bg = mixMiniColor(bg, ink, 0.14)
				edge = ink
			}
			if u.result == result {
				edge = ink
			}
			u.borderBox(left, y, 36, 30, 6, bg, edge)
			u.monoCenter(left, y, 36, 30, -13, ink, strconv.Itoa(count))
			if u.result == result {
				u.box(left+7, y+26, 22, 3, 2, ink)
			}
		}
		room = right - x - 4
	}
	short := label
	if room < 390 {
		short = strings.Replace(short, "综合 KDA", "KDA", 1)
	}
	u.text(x+4, y, room-4, 30, 13, u.c.sub, short)
	if s.streak >= 2 {
		label += fmt.Sprintf(" · %d连%s", s.streak, s.streakType)
	}
	u.hit("trend", label, x, y, room, 30, nil)
}

func (u *nativeUI) setResultFilter(result string) {
	if u.result == result {
		result = ""
	}
	u.result = result
	u.scroll = min(u.scroll, u.matchOffset)
	u.redraw()
}

func (u *nativeUI) drawMatchRow(x, y, w, h, index int, cols [7]int) {
	if y+h <= u.area.y || y >= u.area.y+u.area.h {
		return
	}
	row := u.rows[index]
	when := matchDate(row.Begin)
	if dur := matchDuration(row.Duration); dur != "" {
		when += " · " + dur
	}
	hint := dash(row.Result) + " · " + dash(row.Map) + " · " + dash(row.Hero) + " · " + when
	if len(row.party) > 0 {
		hint += "\n开黑队友 " + strings.Join(row.party, "、")
	}
	if row.failed {
		hint += "\n暂时无法读取这场数据，可点玩家名旁的刷新按钮重试"
	}
	var open func()
	if row.ID != "" && !u.listBusy && !u.previewing {
		open = func() { u.showDetail(index) }
	}
	hot := u.hit("detail-"+strconv.Itoa(index), hint, x+8, y, w-16, h, open)
	u.outcomeRow(x+8, y, w-16, h, row.Result, hot && open != nil)
	left := x + 16
	u.drawRole(row.RoleType, left, y+(h-26)/2-1, 26)
	mapW := cols[0] - 44
	if count := max(len(row.party), row.partyCount); count > 0 {
		mapW -= 58
		u.pill(left+38+mapW, y+6, 54, 19, 5, u.c.tint, u.c.accentRing, u.c.accent, -11, false, fmt.Sprintf("开黑 +%d", count))
	}
	u.text(left+34, y+5, mapW, 22, -14, u.c.ink, dash(row.Map))
	u.monoText(left+34, y+25, cols[0]-38, 18, 11, u.c.muted, when)
	left += cols[0]
	u.text(left, y+5, cols[1]-6, 22, 13, u.c.ink, dash(row.Hero))
	u.monoText(left, y+25, cols[1]-6, 18, 11, u.c.muted, matchScore(row.Match))
	left += cols[1]
	u.monoText(left, y+5, cols[2]-4, 22, -13, u.c.ink, kdaText(row.Stats))
	if ratio := kdaRatio(row.Stats); !math.IsNaN(ratio) {
		u.monoText(left, y+25, cols[2], 18, 11, u.c.muted, "KDA "+fixedStat(ratio, 1))
	}
	left += cols[2]
	hits := fmtInt(row.FinalHit)
	for i, val := range []string{hits, fmtInt(row.Damage), fmtInt(row.Heal), fmtInt(row.Resist)} {
		ink := u.c.sub
		size := 13
		if i == 0 {
			ink, size = u.c.ink, -13
		}
		u.monoRight(left, y-1, cols[i+3], h, size, ink, val)
		left += cols[i+3]
	}
	if u.detailBusy && u.detailIndex == index {
		u.center(left+2, y-1, 18, h, 14, u.c.accent, "…")
	} else if open != nil {
		u.vectorIcon("chevronRight", left+4, y+(h-14)/2-1, 14, u.c.muted)
	}
}

type scoreComparison struct {
	key, label  string
	team, enemy float64
}

func (a scoreAnalysis) comparisons() []scoreComparison {
	var result []scoreComparison
	for _, item := range []scoreComparison{{key: "kill", label: "击杀"}, {key: "finalHit", label: "最后一击"}, {key: "damage", label: "伤害"}, {key: "heal", label: "治疗"}, {key: "resist", label: "抵挡"}} {
		item.team, item.enemy = a.sides[0].total(item.key), a.sides[1].total(item.key)
		if !math.IsNaN(item.team) || !math.IsNaN(item.enemy) {
			result = append(result, item)
		}
	}
	return result
}

func (u *nativeUI) drawScore(w, h int) {
	d := u.detail
	if d == nil || u.profile == nil {
		return
	}
	a := analyzeScore(d, u.profile.Player.ID)
	a.hoverGroup = a.hoveredParty(u.hover)
	x, bodyW := 16, w-32
	head := 56
	u.hit("windowDrag", "", 0, 0, w, head, nil)
	bg, resInk := u.outcome(d.Result)
	if u.useD2D() {
		u.d2d.fillRoundRectLinear(0, 0, float32(w), float32(head), 0, true, []d2dGradientStop{
			{0, d2dColor(bg, 1)},
			{0.55, d2dColor(u.c.chrome, 1)},
			{1, d2dColor(u.c.chrome, 1)},
		})
		u.d2d.fillRect(0, 0, 4, float32(head), resInk, 0.95)
	} else {
		u.box(0, 0, w, head, 0, bg)
	}
	u.hairline(0, head-1, w, 1, u.c.edge)

	title := d.Map
	if title == "" {
		title = "单局明细"
	}
	headerW := bodyW - windowActionsWidth
	u.backButton("scoreClose", x, 12)
	u.text(x+86, 0, headerW-210, head, -18, u.c.ink, title+"   "+matchScore(d.Match)+"  ·  "+dashen.SeasonLabel(u.season())+" "+modeLabel(u.mode))
	status := matchDuration(d.Duration)
	if u.chainBusy {
		status = "正在读取玩家…"
	}
	u.monoRight(x+headerW-118, 0, 118, head, 12, u.c.muted, status)
	if u.chainFailed && u.reportError != "" {
		u.borderBox(x, head+6, bodyW, 38, 8, u.c.badBg, u.c.badEdge)
		u.text(x+12, head+6, bodyW-96, 38, 13, u.c.bad, u.reportError)
		u.hit("chainError", u.reportError, x+12, head+6, bodyW-96, 38, nil)
		u.button("retryDetail", "重试", x+bodyW-76, head+10, 68, 30, "danger", u.retry)
		head += 50
	}
	compare := a.comparisons()
	height := max(0, h-head)
	// Budget space for team labels and the footer before sizing player rows.
	// A narrow table needs two lines for hero and rank.
	total := 30 + len(a.sides)*scoreTeamFrame
	if len(compare) > 0 {
		total += 60
	}
	players := len(d.Team) + len(d.Enemy)
	minRow := 36
	if u.mode != "leisure" && scoreColumnsFor(bodyW-24).rank == 0 {
		minRow = 43
	}
	rowH := max(minRow, min(46, (height-total)/max(1, players)))
	total += players * rowH
	u.maxScroll = max(0, total-height)
	u.scoreScroll = max(0, min(u.scoreScroll, u.maxScroll))
	done := u.clip(0, head, w, height)
	y := head + 6 - u.scoreScroll
	if len(compare) > 0 {
		u.drawCompare(x, y, bodyW, a.sides[0].title, compare)
		y += 58
	}
	for _, side := range a.sides {
		u.drawScoreTeam(x, y, bodyW, rowH, side, a)
		y += scoreTeamFrame + rowH*len(side.team)
	}
	help := "点击列头排序，点击青蓝色昵称查看战绩。"
	if a.hasParty {
		help += "同色同组，悬停查看组排队友。"
		if a.partialParty {
			help += " * 表示关联不完整。"
		}
	}
	u.text(x, y, bodyW, 24, 12, u.c.muted, help)
	done()
	u.scrollbar(w-10, head+4, height-8, total, u.scoreScroll)
}

func (u *nativeUI) drawCompare(x, y, w int, title string, items []scoreComparison) {
	for i, c := range items {
		left := x + i*(w+8)/len(items)
		width := x + (i+1)*(w+8)/len(items) - left - 8
		u.card(left, y, width, 50, 8, false)
		labelW := 44
		if c.key == "finalHit" {
			labelW = 54
		}
		room := max(26, (width-labelW)/2)
		u.monoText(left+8, y+6, room-8, 22, -12, u.c.cyan, statInt(c.team))
		u.center(left+room, y+6, width-2*room, 22, 11, u.c.muted, c.label)
		u.monoRight(left+width-room, y+6, room-8, 22, -12, u.c.bad, statInt(c.enemy))
		share, ok := scoreShare(c.team, c.enemy)
		u.dualCompareBar(left+8, y+34, width-16, 6, share, ok)
		if ok {
			u.hit("share-"+c.key, fmt.Sprintf("%s%s占比 %d%%", title, c.label, share), left, y, width, 50, nil)
		}
	}
}

// Stack hero and rank on narrow windows to keep all six numeric columns visible.
type scoreLayout struct {
	name, hero, rank int
	metrics          [7]int
}

func scoreColumnsFor(w int) scoreLayout {
	extra := max(0, w-600)
	rank := 0
	if w >= 810 {
		rank = 76
		extra -= rank
	}
	n := 52 + extra/12
	layout := scoreLayout{hero: 68 + extra/12, rank: rank, metrics: [7]int{76 + extra/12, 68 + extra/12, n, n, n, n, n}}
	layout.name = w - layout.hero - layout.rank
	for _, width := range layout.metrics {
		layout.name -= width
	}
	return layout
}

const scoreTeamFrame = 34 + 28 + 6 + 8 // heading, columns, padding, gap

func (u *nativeUI) drawScoreTeam(x, y, w, rowH int, side scoreSide, a scoreAnalysis) {
	cardH := scoreTeamFrame + rowH*len(side.team) - 8
	u.card(x, y, w, cardH, 10, false)
	ink := u.c.cyan
	if side.key == "enemy" {
		ink = u.c.bad
	}
	if u.useD2D() {
		u.d2d.drawTopGlow(float32(x+10), float32(y)+0.5, float32(w-20), 1.5, ink, ink, 0.72)
	}
	x, w = x+12, w-24
	u.box(x, y+10, 3, 14, 2, ink)
	u.text(x+9, y, 102, 34, -15, ink, fmt.Sprintf("%s · %d 人", side.title, len(side.team)))
	summary := statInt(side.total("kill")) + " 击杀 · " + statInt(side.total("damage")) + " 伤害 · " + statInt(side.total("heal")) + " 治疗"
	u.monoText(x+112, y, 276, 34, 12, u.c.muted, summary)
	if len(side.bans) > 0 {
		bans := "禁用 " + strings.Join(side.bans, "、")
		u.right(x+392, y, w-392, 34, 12, u.c.muted, bans)
		u.hit("bans-"+side.key, bans, x+392, y, w-392, 34, nil)
	}
	y += 34
	u.borderBox(x-4, y, w+8, 26, 6, u.c.soft, u.c.divider)
	cols := scoreColumnsFor(w)
	if u.mode == "leisure" {
		cols.hero += cols.rank
		cols.rank = 0
	}
	playerLabel := "玩家"
	if a.hasParty {
		playerLabel = "玩家 / 组排"
	}
	u.text(x+4, y, cols.name-4, 26, -11, u.c.muted, playerLabel)
	heroLabel := "英雄"
	if cols.rank == 0 && u.mode != "leisure" {
		heroLabel = "英雄 / 段位"
	}
	u.text(x+cols.name, y, cols.hero, 26, -11, u.c.muted, heroLabel)
	if cols.rank > 0 {
		u.text(x+cols.name+cols.hero, y, cols.rank, 26, -11, u.c.muted, "段位")
	}
	left := x + cols.name + cols.hero + cols.rank
	for i, col := range scoreColumns {
		label, fg := col.label, u.c.muted
		if u.sortKey == col.key {
			fg = u.c.accent
			if u.ascending {
				label += " ↑"
			} else {
				label += " ↓"
			}
		}
		if u.hit("sort-"+side.key+"-"+col.key, "按"+col.label+"排序", left, y, cols.metrics[i], 26, func() { u.sortBy(col.key); u.redraw() }) {
			u.box(left, y, cols.metrics[i], 26, 5, u.c.tint)
			fg = u.c.accent
		}
		u.right(left, y, cols.metrics[i]-2, 26, -11, fg, label)
		left += cols.metrics[i]
	}
	y += 28
	for i, p := range scoreOrder(side.team, u.sortKey, u.ascending) {
		u.drawScoreRow(x, y+i*rowH, w, rowH, cols, p, side, a)
	}
}

func (u *nativeUI) drawScoreRow(x, y, w, h int, cols scoreLayout, p dashen.Participant, side scoreSide, a scoreAnalysis) {
	subject := p.ID != "" && p.ID == u.profile.Player.ID
	party := p.PartyGroup > 0
	partyInk := u.c.partyColor(p.PartyGroup)
	highlight := party && a.hoverGroup == p.PartyGroup
	badge := ""
	switch {
	case p.IsMe:
		badge = "我"
	case subject:
		badge = "查看中"
	}
	if badge != "" {
		fill, barCol := u.c.cyanBg, u.c.cyan
		if p.IsMe {
			fill, barCol = u.c.tint, u.c.accent
		}
		u.box(x-4, y+1, w+8, h-2, 6, fill)
		if !party {
			u.box(x-4, y+6, 3, h-12, 2, barCol)
		}
	} else if party {
		tint, span := 0.065, cols.name-2
		if highlight {
			tint, span = 0.14, w+8
		}
		u.box(x-4, y+1, span, h-2, 6, mixMiniColor(u.c.surface, partyInk, tint))
	}
	if party {
		u.box(x-4, y+5, 3, h-10, 2, partyInk)
	}
	u.hairline(x, y+h-1, w, 1, u.c.divider)
	var jump func()
	ink := u.c.ink
	if p.ID != "" && p.Name != "" && !subject && !u.chainBusy {
		ink = u.c.cyan
		jump = func() { u.loadPlayer(api.Input{ID: p.ID, Name: p.Name}, true, false) }
	}
	badgeWidth := 0
	if badge != "" {
		badgeWidth = 28
		if !p.IsMe {
			badgeWidth = 50
		}
	}
	if party {
		badgeWidth += 42
	}
	inline := badgeWidth > 0 && cols.name-badgeWidth >= 116
	nameW, nameH := cols.name-6, h
	bx, by := x+4, y+h-20
	if inline {
		nameW -= badgeWidth
		bx, by = x+nameW, y+(h-18)/2
	} else if badgeWidth > 0 {
		nameH = h - 19
	}
	if u.hit("chain-"+p.ID, scoreTip(p, side.team), x, y, nameW, nameH, jump) && jump != nil {
		u.hairline(x+4, y+nameH/2+8, nameW-10, 1, u.c.cyan)
	}
	u.text(x+4, y, nameW-4, nameH, -13, ink, dash(p.Name))
	if badge != "" {
		width := 46
		bFill, bEdge, bInk := u.c.cyanBg, u.c.cyan, u.c.cyan
		if p.IsMe {
			width = 24
			bFill, bEdge, bInk = u.c.tint, u.c.accentRing, u.c.accent
		}
		u.pill(bx, by, width, 18, 5, bFill, bEdge, bInk, -11, false, badge)
		bx += width + 4
	}
	if party {
		fill := mixMiniColor(u.c.surface, partyInk, 0.12)
		edge := mixMiniColor(u.c.surface, partyInk, 0.46)
		fg := partyInk
		if highlight {
			fill, edge, fg = partyInk, partyInk, u.c.surface
		}
		u.pill(bx, by, 38, 18, 5, fill, edge, fg, -11, false, partyLabel(p))
		u.hit("party-"+p.ID, a.partyHint(p, side), bx, by, 38, 18, nil)
	}
	left := x + cols.name
	heroHint := dash(p.Hero)
	if u.mode != "leisure" {
		heroHint += " · " + dash(p.Rank)
	}
	if u.mode == "leisure" {
		u.text(left, y, cols.hero-4, h, 13, u.c.ink, dash(p.Hero))
	} else if cols.rank == 0 {
		u.text(left, y+2, cols.hero-4, 20, 13, u.c.ink, dash(p.Hero))
		u.text(left, y+22, cols.hero-4, 19, 11, u.c.muted, dash(p.Rank))
	} else {
		u.text(left, y, cols.hero-4, h, 13, u.c.ink, dash(p.Hero))
		offset := 0
		if idx := rankIndex(p.Rank); idx >= 0 {
			u.rankArt(idx, left+cols.hero, y+(h-24)/2, 24)
			offset = 27
		}
		u.text(left+cols.hero+offset, y, cols.rank-offset-1, h, 12, u.c.muted, dash(p.Rank))
	}
	u.hit("hero-"+p.ID, heroHint, left, y, cols.hero+cols.rank, h, nil)
	left += cols.hero + cols.rank
	size := 13
	if cols.metrics[0] < 84 {
		size = 12
	}
	u.monoRight(left, y, cols.metrics[0]-2, h, size, u.c.ink, kdaText(p.Stats))
	if ratio := kdaRatio(p.Stats); !math.IsNaN(ratio) {
		u.hit("kda-"+p.ID, "KDA "+fixedStat(ratio, 2), left, y, cols.metrics[0], h, nil)
	}
	left += cols.metrics[0]
	for i, col := range scoreColumns[1:] {
		width := cols.metrics[i+1]
		n := col.value(p.Stats)
		fg, bar := u.c.sub, u.c.cyan
		if side.key == "enemy" {
			bar = u.c.bad
		}
		numSize := 12
		if n > 0 && n == a.record[col.key] {
			fg, bar, numSize = u.c.gold, u.c.gold, -12
			starX := left + max(6, width-56)
			u.vectorIcon("starFill", starX, y+(h-10)/2-1, 10, u.c.gold)
			u.hit("top-"+p.ID+"-"+col.key, "全场最高 · "+col.label, left, y, width, h, nil)
		}
		u.monoRight(left, y-1, width-2, h, numSize, fg, statInt(n))
		if peak := a.peak[col.key]; n > 0 && peak > 0 {
			bw := int(math.Round(n / peak * float64(width-10)))
			if bw > 0 {
				u.box(left+width-2-bw, y+h-6, bw, 3, 2, bar)
			}
		}
		left += width
	}
}
