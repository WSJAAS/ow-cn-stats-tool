// SPDX-License-Identifier: GPL-3.0-only

package api_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

func TestPeerActivityRestrictedAtSummary(t *testing.T) {
	s, _ := archiveServer(t, responder(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/customer/queryCountInfo") && r.URL.Query().Get("token") == "mate-token" {
			return reply(`{"code":"403","errMsg":"游戏活跃不足，暂时无法查看他人战绩"}`)
		}
		return archiveWire(r)
	}))
	callArchive(t, s, "profile", api.Input{Self: true})
	callArchive(t, s, "detail", api.Input{ID: "100", Match: "b"})
	value, err := s.Call(t.Context(), "profile", api.Input{Name: "队友#5678"})
	if !errors.Is(err, dashen.ErrActivity) || value != nil || s.Session()["signedIn"] != true {
		t.Fatalf("restricted summary looked like a complete player or a logout: %v", err)
	}
}

// A denied peer card must not invalidate the saved login, replace the viewer
// or hide a scoreboard that the account was allowed to read.
func TestPeerActivityRestriction(t *testing.T) {
	denied := true
	cardRequests := 0
	s, _ := archiveServer(t, responder(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/customer/queryCard") {
			cardRequests++
			if denied {
				resp, err := reply(`{"code":403,"errMsg":"游戏活跃不足，暂时无法查看他人战绩"}`)
				resp.StatusCode = http.StatusForbidden
				return resp, err
			}
		}
		return archiveWire(r)
	}))
	callArchive(t, s, "profile", api.Input{Self: true})
	callArchive(t, s, "detail", api.Input{ID: "100", Match: "b"})
	h := s.Handler(origin, secret, nil)
	w := request(h, "profile", origin, secret, `{"id":"200","season":"24"}`)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "当前账号游戏活跃不足") || strings.Contains(w.Body.String(), "生涯") {
		t.Fatalf("unexpected peer response %d %s", w.Code, w.Body.String())
	}
	if cardRequests != 1 || s.Session()["signedIn"] != true {
		t.Fatalf("unexpected retry or logout: card requests=%d", cardRequests)
	}
	log := s.Log.Recent()[0]
	if log.Step != "card" || log.Result != "activity" || log.HTTP != 403 || log.Code != 403 {
		t.Errorf("wrong diagnostic event %+v", log)
	}
	self := callArchive(t, s, "profile", api.Input{Self: true}).(*dashen.Profile)
	game := callArchive(t, s, "detail", api.Input{ID: "100", Match: "b"}).(dashen.Detail)
	if self.Player.ID != "100" || len(game.Team) != 2 {
		t.Fatal("lost access to own reports")
	}
	denied = false
	peer := callArchive(t, s, "profile", api.Input{ID: "200", Refresh: true}).(*dashen.Profile)
	if peer.Player.ID != "200" || cardRequests != 2 {
		t.Fatal("temporary restriction survived a new query")
	}
}
