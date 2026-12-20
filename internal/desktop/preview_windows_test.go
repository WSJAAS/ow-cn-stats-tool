// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"net/http"
	"path"
	"slices"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

func TestReportPageReuseAndIsolation(t *testing.T) {
	var u nativeUI
	u.setPlayer(reportProfile("one"), false)
	u.setMatches("sport", 1, []dashen.Match{{ID: "10"}, {ID: "11"}})
	u.staged = map[int]dashen.RowStats{0: {FinalHit: "0", PartyNames: []string{"mate"}}, 1: {FinalHit: "8"}}
	if u.rows[0].FinalHit != "" || !u.rows[1].pending {
		t.Fatal("staged fields became visible before commit")
	}
	u.beginList(matchTarget{"leisure", 1})
	u.setMatches("leisure", 1, []dashen.Match{{ID: "10"}})
	if u.rows[0].FinalHit != "" || !u.rows[0].pending {
		t.Fatal("leaked competitive row into leisure")
	}
	u.beginList(matchTarget{"sport", 1})
	u.previewList(u.loading)
	if u.preview == nil || u.preview.rows[0].FinalHit != "0" || u.mode != "leisure" {
		t.Fatal("cached view not available independently of current mode")
	}
	u.setMatches("sport", 1, []dashen.Match{{ID: "new"}, {ID: "10"}, {ID: "11", Stats: dashen.Stats{FinalHit: "9"}}})
	u.stopPreview()
	if !u.rows[0].pending || u.rows[1].pending || u.rows[1].FinalHit != "0" || !slices.Equal(u.rows[1].party, []string{"mate"}) || u.rows[2].FinalHit != "9" {
		t.Fatalf("incorrect merge: %+v", u.rows)
	}
	u.setPlayer(reportProfile("two"), false)
	u.setMatches("sport", 1, []dashen.Match{{ID: "10"}})
	if u.rows[0].FinalHit != "" || !u.rows[0].pending {
		t.Fatal("match data leaked across players")
	}
	u.reset()
	if len(u.known) != 0 || u.preview != nil {
		t.Fatal("session change retained previews")
	}
}

type heldReports struct {
	hold  atomic.Bool
	wait  chan struct{}
	reads atomic.Int32
}

func (r *heldReports) RoundTrip(req *http.Request) (*http.Response, error) {
	switch path.Base(req.URL.Path) {
	case "queryMatchInfo":
		r.reads.Add(1)
	case "queryCard":
		if r.hold.Load() {
			select {
			case <-r.wait:
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}
	}
	return mockReports{}.RoundTrip(req)
}

func TestWin32ImmediateReport(t *testing.T) {
	wire := &heldReports{wait: make(chan struct{})}
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		if _, err := a.backend.Call(t.Context(), "login", api.Input{Role: "12345", Token: "fixture"}); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.afterLogin(); return nil }); err != nil {
			return err
		}
		complete := func(u *nativeUI) bool {
			return !u.profileBusy && !u.listBusy && len(u.rows) == 9 && !slices.ContainsFunc(u.rows, func(r reportRow) bool { return r.pending })
		}
		if err := nativeWait(a, "first complete report", complete); err != nil {
			return err
		}
		before := wire.reads.Load()
		if err := onUI(a, func() error { u.refresh(); return nil }); err != nil {
			return err
		}
		if err := nativeWait(a, "reused completed rows", complete); err != nil {
			return err
		}
		if wire.reads.Load() != before || before != 9 {
			return errors.New("refresh fetched old rows again")
		}
		wire.hold.Store(true)
		if err := onUI(a, func() error { u.resetReports(); u.loadPlayer(api.Input{Self: true}, false, true); return nil }); err != nil {
			return err
		}
		if err := nativeWait(a, "local rows while network is blocked", func(u *nativeUI) bool {
			return u.profileBusy && u.profile == nil && u.previewValid() && len(u.preview.rows) == 9 && u.preview.rows[0].FinalHit == "0" && u.preview.rows[0].partyCount == 1
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if slices.ContainsFunc(u.hits, func(t target) bool { return t.id == "saveArchive" || (t.id == "detail-0" && t.run != nil) }) {
				return errors.New("archive preview accepted a live action")
			}
			return nativeShot(u, "instant-report")
		}); err != nil {
			return err
		}
		close(wire.wait)
		if err := nativeWait(a, "online list replaced preview", func(u *nativeUI) bool {
			return u.profile != nil && u.preview == nil && len(u.rows) == 9 && u.rows[0].FinalHit == "0" && u.rows[0].partyCount == 1
		}); err != nil {
			return err
		}
		return nil
	})
}
