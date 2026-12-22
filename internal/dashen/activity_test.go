// SPDX-License-Identifier: GPL-3.0-only

package dashen_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/diagnostics"
)

func TestReportDenialClassification(t *testing.T) {
	const actual = `{"code":403,"errMsg":"游戏活跃不足，暂时无法查看他人战绩"}`
	for _, tc := range []struct {
		name string
		http int
		body string
		want error
	}{
		{"transport", 403, actual, dashen.ErrActivity},
		{"business", 200, actual, dashen.ErrActivity},
		{"alternate", 200, `{"code":"403","message":"拒绝访问","errMsg":"游戏活跃度不足，无法查看其他玩家战绩 private-value"}`, dashen.ErrActivity},
		{"no code", 403, `{"msg":"游戏活跃不足，暂时无法查看他人战绩"}`, dashen.ErrActivity},
		{"privacy", 403, `{"code":403,"errMsg":"对方生涯未公开"}`, dashen.ErrPrivate},
		{"unrelated", 403, `{"code":403,"errMsg":"活动奖励游戏活跃不足"}`, dashen.ErrPrivate},
		{"no data leak", 403, `{"code":0,"success":true,"data":{"bnetId":"17","customerToken":"private-value"}}`, dashen.ErrPrivate},
		{"do not clear login", 403, `{"code":401,"errMsg":"登录已过期 private-value"}`, dashen.ErrPrivate},
		{"no body", 403, "", dashen.ErrPrivate},
		{"proxy html", 403, "<html>游戏活跃不足，暂时无法查看他人战绩</html>", dashen.ErrPrivate},
		{"bounded", 403, strings.Repeat(" ", 8192) + actual, dashen.ErrPrivate},
		{"expired", 401, actual, dashen.ErrExpired},
		{"busy", 429, actual, dashen.ErrBusy},
		{"offline", 502, actual, dashen.ErrNetwork},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := dashen.New(account, wire(func(*http.Request) (*http.Response, error) {
				r, err := response(tc.body)
				r.StatusCode = tc.http
				return r, err
			}), dashen.NewCatalog())
			dir := t.TempDir()
			c.Journal = diagnostics.Open(dir)
			_, err := c.Profile(t.Context(), "", "模拟玩家#5678", true)
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private-value") {
				t.Fatalf("unexpected outcome %v", err)
			}
			if c.HasPlayer("17") {
				t.Error("non-200 data accepted")
			}
			entries := diagnostics.Open(dir).Recent()
			if len(entries) != 1 || entries[0].Result != dashen.Outcome(tc.want) || entries[0].HTTP != tc.http {
				t.Fatalf("wrong log event %+v", entries)
			}
			if tc.want == dashen.ErrActivity && (strings.Contains(err.Error(), "生涯") || strings.Contains(err.Error(), "登录")) {
				t.Fatal("viewer restriction misattributed to the target or login")
			}
		})
	}
}
