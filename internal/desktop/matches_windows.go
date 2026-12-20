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
				a.party, a.hasMe, side.title = p.PartyWith, true, "我方"
			} else if !a.hasMe && subject != "" && p.ID == subject {
				a.party = p.PartyWith
			}
			a.hasParty = a.hasParty || len(p.PartyWith) > 0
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

// Results share one background palette in live, mini and archived views.
func (u *nativeUI) outcome(result string) (bg, ink colorRef) {
	switch result {
	case "胜":
		return u.c.goodBg, u.c.good
	case "负":
		return u.c.badBg, u.c.bad
	case "平":
		if u.c == darkColors {
			return rgb(0x504117), rgb(0xffda60)
		}
		return rgb(0xffefae), rgb(0x805400)
	}
	return u.c.surface, u.c.muted
}

func (u *nativeUI) outcomeRow(x, y, w, h int, result string, hot bool) colorRef {
	bg, ink := u.outcome(result)
	if hot {
		bg = mixMiniColor(bg, ink, 0.1)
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
	u.box(x, head, w, y+top+body+footer-head, 10, u.c.surface)
	title := "近期对局"
	if u.scroll >= 58 && u.profile != nil {
		title = u.profile.Player.Name
	}
	u.text(x+14, head, w-424, 44, -16, u.c.ink, title)
	status := ""
	if u.previewing {
		status = "本机记录"
		if u.profileBusy || u.listBusy {
			status += " · 更新中"
		}
	} else if u.listBusy {
		status = fmt.Sprintf("正在读取%s第 %d 页…", modeLabel(u.targetMode()), u.targetList().page)
	} else if u.result != "" || u.hero != "" {
		status = fmt.Sprintf("已筛选 %d / %d 场", len(indices), len(u.rows))
		u.button("clearMatchFilter", "清除筛选", x+w-228, head+7, 82, 30, "link", func() { u.result, u.hero = "", ""; u.scroll = min(u.scroll, u.matchOffset); u.redraw() })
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
	u.right(x+w-gap-184, head, 184, 44, 13, u.c.muted, status)
	for i, mode := range []string{"sport", "leisure"} {
		style := "soft"
		if mode == u.targetMode() {
			style = "active"
		}
		u.button("mode-"+mode, modeLabel(mode), x+w-136+i*62, head+7, 58, 30, style, func() {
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
		u.box(x+8, head+top, w-16, 30, 6, u.c.soft)
		left := x + 12
		for i, label := range []string{"位置 / 地图", "英雄 / 比分", "击杀 / 助攻 / 死亡", "最后一击", "伤害", "治疗", "抵挡"} {
			if i == 2 && cols[i] < 110 {
				label = "击 / 助 / 死"
			}
			if i < 3 {
				u.text(left, head+top, cols[i]-4, 30, 12, u.c.muted, label)
			} else {
				u.right(left, head+top, cols[i], 30, 12, u.c.muted, label)
			}
			left += cols[i]
		}
		done := u.clip(x, head+top+30, w, u.area.h)
		for i, index := range indices {
			u.drawMatchRow(x, y+top+30+i*rowH, w, rowH, index, cols)
		}
		done()
	} else {
		msg := "暂无" + modeLabel(u.mode) + "对局"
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
		u.button("prev", "上一页", x+w/2-128, y+7, 80, 32, "soft", prev)
		u.center(x+w/2-48, y+7, 96, 32, 13, u.c.muted, fmt.Sprintf("第 %d 页", u.page))
		u.button("next", "下一页", x+w/2+48, y+7, 80, 32, "soft", next)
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
			hot := u.hit("result-"+result, fmt.Sprintf("%s · %d 场", result, count), left, y, 36, 30, func() { u.setResultFilter(result) })
			if hot {
				bg = mixMiniColor(bg, ink, 0.1)
			}
			u.box(left, y, 36, 30, 6, bg)
			u.center(left, y, 36, 30, -13, ink, strconv.Itoa(count))
			if u.result == result {
				u.box(left+5, y+27, 26, 3, 1, ink)
			}
		}
		room = right - x - 4
	}
	short := label
	if room < 390 {
		short = strings.Replace(short, "综合 KDA", "KDA", 1)
	}
	u.text(x+4, y, room-4, 30, 13, u.c.ink, short)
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
	left := x + 12
	u.drawRole(row.RoleType, left+1, y+(h-28)/2, 28)
	mapW := cols[0] - 44
	if count := max(len(row.party), row.partyCount); count > 0 {
		mapW -= 56
		u.box(left+40+mapW, y+7, 52, 20, 6, u.c.goodBg)
		u.center(left+40+mapW, y+7, 52, 20, -12, u.c.good, fmt.Sprintf("开黑 +%d", count))
	}
	u.text(left+36, y+5, mapW, 24, -14, u.c.ink, dash(row.Map))
	u.text(left+36, y+25, cols[0]-40, 20, 12, u.c.muted, when)
	left += cols[0]
	u.text(left, y+5, cols[1]-6, 24, 14, u.c.ink, dash(row.Hero))
	u.text(left, y+25, cols[1]-6, 20, 12, u.c.muted, matchScore(row.Match))
	left += cols[1]
	u.text(left, y+5, cols[2]-4, 24, -14, u.c.ink, kdaText(row.Stats))
	if ratio := kdaRatio(row.Stats); !math.IsNaN(ratio) {
		u.text(left, y+25, cols[2], 20, 12, u.c.muted, "KDA "+fixedStat(ratio, 1))
	}
	left += cols[2]
	hits := fmtInt(row.FinalHit)
	for i, val := range []string{hits, fmtInt(row.Damage), fmtInt(row.Heal), fmtInt(row.Resist)} {
		u.right(left, y, cols[i+3], h, 14, u.c.ink, val)
		left += cols[i+3]
	}
	mark := ""
	if open != nil {
		mark = "›"
	}
	if u.detailBusy && u.detailIndex == index {
		mark = "…"
	}
	u.center(left+4, y, 20, h, 18, u.c.muted, mark)
}

type scoreComparison struct {
	key, label  string
	team, enemy float64
}

func (a scoreAnalysis) comparisons() []scoreComparison {
	var result []scoreComparison
	for _, item := range []scoreComparison{{key: "kill", label: "击杀"}, {key: "finalHit", label: "最后一击"}, {key: "damage", label: "伤害"}, {key: "heal", label: "治疗"}} {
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
	x, bodyW := 16, w-32
	head := 56
	u.hit("windowDrag", "", 0, 0, w, head, nil)
	u.outcomeRow(0, 0, w, head-4, d.Result, false)

	title := d.Map
	if title == "" {
		title = "单局明细"
	}
	headerW := bodyW - windowActionsWidth
	u.text(x, 0, headerW-200, head, -19, u.c.ink, title+"　"+matchScore(d.Match)+"　·　"+modeLabel(u.mode))
	status := matchDuration(d.Duration)
	if u.chainBusy {
		status = "正在读取玩家…"
	}
	u.right(x+headerW-200, 0, 118, head, 13, u.c.muted, status)
	u.button("scoreClose", "返回", x+headerW-66, 12, 66, 32, "soft", u.closeDetail)
	if u.chainFailed && u.reportError != "" {
		u.box(x, head, bodyW, 40, 8, u.c.badBg)
		u.text(x+12, head, bodyW-96, 40, 13, u.c.bad, u.reportError)
		u.hit("chainError", u.reportError, x+12, head, bodyW-96, 40, nil)
		u.button("retryDetail", "重试", x+bodyW-76, head+5, 68, 30, "danger", u.retry)
		head += 52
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
	y := head - u.scoreScroll
	if len(compare) > 0 {
		u.drawCompare(x, y, bodyW, a.sides[0].title, compare)
		y += 60
	}
	for _, side := range a.sides {
		u.drawScoreTeam(x, y, bodyW, rowH, side, a)
		y += scoreTeamFrame + rowH*len(side.team)
	}
	help := "点击数值列头排序，点击蓝色昵称查看战绩。"
	if a.hasParty {
		help += "悬停昵称可看开黑队友。"
	}
	u.text(x, y, bodyW, 28, 13, u.c.muted, help)
	done()
	u.scrollbar(w-11, head, height, total, u.scoreScroll)
}

func (u *nativeUI) drawCompare(x, y, w int, title string, items []scoreComparison) {
	for i, c := range items {
		left := x + i*(w+8)/len(items)
		width := x + (i+1)*(w+8)/len(items) - left - 8
		u.box(left, y, width, 52, 10, u.c.surface)
		room := (width - 36) / 2
		if c.key == "finalHit" {
			room -= 10
		}
		u.text(left+8, y+6, room-8, 24, -13, u.c.accent, statInt(c.team))
		u.center(left+room, y+6, width-2*room, 24, 12, u.c.muted, c.label)
		u.right(left+width-room, y+6, room-8, 24, -13, u.c.bad, statInt(c.enemy))
		if share, ok := scoreShare(c.team, c.enemy); ok {
			u.box(left+8, y+36, width-16, 4, 2, u.c.bad)
			if share > 0 {
				u.box(left+8, y+36, (width-16)*share/100, 4, 2, u.c.accent)
			}
			u.hit("share-"+c.key, fmt.Sprintf("%s%s占比 %d%%", title, c.label, share), left, y, width, 52, nil)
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
	u.box(x, y, w, scoreTeamFrame+rowH*len(side.team)-8, 10, u.c.surface)
	x, w = x+12, w-24
	ink := u.c.accent
	if side.key == "enemy" {
		ink = u.c.bad
	}
	u.text(x, y, 106, 34, -15, ink, fmt.Sprintf("%s · %d 人", side.title, len(side.team)))
	summary := statInt(side.total("kill")) + " 击杀 · " + statInt(side.total("damage")) + " 伤害 · " + statInt(side.total("heal")) + " 治疗"
	u.text(x+108, y, 268, 34, 13, u.c.muted, summary)
	if len(side.bans) > 0 {
		bans := "禁用  " + strings.Join(side.bans, "、")
		u.right(x+384, y, w-384, 34, 13, u.c.muted, bans)
		u.hit("bans-"+side.key, bans, x+384, y, w-384, 34, nil)
	}
	y += 34
	u.box(x-4, y, w+8, 28, 6, u.c.soft)
	cols := scoreColumnsFor(w)
	if u.mode == "leisure" {
		cols.hero += cols.rank
		cols.rank = 0
	}
	u.text(x+4, y, cols.name-4, 28, 12, u.c.muted, "玩家")
	heroLabel := "英雄"
	if cols.rank == 0 && u.mode != "leisure" {
		heroLabel = "英雄 / 段位"
	}
	u.text(x+cols.name, y, cols.hero, 28, 12, u.c.muted, heroLabel)
	if cols.rank > 0 {
		u.text(x+cols.name+cols.hero, y, cols.rank, 28, 12, u.c.muted, "段位")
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
		if u.hit("sort-"+side.key+"-"+col.key, "按"+col.label+"排序", left, y, cols.metrics[i], 28, func() { u.sortBy(col.key); u.redraw() }) {
			u.box(left, y, cols.metrics[i], 28, 6, u.c.tint)
			fg = u.c.accent
		}
		u.right(left, y, cols.metrics[i]-2, 28, -12, fg, label)
		left += cols.metrics[i]
	}
	y += 28
	for i, p := range scoreOrder(side.team, u.sortKey, u.ascending) {
		u.drawScoreRow(x, y+i*rowH, w, rowH, cols, p, side, a)
	}
}

func (u *nativeUI) drawScoreRow(x, y, w, h int, cols scoreLayout, p dashen.Participant, side scoreSide, a scoreAnalysis) {
	subject := p.ID != "" && p.ID == u.profile.Player.ID
	party := slices.Contains(a.party, p.ID)
	badge := ""
	switch {
	case p.IsMe:
		badge = "我"
	case subject:
		badge = "查看中"
	}
	if badge != "" {
		u.box(x-4, y, w+8, h, 6, u.c.tint)
		if p.IsMe {
			u.box(x-4, y+6, 3, h-12, 1, u.c.accent)
		}
	} else if party {
		u.box(x-4, y, w+8, h, 6, u.c.goodBg)
	}
	u.box(x, y+h-1, w, 1, 0, u.c.edge)
	var jump func()
	ink := u.c.ink
	if p.ID != "" && p.Name != "" && !subject && !u.chainBusy {
		ink = u.c.accent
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
	// Keep badges on the same line on desktop. In tight columns, stack
	// them under the nickname and keep the player link unambiguous.
	inline := badgeWidth > 0 && cols.name-badgeWidth >= 135
	nameW, nameH := cols.name-6, h
	bx, by := x+4, y+h-20
	if inline {
		nameW -= badgeWidth
		bx, by = x+nameW, y+(h-18)/2
	} else if badgeWidth > 0 {
		nameH = h - 19
	}
	if u.hit("chain-"+p.ID, scoreTip(p, side.team), x, y, nameW, nameH, jump) && jump != nil {
		u.box(x+4, y+nameH/2+8, nameW-10, 1, 0, u.c.accent)
	}
	u.text(x+4, y, nameW-4, nameH, -13, ink, dash(p.Name))
	if badge != "" {
		width := 46
		if p.IsMe {
			width = 24
		}
		u.box(bx, by, width, 18, 5, u.c.surface)
		u.center(bx, by, width, 18, -12, u.c.accent, badge)
		bx += width + 4
	}
	if party {
		label := "与当前查看的玩家开黑"
		if a.hasMe {
			label = "与我开黑"
		}
		u.box(bx, by, 38, 18, 5, u.c.goodBg)
		u.center(bx, by, 38, 18, -12, u.c.good, "开黑")
		u.hit("party-"+p.ID, label, bx, by, 38, 18, nil)
	}
	left := x + cols.name
	heroHint := dash(p.Hero)
	if u.mode != "leisure" {
		heroHint += " · " + dash(p.Rank)
	}
	if u.mode == "leisure" {
		u.text(left, y, cols.hero-4, h, 13, u.c.ink, dash(p.Hero))
	} else if cols.rank == 0 {
		u.text(left, y+2, cols.hero-4, 22, 13, u.c.ink, dash(p.Hero))
		u.text(left, y+23, cols.hero-4, 20, 12, u.c.muted, dash(p.Rank))
	} else {
		u.text(left, y, cols.hero-4, h, 13, u.c.ink, dash(p.Hero))
		offset := 0
		if idx := rankIndex(p.Rank); idx >= 0 {
			u.rankArt(idx, left+cols.hero, y+(h-26)/2, 26)
			offset = 29
		}
		u.text(left+cols.hero+offset, y, cols.rank-offset-1, h, 13, u.c.muted, dash(p.Rank))
	}
	u.hit("hero-"+p.ID, heroHint, left, y, cols.hero+cols.rank, h, nil)
	left += cols.hero + cols.rank
	size := 13
	if cols.metrics[0] < 84 {
		size = 12
	}
	u.right(left, y, cols.metrics[0]-2, h, size, u.c.ink, kdaText(p.Stats))
	if ratio := kdaRatio(p.Stats); !math.IsNaN(ratio) {
		u.hit("kda-"+p.ID, "KDA "+fixedStat(ratio, 2), left, y, cols.metrics[0], h, nil)
	}
	left += cols.metrics[0]
	for i, col := range scoreColumns[1:] {
		width := cols.metrics[i+1]
		n := col.value(p.Stats)
		fg, bar := u.c.ink, u.c.accent
		if side.key == "enemy" {
			bar = u.c.bad
		}
		if n > 0 && n == a.record[col.key] {
			fg, bar = u.c.gold, u.c.gold
			u.text(left+3, y+1, 14, 14, 12, fg, "★")
			u.hit("top-"+p.ID+"-"+col.key, "全场最高 · "+col.label, left, y, width, h, nil)
		}
		u.right(left, y, width-2, h, 13, fg, statInt(n))
		if peak := a.peak[col.key]; n > 0 && peak > 0 {
			size := int(math.Round(n / peak * float64(width-10)))
			if size > 0 {
				u.box(left+width-2-size, y+h-6, size, 2, 1, bar)
			}
		}
		left += width
	}
}
