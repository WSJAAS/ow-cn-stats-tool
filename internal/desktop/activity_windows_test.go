// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/diagnostics"
)

func TestPlayerRestrictionMessage(t *testing.T) {
	if got := reportFailure("模拟玩家#1234 · S24", dashen.ErrActivity); got != dashen.ErrActivity.Error() || strings.Contains(got, "生涯") {
		t.Fatal(got)
	}
	if got := reportFailure("目标", dashen.ErrPrivate); !strings.HasPrefix(got, "目标 · ") {
		t.Fatal("player-specific error lost its context")
	}
	entry := diagnostics.Entry{Step: "card", Result: "activity", Code: 403, HTTP: 403}
	if logColumns(entry)[2] != "游戏活跃不足" || !includeLog(entry, "issue", "") || !includeLog(entry, "stats", "") {
		t.Fatal("activity missing from log filters")
	}
}

type activityReports struct{ denied atomic.Bool }

func (r *activityReports) RoundTrip(req *http.Request) (*http.Response, error) {
	if r.denied.Load() && strings.HasSuffix(req.URL.Path, "/customer/queryCard") {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(`{"code":403,"errMsg":"游戏活跃不足，暂时无法查看他人战绩"}`))}, nil
	}
	return (mockReports{}).RoundTrip(req)
}

func TestWin32PeerRestriction(t *testing.T) {
	wire := &activityReports{}
	wire.denied.Store(true)
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if e := nativeWait(a, "home", func(u *nativeUI) bool { return u.edits["query"] != nil }); e != nil {
			return e
		}
		if e := click("manual"); e != nil {
			return e
		}
		if e := nativeWait(a, "manual login", func(u *nativeUI) bool { return u.edits["role"] != nil && u.edits["token"] != nil }); e != nil {
			return e
		}
		if e := onUI(a, func() error {
			u.setValue("role", "12345")
			u.setValue("token", "fixture")
			return nativeClick(u, "loginSubmit")
		}); e != nil {
			return e
		}
		if e := nativeWait(a, "owner", func(u *nativeUI) bool { return len(u.rows) == 9 && u.profile != nil }); e != nil {
			return e
		}
		if e := click("detail-0"); e != nil {
			return e
		}
		if e := nativeWait(a, "scoreboard", func(u *nativeUI) bool { return u.detail != nil && len(u.detail.Team) == 5 }); e != nil {
			return e
		}
		if e := click("chain-45678"); e != nil {
			return e
		}
		if e := nativeWait(a, "peer restriction", func(u *nativeUI) bool { return u.chainFailed && !u.profileBusy }); e != nil {
			return e
		}
		if e := onUI(a, func() error {
			if !u.signedIn || u.detail == nil || u.profile.Player.ID != "12345" || u.reportError != dashen.ErrActivity.Error() || len(u.stack) != 0 {
				return errors.New("restriction cleared the scoreboard, login, or named the wrong player")
			}
			return nativeShot(u, "peer-activity")
		}); e != nil {
			return e
		}
		wire.denied.Store(false)
		if e := click("retryDetail"); e != nil {
			return e
		}
		return nativeWait(a, "permission restored", func(u *nativeUI) bool {
			return u.profile != nil && u.profile.Player.ID == "45678" && u.reportError == "" && !u.chainFailed && !u.listBusy
		})
	})
}
