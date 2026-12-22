// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"slices"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

const miniMatchCount = 3

// Keep only the first three pages for this player and mode. A nil older
// page is unread; an empty one marks the end of the server's history.
func (p *reportPage) rememberMiniPage(mode string, page int, matches []dashen.Match) {
	if page == 1 || p.recentMode != mode {
		p.recent, p.recentMode = nil, mode
		clear(p.older[:])
		p.recentRefresh = nil
	}
	if page == 1 {
		p.recent = matches
		return
	}
	if page >= 2 && page <= len(p.older)+1 {
		if matches == nil {
			matches = []dashen.Match{}
		}
		p.older[page-2] = matches
	}
}

// A non-nil map denotes a manual refresh. Honor it on later list reads and
// the first explicit opening of each match, even across a page change.
func (p *reportPage) markRecentRefresh(matches []dashen.Match) {
	if p.recentRefresh == nil {
		p.recentRefresh = make(map[string]bool)
	}
	for _, m := range matches {
		if m.ID != "" {
			p.recentRefresh[m.ID] = true
		}
	}
}

// The API returns newest first. Filter before limiting, and never merge
// missing IDs: they can represent different matches, but cannot be opened.
func (p *reportPage) recentForRole(role string) (rows []dashen.Match, next int, limited bool) {
	seen := make(map[string]bool)
	pages := [...][]dashen.Match{p.recent, p.older[0], p.older[1]}
	for i, page := range pages {
		if i > 0 && page == nil {
			return rows, i + 1, false
		}
		if len(page) == 0 {
			return rows, 0, false
		}
		added, known := false, false
		for _, m := range page {
			if m.ID != "" {
				if seen[m.ID] {
					continue
				}
				seen[m.ID] = true
			}
			added = true
			if m.RoleType != "" {
				known = true
			}
			if role != "" && m.RoleType != role {
				continue
			}
			rows = append(rows, m)
			if len(rows) == miniMatchCount {
				return rows, 0, false
			}
		}
		if role == "" || !added {
			return rows, 0, false
		}
		// Without a single role on a full page, asking for more of the same
		// cannot reliably identify the selected role. Still use pages on hand.
		if !known && (i+1 == len(pages) || pages[i+1] == nil) {
			return rows, 0, true
		}
	}
	return rows, 0, true
}

func (u *nativeUI) miniMatches() []dashen.Match {
	return u.miniRoleMatches(u.miniRole)
}

func (u *nativeUI) miniRoleMatches(role string) []dashen.Match {
	if u.recentMode != u.targetMode() {
		return nil
	}
	rows, _, _ := u.recentForRole(role)
	return rows
}

func (s *reportState) stopMiniSearch() {
	s.miniReq.stop()
	s.miniSearching, s.miniLimited, s.miniMoreError = false, false, ""
}

// Each choice invalidates the previous callback. Additional list reads are
// sequential, never touch the main list and never index unrequested rosters.
func (u *nativeUI) fillMiniMatches() {
	u.stopMiniSearch()
	u.redraw()
	if !u.a.mini || u.a.minimized || !shown(u.a.hwnd) || u.profile == nil || u.listBusy || u.profileBusy || u.recentMode != u.mode || u.miniRole == "" {
		return
	}
	_, page, limited := u.recentForRole(u.miniRole)
	u.miniLimited = limited
	if page == 0 {
		return
	}
	u.miniSearching = true
	p := api.Input{ID: u.profile.Player.ID, Mode: u.mode, Season: u.season(), Page: page, Refresh: u.recentRefresh != nil}
	u.fetchReport(&u.miniReq, "matches", p, func(data any, err error) {
		u.miniSearching = false
		if err != nil {
			if !u.expired(err) {
				u.miniMoreError = reportFailure(fmt.Sprintf("%s第 %d 页", modeLabel(p.Mode), p.Page), err)
				u.redraw()
			}
			return
		}
		matches := data.([]dashen.Match)
		u.rememberMiniPage(p.Mode, p.Page, matches)
		if p.Refresh {
			u.markRecentRefresh(matches)
		}
		u.fillMiniMatches()
	})
}

func (u *nativeUI) openMiniMatch(id string) {
	if !u.a.mini || id == "" || u.profile == nil || u.profileBusy || u.listBusy ||
		!slices.ContainsFunc(u.miniMatches(), func(m dashen.Match) bool { return m.ID == id }) {
		return
	}
	index := slices.IndexFunc(u.rows, func(row reportRow) bool { return row.ID == id })
	refresh := u.recentRefresh[id] || index >= 0 && u.rows[index].forceRefresh
	// Reserve the detail before switching the HWND. Otherwise syncMini would
	// start a competing row read as soon as the main window is shown.
	u.detailBusy, u.detailIndex = true, index
	u.a.show(false)
	u.fetchDetail(index, id, refresh)
}
