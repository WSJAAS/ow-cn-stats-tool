// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"slices"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
)

// Pages in RAM are scoped to one login. They never contain raw responses,
// player access tokens or rosters, and are dropped on reset.
type knownPage struct {
	player, season string
	target         matchTarget
	rows           []reportRow
}

type reportPreview struct {
	reportPage
	stamp context.Context // only a disk preview depends on the archive generation
}

func (s *reportState) rememberPage() {
	if s.profile == nil || len(s.rows) == 0 {
		return
	}
	id, target := s.profile.Player.ID, matchTarget{s.mode, s.page}
	s.known = slices.DeleteFunc(s.known, func(p knownPage) bool { return p.player == id && p.season == s.season() && p.target == target })
	if len(s.known) >= 8 {
		s.known = slices.Delete(s.known, 0, 1)
	}
	s.known = append(s.known, knownPage{id, s.season(), target, slices.Clone(s.rows)})
}

func (s *reportState) stopPreview() {
	s.previewReq.stop()
	s.preview = nil
}

func localReport(page archive.Page, mode string, stamp context.Context) *reportPreview {
	p := &reportPreview{stamp: stamp}
	p.profile = &page.Profile
	p.mode, p.recentMode, p.page = mode, mode, 1
	for _, m := range page.Matches {
		if m.Mode != mode {
			continue
		}
		r := reportRow{Match: m.Match, pending: true}
		if m.PartyCount != nil {
			r.partyCount = *m.PartyCount
		}
		p.rows = append(p.rows, r)
		p.recent = append(p.recent, m.Match)
	}
	return p
}

// Start the local read alongside the network call. A late read cannot
// replace a newer player, a completed list or a deleted archive.
func (u *nativeUI) previewFirstPage(id, mode string) {
	a := u.a
	if a.prefs.DisableArchive || !u.signedIn {
		return
	}
	ctx := a.backend.ArchiveContext(u.previewReq.start(u.ctx))
	season := u.season()
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		data, ok := a.backend.ReportPreviewForSeason(ctx, id, mode, season)
		if !ok || ctx.Err() != nil || (id != "" && len(data.Matches) == 0) {
			return
		}
		a.post(func() {
			if a.quitting || !a.backend.ReportPreviewCurrent(ctx) || !u.signedIn || u.targetMode() != mode || u.season() != season {
				return
			}
			if u.profile != nil && u.profile.Player.ID != data.Profile.Player.ID {
				return
			}
			u.preview = localReport(data, mode, ctx)
			if u.profile != nil {
				u.preview.profile = u.profile
			}
			u.redraw()
		})
	}()
}

func (u *nativeUI) previewList(target matchTarget) {
	id := u.profile.Player.ID
	if len(u.rows) != 0 && u.mode == target.mode && u.page == target.page {
		u.stopPreview()
		return
	}
	if p := u.preview; p != nil && p.profile.Player.ID == id && p.season() == u.season() && p.mode == target.mode && p.page == target.page {
		p.profile = u.profile
		return
	}
	u.stopPreview()
	for _, p := range u.known {
		if p.player != id || p.season != u.season() || p.target != target {
			continue
		}
		v := &reportPreview{}
		v.profile, v.rows, v.mode, v.page = u.profile, p.rows, target.mode, target.page
		if target.page == 1 {
			v.recentMode = target.mode
			for _, row := range p.rows {
				v.recent = append(v.recent, row.Match)
			}
		}
		u.preview = v
		return
	}
	if target.page == 1 {
		u.previewFirstPage(id, target.mode)
	}
}

func (u *nativeUI) previewValid() bool {
	p := u.preview
	return p != nil && (p.stamp == nil || u.a.backend.ReportPreviewCurrent(p.stamp))
}

// Use the existing report painter without installing historical rows as the
// active online page. The toolbar remains available during this read-only view.
func (u *nativeUI) drawWithPreview(w, h int) {
	if u.panel != "" || u.detail != nil || !u.previewValid() {
		u.layout(w, h)
		return
	}
	actual := u.reportPage
	u.reportPage = u.preview.reportPage
	u.previewing = true
	u.scroll = actual.scroll
	u.layout(w, h)
	u.reportPage = actual
}

// Match results are immutable. Keep known supplemental fields when a list is
// refreshed or shifts by a few matches. Always prefer a value on the new list.
func mergeRows(matches []dashen.Match, previous []reportRow) []reportRow {
	byID := make(map[string]reportRow, len(previous))
	for _, r := range previous {
		if r.ID != "" {
			byID[r.ID] = r
		}
	}
	rows := make([]reportRow, len(matches))
	for i, m := range matches {
		row := reportRow{Match: m, pending: m.ID != ""}
		if old, ok := byID[m.ID]; ok {
			if row.FinalHit == "" {
				row.FinalHit = old.FinalHit
			}
			row.party, row.partyCount = old.party, old.partyCount
			row.pending = old.pending || old.failed
		}
		rows[i] = row
	}
	return rows
}
