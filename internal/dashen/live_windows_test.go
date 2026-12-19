package dashen_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/resolver"
)

// Explicit opt-in only. Keep credentials in memory, restrict the transport to
// the production report host and report only field presence, counts and stages.
func TestAuthorizedAccount(t *testing.T) {
	if os.Getenv("OW_TEST_ACCOUNT") != "1" {
		t.Skip("需要本人在应用内授权后明确联测")
	}
	root := filepath.Join("..", "..", "dist", "data")
	c, err := auth.Load(filepath.Join(root, "credential.dat"))
	if err != nil {
		t.Fatal("应用当前会话不可读")
	}
	m := dashen.NewCatalog()
	api := dashen.New(c, wire(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "datamsapi.ds.163.com" {
			t.Fatal("测试主机错误")
		}
		return http.DefaultTransport.RoundTrip(r)
	}), m)
	ctx := context.Background()
	name, e := api.Validate(ctx)
	if e != nil {
		t.Fatal("本人验证", dashen.Outcome(e))
	}
	q, e := resolver.Parse(name)
	if e != nil || len(q.Tags) != 1 {
		t.Fatal("未取得完整本人战网名")
	}
	t.Logf("标准化是否改变本人名称=%t", q.Tags[0] != name)
	profile, e := api.Self(ctx, false)
	if e != nil {
		t.Fatal("本人资料", dashen.Outcome(e))
	}
	t.Logf("本人ID一致=%t 角色=%d 英雄=%d", profile.Player.ID == c.Role, len(profile.Roles), len(profile.Heroes))
	for _, mode := range []string{"sport", "leisure"} {
		rows, e := api.Matches(ctx, profile.Player.ID, mode, 1, false)
		if e != nil {
			t.Error(mode, dashen.Outcome(e))
			continue
		}
		t.Logf("%s 对局数=%d", mode, len(rows))
		if len(rows) > 0 {
			info, e := api.Detail(ctx, profile.Player.ID, rows[0].ID, false)
			if e != nil {
				t.Error("单局", dashen.Outcome(e))
				continue
			}
			hits, linked, self := 0, 0, 0
			for _, side := range [][]dashen.Participant{info.Team, info.Enemy} {
				for _, p := range side {
					if p.FinalHit != "" {
						hits++
					}
					if len(p.PartyWith) > 0 {
						linked++
					}
					if p.ID == profile.Player.ID {
						self++
					}
				}
			}
			t.Logf("%s 单局人数=%d+%d 本人匹配=%d 最后一击有值=%d 有同队关联=%d", mode, len(info.Team), len(info.Enemy), self, hits, linked)
			if self != 1 || hits == 0 {
				t.Error("该局未能唯一识别本人或未取得最后一击")
			}
		}
	}
}
