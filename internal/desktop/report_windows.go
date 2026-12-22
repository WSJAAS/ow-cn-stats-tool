// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

type reportRow struct {
	dashen.Match
	pending, failed bool
	forceRefresh    bool
	party           []string
	partyCount      int
}

// A player link opens a new page. Back restores the previous page without a
// network request, including the original row order, filters and scoreboard.
type reportPage struct {
	previewing          bool
	profile             *dashen.Profile
	mode                string
	page                int
	end                 bool
	rows                []reportRow
	recent              []dashen.Match
	recentMode          string
	older               [2][]dashen.Match
	recentRefresh       map[string]bool
	result, hero        string
	detail              *dashen.Detail
	sortKey             string
	ascending           bool
	scroll, scoreScroll int
}

type reportState struct {
	reportPage
	known                             []knownPage
	preview                           *reportPreview
	previewReq                        reportRequest
	staged                            map[int]dashen.RowStats
	loading                           matchTarget
	loadingSeason                     string
	stack                             []reportPage
	listBusy, profileBusy, detailBusy bool
	chainBusy, chainFailed            bool
	reportError                       string
	retry                             func()

	miniSearching, miniLimited            bool
	miniMoreError                         string
	miniReq                               reportRequest
	playerReq, listReq, detailReq, rowReq reportRequest
	rowIndex, detailIndex                 int
}

// Keep the requested list separate from the one still visible while loading.
type matchTarget struct {
	mode string
	page int
}

func (s *reportState) targetList() matchTarget {
	if s.listBusy {
		return s.loading
	}
	return matchTarget{s.mode, s.page}
}

func (s *reportState) targetMode() string { return s.targetList().mode }

func (p *reportPage) season() string {
	if p.profile == nil {
		return ""
	}
	return p.profile.Season
}

func (s *reportState) targetSeason() string {
	if s.profileBusy && s.listBusy {
		return s.loadingSeason
	}
	return s.season()
}

type playerQuery struct {
	input  api.Input
	chain  bool
	draft  *string // Only an explicit search may consume its submitted text.
	reload matchTarget
}

func (q playerQuery) name() string {
	switch {
	case q.input.Self:
		return "我的战绩"
	case q.input.Name != "":
		return q.input.Name
	default:
		return q.input.ID
	}
}

func (q playerQuery) consumes(text string) bool {
	return q.draft != nil && *q.draft == text
}

func (q playerQuery) needsOwner(account string) bool {
	return q.draft != nil && !q.input.Self && (q.input.Name == "" || !strings.EqualFold(q.input.Name, account))
}

// Requests and their callbacks are started on the UI thread. Cancellation
// also invalidates a finished request whose callback is still in the queue.
type reportRequest struct {
	cancel context.CancelFunc
}

func (r *reportRequest) stop() {
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
}

func (r *reportRequest) start(parent context.Context) context.Context {
	r.stop()
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	return ctx
}

func (u *nativeUI) fetchReport(r *reportRequest, route string, p api.Input, done func(any, error)) {
	ctx := r.start(u.ctx)
	u.fetch(ctx, route, p, func(data any, err error) {
		if ctx.Err() != nil {
			return
		}
		r.stop()
		done(data, err)
	})
}

func (u *nativeUI) resetReports() {
	u.miniRole = ""
	u.avatar.clear()
	u.reportState.reset()
}

func (s *reportState) reset() {
	s.stopPreview()
	s.stopMiniSearch()
	s.playerReq.stop()
	s.listReq.stop()
	s.detailReq.stop()
	s.rowReq.stop()
	*s = reportState{reportPage: reportPage{mode: "sport", page: 1}}
}

func (s *reportState) setPlayer(profile *dashen.Profile, chain bool) {
	if s.profile == nil || s.profile.Player.ID != profile.Player.ID {
		if chain && s.profile != nil {
			s.stack = append(s.stack, s.reportPage)
			if len(s.stack) > 20 {
				s.stack = slices.Delete(s.stack, 0, 1)
			}
		} else {
			s.stack = nil
		}
		s.reportPage = reportPage{mode: "sport", page: 1}
	} else if s.profile.Season != profile.Season {
		// Keep the queue and navigation stack, never the old season's rows,
		// summary filters, pending detail markers or mini-window history.
		s.reportPage = reportPage{mode: s.mode, page: 1}
	}
	s.profile = profile
}

func (u *nativeUI) loadPlayer(p api.Input, chain, refresh bool) {
	p.Refresh = refresh
	p.Season = u.targetSeason()
	q := playerQuery{input: p, chain: chain}
	if refresh && u.profile != nil && p.ID == u.profile.Player.ID {
		q.input.Name = u.profile.Player.Name
		q.reload = u.targetList()
	}
	u.requestPlayer(q)
}

func (u *nativeUI) searchPlayer(p api.Input) {
	draft := u.query
	p.Season = u.targetSeason()
	u.requestPlayer(playerQuery{input: p, draft: &draft})
}

func (s *reportState) beginPlayer(q playerQuery) {
	s.stopPreview()
	s.applyRows()
	s.rememberPage()
	s.stopMiniSearch()
	s.listReq.stop()
	s.rowReq.stop()
	s.detailReq.stop()
	s.detailBusy = false
	s.listBusy, s.loading = q.reload.mode != "", q.reload
	s.loadingSeason = q.input.Season
	s.profileBusy, s.chainBusy, s.chainFailed = true, q.chain, false
	s.reportError, s.retry = "", nil
}

func reportFailure(label string, err error) string {
	// This restriction is on the signed-in account across players and seasons.
	if errors.Is(err, dashen.ErrActivity) {
		return dashen.ErrActivity.Error()
	}
	return label + " · " + err.Error()
}

func (u *nativeUI) requestPlayer(q playerQuery) {
	if !u.signedIn {
		u.openScan()
		return
	}
	if q.chain && (u.chainBusy || u.detail == nil) {
		return
	}
	u.beginPlayer(q)
	if q.input.Self && u.profile == nil {
		u.previewFirstPage("", u.mode)
	}
	u.redraw()
	finish := func(data any, err error) {
		u.profileBusy, u.chainBusy = false, false
		if err != nil {
			if !errors.Is(err, dashen.ErrNetwork) && !errors.Is(err, dashen.ErrBusy) {
				u.stopPreview()
			}
			if u.expired(err) {
				return
			}
			if u.listBusy {
				q.reload, u.listBusy = u.loading, false
			}
			u.chainFailed = q.chain
			u.reportError = reportFailure(q.name()+" · "+dashen.SeasonLabel(q.input.Season), err)
			q.input.Refresh = true
			u.retry = func() { u.requestPlayer(q) }
			u.redraw()
			u.fillMatchRows()
			return
		}
		// Changing players from a mini shortcut keeps the chosen queue.
		previousMode := u.mode
		u.setPlayer(data.(*dashen.Profile), q.chain)
		if u.a.mini && previousMode != "" {
			u.mode = previousMode
		}
		// An earlier request must not dismiss a newly opened scan or settings
		// panel, or erase a new query that the user has already started typing.
		if u.panel == "note" && u.profile.Player.ID != u.notePlayerID {
			u.closePanels()
		}
		if q.consumes(u.query) {
			u.clearQuery()
		}
		u.drawer = false
		target := u.targetList()
		u.loadMatches(target.mode, target.page, q.input.Refresh)
		u.refreshLibrary()
	}
	// A search submitted before login needs the account owner's identity for
	// shared-match authorization and the scoreboard, not the owner's match list.
	if u.profile == nil && q.needsOwner(u.account) {
		u.fetchReport(&u.playerReq, "profile", api.Input{Self: true}, func(data any, err error) {
			if err != nil || (q.input.ID != "" && data.(*dashen.Profile).Player.ID == q.input.ID) {
				finish(data, err)
				return
			}
			u.fetchReport(&u.playerReq, "profile", q.input, finish)
		})
		return
	}
	u.fetchReport(&u.playerReq, "profile", q.input, finish)
}

func (s *reportState) setMatches(mode string, page int, matches []dashen.Match) bool {
	s.rememberMiniPage(mode, page, matches)
	if page > 1 && len(matches) == 0 {
		s.end = true
		return false
	}
	if mode != s.mode || page != s.page {
		s.result, s.hero = "", ""
	}
	var previous []reportRow
	if s.mode == mode {
		previous = s.rows
	}
	if s.preview != nil && s.profile != nil && s.preview.profile.Player.ID == s.profile.Player.ID && s.preview.mode == mode && s.preview.page == page {
		previous = s.preview.rows
	}
	s.mode, s.page, s.end = mode, page, false
	s.rows = mergeRows(matches, previous)
	s.staged = nil
	return true
}

func (s *reportState) beginList(target matchTarget) bool {
	s.stopMiniSearch()
	// A refresh already has a profile request in flight. Change only its
	// destination, so the completion loads the final selection exactly once.
	if s.profileBusy && s.listBusy {
		s.loading = target
		return false
	}
	s.playerReq.stop()
	s.profileBusy = false
	s.rowReq.stop()
	s.dismissScore()
	s.reportError, s.retry = "", nil
	s.applyRows()
	s.rememberPage()
	s.listBusy, s.loading = true, target
	return true
}

func (u *nativeUI) loadMatches(mode string, page int, refresh bool) {
	if u.profile == nil || page < 1 {
		return
	}
	start := u.beginList(matchTarget{mode, page})
	if start {
		u.previewList(u.loading)
	}
	u.redraw()
	if !start {
		return
	}
	p := api.Input{ID: u.profile.Player.ID, Mode: mode, Season: u.season(), Page: page, Refresh: refresh}
	finish := func(data any, err error) {
		changed := u.mode != mode || u.page != page
		if u.preview != nil && !u.previewValid() {
			u.stopPreview()
		}
		u.listBusy = false
		if err != nil {
			if u.expired(err) {
				return
			}
			label := dashen.SeasonLabel(p.Season) + " " + modeLabel(mode)
			u.reportError = reportFailure(fmt.Sprintf("%s · 第 %d 页", label, page), err)
			u.retry = func() { u.loadMatches(mode, page, true) }
		} else if u.setMatches(mode, page, data.([]dashen.Match)) {
			if refresh && page <= len(u.older)+1 {
				u.markRecentRefresh(data.([]dashen.Match))
			}
			if changed && !u.a.mini {
				u.scroll = min(u.scroll, u.matchOffset)
			}
			for i := range u.rows {
				u.rows[i].forceRefresh = refresh && u.rows[i].pending
			}
		} else {
			u.toast("已经是最后一页")
		}
		if err == nil || len(u.rows) > 0 || (!errors.Is(err, dashen.ErrNetwork) && !errors.Is(err, dashen.ErrBusy)) {
			u.stopPreview()
		}
		u.redraw()
		if u.a.mini && err == nil {
			u.fillMiniMatches()
		} else {
			u.fillMatchRows()
		}
	}
	// The mini view always starts with the first page of matches. Refresh them
	// independently without losing the main window's selected page or filters.
	if u.a.mini && refresh && page > 1 {
		firstPage := p
		firstPage.Page = 1
		u.fetchReport(&u.listReq, "matches", firstPage, func(data any, err error) {
			if err != nil {
				finish(nil, err)
				return
			}
			matches := data.([]dashen.Match)
			u.rememberMiniPage(mode, 1, matches)
			u.markRecentRefresh(matches)
			u.redraw()
			u.fetchReport(&u.listReq, "matches", p, finish)
		})
		return
	}
	u.fetchReport(&u.listReq, "matches", p, finish)
}

func (s *reportState) finishRow(index int, stats dashen.RowStats, err error) {
	row := &s.rows[index]
	row.pending, row.failed = false, err != nil
	if err == nil {
		// Navigating away may pause the queue. Only a successful row or
		// detail response satisfies the refresh for this particular match.
		row.forceRefresh = false
		delete(s.recentRefresh, row.ID)
		if stats.FinalHit != "" {
			row.FinalHit = stats.FinalHit
		}
		row.party = stats.PartyNames
		if stats.PartyNames != nil {
			row.partyCount = len(stats.PartyNames)
		}
	} else if errors.Is(err, dashen.ErrBusy) || errors.Is(err, dashen.ErrNetwork) {
		// Stop the whole pass on throttling or network loss. A user refresh
		// creates a new set of pending rows.
		for i := range s.rows {
			if s.rows[i].pending {
				s.rows[i].pending, s.rows[i].failed = false, true
			}
		}
	}
}

// Commit a whole pass together. A repaint caused by hovering or scrolling
// must never reveal a partially filled column. Preserve completed reads when
// a user interrupts a pass to navigate or open the scoreboard.
func (s *reportState) applyRows() {
	for i, stats := range s.staged {
		s.finishRow(i, stats, nil)
	}
	s.staged = nil
}

func (u *nativeUI) fillMatchRows() {
	if u.a.mini || u.profile == nil || u.profileBusy || u.listBusy || u.detailBusy || u.detail != nil || u.rowReq.cancel != nil {
		return
	}
	index := -1
	for i, row := range u.rows {
		if _, done := u.staged[i]; row.pending && !done {
			index = i
			break
		}
	}
	if index < 0 {
		if len(u.staged) > 0 {
			u.applyRows()
			u.redraw()
		}
		return
	}
	u.rowIndex = index
	p := api.Input{ID: u.profile.Player.ID, Season: u.season(), Match: u.rows[index].ID, Refresh: u.rows[index].forceRefresh}
	u.fetchReport(&u.rowReq, "match-row", p, func(data any, err error) {
		if err != nil && u.expired(err) {
			return
		}
		if err != nil {
			u.applyRows()
			u.finishRow(index, dashen.RowStats{}, err)
			u.redraw()
		} else {
			if u.staged == nil {
				u.staged = make(map[int]dashen.RowStats)
			}
			u.staged[index], _ = data.(dashen.RowStats)
		}
		if u.detailBusy && u.detailIndex == index {
			u.applyRows()
			u.readDetail(index)
		} else {
			u.fillMatchRows()
		}
	})
}

func (u *nativeUI) showDetail(index int) {
	if u.a.mini || u.profile == nil || u.listBusy || index < 0 || index >= len(u.rows) || u.rows[index].ID == "" {
		return
	}
	u.detailReq.stop()
	u.detailBusy, u.detailIndex = true, index
	u.redraw()
	// Both routes use the same match cache. Let an in-flight read of this
	// row complete before requesting the roster.
	if u.rowReq.cancel == nil || u.rowIndex != index {
		u.readDetail(index)
	}
}

func reportPartyNames(p dashen.Participant, team []dashen.Participant) []string {
	var names []string
	for _, mate := range team {
		if mate.Name != "" && slices.Contains(p.PartyWith, mate.ID) {
			names = append(names, mate.Name)
		}
	}
	return names
}

func (s *reportState) setDetail(index int, info dashen.Detail) {
	s.applyRows()
	s.detail = &info
	s.sortKey, s.ascending, s.scoreScroll = "", false, 0
	delete(s.recentRefresh, info.ID)
	// A mini-window link can refer to an entirely different page.
	if index < 0 || index >= len(s.rows) || info.ID != "" && s.rows[index].ID != info.ID {
		return
	}
	for _, team := range [][]dashen.Participant{info.Team, info.Enemy} {
		for _, player := range team {
			if player.ID != s.profile.Player.ID {
				continue
			}
			stats := dashen.RowStats{FinalHit: player.FinalHit, PartyNames: reportPartyNames(player, team)}
			s.finishRow(index, stats, nil)
			return
		}
	}
}

func (u *nativeUI) readDetail(index int) {
	row := u.rows[index]
	u.fetchDetail(index, row.ID, row.forceRefresh)
}

func (u *nativeUI) fetchDetail(index int, id string, refresh bool) {
	p := api.Input{ID: u.profile.Player.ID, Season: u.season(), Match: id, Refresh: refresh}
	u.fetchReport(&u.detailReq, "detail", p, func(data any, err error) {
		u.detailBusy = false
		if err != nil {
			if u.expired(err) {
				return
			}
			u.toast(err.Error())
		} else {
			u.setDetail(index, data.(dashen.Detail))
		}
		u.redraw()
		u.fillMatchRows()
	})
}

func (s *reportState) dismissScore() {
	s.detailReq.stop()
	s.detailBusy = false
	s.detail = nil
	s.sortKey, s.ascending, s.scoreScroll = "", false, 0
	if s.chainBusy {
		s.playerReq.stop()
		s.chainBusy, s.profileBusy = false, false
	}
	if s.chainFailed {
		s.chainFailed = false
		s.reportError, s.retry = "", nil
	}
}

func (u *nativeUI) closeDetail() {
	u.dismissScore()
	u.redraw()
	u.fillMatchRows()
}

func (s *reportState) popPage(depth int) bool {
	if len(s.stack) == 0 {
		return false
	}
	if depth < 0 || depth >= len(s.stack) {
		depth = len(s.stack) - 1
	}
	page, stack := s.stack[depth], s.stack[:depth]
	clear(s.stack[depth:])
	s.reset()
	s.reportPage, s.stack = page, stack
	return true
}

func (u *nativeUI) restore(depth int) {
	if !u.popPage(depth) {
		return
	}
	u.closePanels()
	u.redraw()
	u.fillMatchRows()
}

func (u *nativeUI) syncMini() {
	if u.a.mini {
		u.rowReq.stop()
		u.applyRows()
		u.dismissScore()
		u.fillMiniMatches()
		return
	}
	u.stopMiniSearch()
	u.fillMatchRows()
}
