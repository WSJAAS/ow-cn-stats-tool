package dashen_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/diagnostics"
	"strings"
	"testing"
)

type wire func(*http.Request) (*http.Response, error)

func (w wire) RoundTrip(r *http.Request) (*http.Response, error) { return w(r) }
func response(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

var account = auth.Credential{Role: "2345678", Token: "login-value", Name: "星河#1200"}

func TestPlayerProfileAndDetail(t *testing.T) {
	calls := 0
	api := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "datamsapi.ds.163.com" || r.Header.Get("GL-Bigdata-Auth-Token") != account.Token || r.Header.Get("GL-Bigdata-Role-Id") != account.Role {
			t.Error("凭据或主机错误")
		}
		path := strings.TrimPrefix(r.URL.Path, "/v1/a19ld5tool/")
		q := r.URL.Query()
		if strings.HasPrefix(path, "customer/") && q.Get("token") != "opaque-1" {
			t.Error("查询令牌不匹配")
		}
		switch path {
		case "searchBnetAccount":
			var p map[string]any
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&p) != nil || p["name"] != "星河#1200" || p["token"] != account.Token {
				t.Error("战网名称错误")
			}
			return response(`{"code":0,"data":{"bnetId":9007199254740993,"name":"星河#1200","customerToken":"opaque-1"}}`)
		case "customer/queryCard":
			return response(`{"code":0,"data":{"bnetId":"9007199254740993","name":"星河#1200","title":"先锋","level":0,"customerToken":"opaque-1"}}`)
		case "customer/queryCountInfo":
			if q.Get("gameMode") != "sport" {
				t.Error("错误模式")
			}
			return response(`{"code":0,"data":{"guideCountData":[{"roleType":"healer","lastRankInfo":{"rank_name":"Emerald","rank_sub_tier":3},"maxRankInfo":{"rankName":"Champion","rankSubTier":5},"matchSum":10,"winRate":"50.00","kda":"3.2"}],"presetsHeroUseSummaryList":[{"heroGuid":"207165582859042820","matchSum":8}],"presetsSummaryData":{"winRate":"50.0"}}}`)
		case "customer/queryMatchList":
			if q.Get("page") != "1" || q.Get("gameMode") != "leisure" {
				t.Error("分页或模式错误")
			}
			return response(`{"code":0,"data":[{"matchId":"abc","matchRet":-1,"kill":0,"mapGuid":"576460752303423700"}]}`)
		case "customer/queryMatchInfo":
			if q.Get("matchId") != "abc" {
				t.Error("场次错误")
			}
			return response(`{"code":0,"data":{"teamBanHeroGuids":["207165582859042820"],"teammateList":[
				{"bnetId":9007199254740993,"name":"星河#1200","customerToken":"opaque-1","finalHit":0,"friendBnetIds":["745",0,9007199254740993,"999999"]},
				{"bnetId":"234","name":"友方#2222","friendBnetIds":[9007199254740993,"9007199254740993","345"],"finalHit":"7"},
				{"bnetId":"345","name":"路人#2222","friendBnetIds":[]}
			],"enemyList":[{"name":"星云#7788","bnetId":"745","customerToken":"enemy-secret","damageTaken":0,"finalHit":4,"friendBnetIds":["234"]}]}}`)
		}
		t.Error("意外请求", path)
		return response("{}")
	}), dashen.NewCatalog())
	ctx := context.Background()
	profile, e := api.Profile(ctx, "", "星河#1200", false)
	if e != nil {
		t.Fatal(e)
	}
	if profile.Player.ID != "9007199254740993" || profile.Title != "先锋" || profile.Roles[0].Current != "翡翠 3" || profile.Roles[0].Peak != "英杰 5" || profile.Heroes[0].Name != "天使" {
		t.Fatalf("%+v", profile)
	}
	rows, e := api.Matches(ctx, profile.Player.ID, "leisure", 1, false)
	if e != nil || len(rows) != 1 || rows[0].Map != "国王大道" || rows[0].Result != "负" || rows[0].Kill != "0" || rows[0].Assist != "" {
		t.Fatal(rows, e)
	}
	fields, e := api.MatchRow(ctx, profile.Player.ID, "abc", false)
	if e != nil || fields.FinalHit != "0" || strings.Join(fields.PartyNames, ",") != "友方#2222" {
		t.Fatal("列表应按本人 ID 取零次最后一击与直接开黑队友", fields, e)
	}
	if api.HasPlayer("745") {
		t.Fatal("后台读取列表不应登记未点开对局的玩家令牌")
	}
	info, e := api.Detail(ctx, profile.Player.ID, "abc", false)
	if e != nil || len(info.Enemy) != 1 || info.Enemy[0].ID != "745" || info.Bans[0] != "天使" {
		t.Fatal(info, e)
	}
	if !api.HasPlayer("745") || calls != 5 {
		t.Fatal("打开记分板应复用同局缓存并允许继续查询玩家")
	}
	if len(info.Team) != 3 || info.Team[0].FinalHit != "0" || info.Team[1].FinalHit != "7" || info.Team[2].FinalHit != "" || info.Enemy[0].FinalHit != "4" {
		t.Fatal("最后一击需区分数字、字符串、零与缺失")
	}
	if strings.Join(info.Team[0].PartyWith, ",") != "234" || strings.Join(info.Team[1].PartyWith, ",") != "9007199254740993,345" || len(info.Enemy[0].PartyWith) != 0 {
		t.Fatal("只接纳同队直接关系，去重并兼容单向记录")
	}
	_, e = api.Detail(ctx, profile.Player.ID, "abc", false)
	if e != nil || calls != 5 {
		t.Fatal("重复请求未缓存", calls, e)
	}
	out, _ := json.Marshal([]any{profile, rows, info})
	for _, s := range []string{"opaque-1", "enemy-secret", account.Token, account.Role, "customerToken", "friendBnetIds", "999999"} {
		if strings.Contains(string(out), s) {
			t.Error("返回中含敏感值")
		}
	}
}

func TestCancelledReadIsNotOffline(t *testing.T) {
	client := dashen.New(account, wire(func(*http.Request) (*http.Response, error) {
		t.Fatal("取消后不应请求上游")
		return nil, nil
	}), dashen.NewCatalog())
	client.Journal = diagnostics.Open(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = client.Self(ctx, true)
	entries := client.Journal.Recent()
	if len(entries) != 1 || entries[0].Result != "cancelled" {
		t.Fatal("取消读取被误判为网络故障", entries)
	}
}

func TestNetworkAndAuth(t *testing.T) {
	for _, tc := range []struct {
		body string
		want error
	}{
		{"", dashen.ErrNetwork}, {`{"code":401,"message":"login-value"}`, dashen.ErrExpired}, {`{"code":429}`, dashen.ErrBusy}, {`{"code":403,"msg":"无权查询"}`, dashen.ErrPrivate}, {`{"code":0,"data":null}`, dashen.ErrSearch}, {"bad", dashen.ErrFormat},
	} {
		api := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
			if tc.body == "" {
				return nil, errors.New("offline login-value")
			}
			return response(tc.body)
		}), dashen.NewCatalog())
		_, e := api.Profile(context.Background(), "", account.Name, false)
		if !errors.Is(e, tc.want) || strings.Contains(e.Error(), account.Token) {
			t.Errorf("得到 %v，期望 %v", e, tc.want)
		}
	}
}

func TestSelfUsesAccountCardWhenNameSearchIsEmpty(t *testing.T) {
	api := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/a19ld5tool/queryCard":
			q := r.URL.Query()
			if q.Get("token") != account.Token || q.Get("roleId") != account.Role || q.Get("server") != "1" {
				t.Fatal("本人卡片必须使用账号授权")
			}
			return response(`{"code":0,"success":true,"data":{"name":"星河#1200","bnetId":2345678,"customerToken":"owner-1"}}`)
		case "/v1/a19ld5tool/customer/queryCountInfo":
			if r.URL.Query().Get("token") != "owner-1" {
				t.Fatal("统计必须用本人卡片的查询授权")
			}
			return response(`{"code":0,"data":{"guideCountData":[{"roleType":"tank","winRate":"0.00"}]}}`)
		default:
			t.Fatal("查本人没有理由调用昵称搜索")
		}
		return response("{}")
	}), dashen.NewCatalog())
	p, e := api.Self(context.Background(), true)
	if e != nil || p.Player.Name != account.Name || len(p.Roles) != 1 || p.Roles[0].Win != "0.00" {
		t.Fatal("无法从本人卡片读取战绩", e)
	}
}
