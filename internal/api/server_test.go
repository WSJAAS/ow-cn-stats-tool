package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type responder func(r *http.Request) (*http.Response, error)

func (f responder) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(v string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(v))}, nil
}

const origin = "http://127.0.0.1:52918"
const secret = "unique-launch-key"

func server(t *testing.T, dir string, wire http.RoundTripper) *api.Server {
	t.Helper()
	db, e := store.Open(filepath.Join(dir, "stats.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return api.New(dir, db, dashen.NewCatalog(), wire, func(ctx context.Context, action string, s config.Settings) error { return nil })
}
func request(h http.Handler, action, src, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", origin+"/api/"+action, strings.NewReader(body))
	r.Header.Set("Origin", src)
	r.Header.Set("X-App-Token", key)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestRejectCrossSite(t *testing.T) {
	s := server(t, t.TempDir(), nil)
	h := s.Handler(origin, secret, nil)
	for _, v := range []struct {
		src, key string
		code     int
	}{
		{origin, "", 401}, {origin, "wrong", 401}, {"https://ds.163.com", secret, 403}, {"", secret, 403}, {origin, secret, 200},
	} {
		if w := request(h, "status", v.src, v.key, "{}"); w.Code != v.code {
			t.Error(w.Code, w.Body.String())
		}
	}
}
func TestOfflineRestoreExpireAndSignOut(t *testing.T) {
	var state atomic.Int32
	dir := t.TempDir()
	wire := responder(func(r *http.Request) (*http.Response, error) {
		switch state.Load() {
		case 1:
			return nil, io.ErrUnexpectedEOF
		case 2:
			return reply(`{"code":401,"msg":"expired"}`)
		}
		if r.Header.Get("GL-Bigdata-Auth-Token") != "valid-private" {
			return reply(`{"code":401}`)
		}
		switch filepath.Base(r.URL.Path) {
		case "getReport":
			return reply(`{"code":0,"data":{"user":{"name":"星河#1234"}}}`)
		case "searchBnetAccount":
			return reply(`{"code":0,"data":{"bnetId":"987","name":"星河#1234","customerToken":"secret-value"}}`)
		case "queryCard":
			if r.URL.Query().Get("token") == "secret-enemy" {
				return reply(`{"code":0,"data":{"bnetId":"654","name":"小蓝#2222"}}`)
			}
			return reply(`{"code":0,"data":{"bnetId":"987","name":"星河#1234","customerToken":"secret-value"}}`)
		case "queryCountInfo":
			return reply(`{"code":0,"data":{"guideCountData":[]}}`)
		case "queryMatchList":
			return reply(`{"code":0,"data":[]}`)
		case "queryMatchInfo":
			return reply(`{"code":0,"data":{"teammateList":[{"name":"星河#1234","bnetId":"987","finalHit":11}],"enemyList":[{"name":"小蓝#2222","bnetId":"654","finalHit":3,"customerToken":"secret-enemy"}]}}`)
		}
		t.Error("错误的请求路径")
		return reply("{}")
	})
	h := server(t, dir, wire).Handler(origin, secret, nil)
	call := func(path, body string, code int, contains string) {
		t.Helper()
		w := request(h, path, origin, secret, body)
		s := w.Body.String()
		if w.Code != code || !strings.Contains(s, contains) || strings.Contains(s, "private") || strings.Contains(s, "secret-") || strings.Contains(s, "476543") {
			t.Errorf("%s: %d %s", path, w.Code, s)
		}
	}
	call("login", `{"role":"476543","token":"valid-private"}`, 200, "星河#1234")
	call("login", `{"role":"476543","token":"invalid-private"}`, 422, "失效")
	call("status", "{}", 200, `"signedIn":true`)
	call("profile", `{"self":true}`, 200, "星河#1234")
	call("profile", `{"name":"星河#1234"}`, 200, "星河#1234")
	call("matches", `{"id":"987","mode":"sport","page":1}`, 200, "[]")
	row := request(h, "match-row", origin, secret, `{"id":"987","match":"123"}`)
	if row.Code != 200 || !strings.Contains(row.Body.String(), `"finalHit":"11"`) || strings.Contains(row.Body.String(), "小蓝") {
		t.Fatal("列表只应返回目标玩家的补充数据")
	}
	call("suggest", `{"name":"小蓝"}`, 200, "[]")
	call("detail", `{"id":"987","match":"123"}`, 200, "小蓝#2222")
	call("detail", `{"id":"987","match":"123"}`, 200, `"isMe":true`)
	call("annotate", `{"id":"987","note":"主坦","favorite":true}`, 200, "主坦")
	call("suggest", `{"name":"小蓝"}`, 200, "小蓝#2222")
	call("suggest", `{"name":"主坦"}`, 200, "星河#1234")
	h = server(t, dir, wire).Handler(origin, secret, nil)
	call("status", "{}", 200, `"signedIn":true`)
	call("profile", `{"self":true}`, 200, "星河#1234")
	call("profile", `{"name":"小蓝#2222"}`, 200, "小蓝#2222")
	call("match-row", `{"id":"654","match":"123"}`, 200, `"finalHit":"3"`)
	detail := request(h, "detail", origin, secret, `{"id":"654","match":"123"}`)
	var board dashen.Detail
	if json.Unmarshal(detail.Body.Bytes(), &board) != nil || len(board.Team) != 1 || len(board.Enemy) != 1 || !board.Team[0].IsMe || board.Enemy[0].IsMe {
		t.Fatal("查他人时不能把所查玩家当成本机登录者")
	}
	state.Store(1)
	call("check", "{}", 503, "网络")
	call("status", "{}", 200, `"signedIn":true`)
	state.Store(0)
	call("check", "{}", 200, "星河#1234")
	state.Store(2)
	call("check", "{}", 422, "失效")
	call("status", "{}", 200, `"signedIn":false`)
	call("logout", "{}", 200, `"signedIn":false`)
	if _, e := os.Stat(filepath.Join(dir, "credential.dat")); !os.IsNotExist(e) {
		t.Fatal("凭据残留")
	}
	call("history", "{}", 200, "主坦")
	call("clear", `{"confirm":true}`, 200, `"favorites":[]`)
}

func TestSignOutDuringNetworkRequest(t *testing.T) {
	for _, action := range []string{"logout", "clear"} {
		t.Run(action, func(t *testing.T) {
			checkIndexBoundary(t, action)
		})
	}
}
func checkIndexBoundary(t *testing.T, action string) {
	reached := make(chan struct{})
	resume := make(chan struct{})
	s := server(t, t.TempDir(), responder(func(r *http.Request) (*http.Response, error) {
		switch filepath.Base(r.URL.Path) {
		case "getReport":
			return reply(`{"code":0,"data":{"user":{"name":"晨光#1234"}}}`)
		case "searchBnetAccount":
			return reply(`{"code":0,"data":{"bnetId":"823","name":"晨光#1234","customerToken":"session-1"}}`)
		case "queryCard":
			return reply(`{"code":0,"data":{"bnetId":"823","name":"晨光#1234","customerToken":"session-1"}}`)
		case "queryCountInfo":
			close(reached)
			<-resume
			return reply(`{"code":0,"data":{}}`)
		}
		return reply(`{"code":500}`)
	}))
	h := s.Handler(origin, secret, nil)
	if w := request(h, "login", origin, secret, `{"role":"107","token":"fixture"}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	pending := make(chan int, 1)
	go func() { pending <- request(h, "profile", origin, secret, `{"name":"晨光#1234"}`).Code }()
	select {
	case <-reached:
	case code := <-pending:
		t.Fatalf("预期请求未发起，收到 %d", code)
	}
	w := request(h, action, origin, secret, `{"confirm":true}`)
	close(resume)
	if w.Code != 200 || <-pending != 409 {
		t.Fatal("过期的请求跨越了登出或清空记录的边界")
	}
	w = request(h, "suggest", origin, secret, `{"name":"晨光"}`)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("旧请求仍在写入玩家索引")
	}
}

func TestRejectLoginRedirect(t *testing.T) {
	var followed atomic.Bool
	s := server(t, t.TempDir(), responder(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "datamsapi.ds.163.com" {
			followed.Store(true)
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}))
	w := request(s.Handler(origin, secret, nil), "login", origin, secret, `{"role":"107","token":"fixture"}`)
	if w.Code == 200 || followed.Load() {
		t.Fatal("登录请求不允许跟随跨站跳转")
	}
}

func TestLogViewDoesNotContainCredentials(t *testing.T) {
	s := server(t, t.TempDir(), responder(func(r *http.Request) (*http.Response, error) {
		return reply(`{"code":401,"message":"sensitive-secret","data":{"name":"不应出现#1888"}}`)
	}))
	h := s.Handler(origin, secret, nil)
	request(h, "login", origin, secret, `{"role":"555881887","token":"sensitive-secret"}`)
	r := request(h, "logs", origin, secret, "{}")
	body := r.Body.String()
	if r.Code != 200 || !strings.Contains(body, `"step":"validate"`) || !strings.Contains(body, `"code":401`) || strings.Contains(body, "不应出现") || strings.Contains(body, "sensitive") || strings.Contains(body, "555881887") {
		t.Fatalf("错误日志不符合隐私约束 %s", body)
	}
	if r = request(h, "logs-export", origin, secret, "{}"); r.Code != 200 || !strings.Contains(r.Body.String(), ".json") {
		t.Fatal(r.Code)
	}
	if r = request(h, "logs-clear", origin, secret, "{}"); r.Code == 200 {
		t.Fatal("清除日志需要确认")
	}
	if r = request(h, "logs-clear", origin, secret, `{"confirm":true}`); r.Code != 200 || !strings.Contains(r.Body.String(), `"entries":[]`) {
		t.Fatal(r.Body.String())
	}
}

func TestStrictCSPAndCachePolicy(t *testing.T) {
	s := server(t, t.TempDir(), nil)
	h := s.Handler(origin, secret, os.DirFS("../../web"))
	staticReq := httptest.NewRequest("GET", origin+"/", nil)
	sw := httptest.NewRecorder()
	h.ServeHTTP(sw, staticReq)
	csp := sw.Header().Get("Content-Security-Policy")
	if sw.Code != 200 || strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "style-src 'self'") {
		t.Fatalf("静态页 CSP 不符合无内联样式要求: code=%d csp=%s", sw.Code, csp)
	}
	if !strings.Contains(sw.Header().Get("Cache-Control"), "max-age=") {
		t.Fatalf("静态资源缓存头异常: %s", sw.Header().Get("Cache-Control"))
	}
	apiRes := request(h, "status", origin, secret, "{}")
	if apiRes.Code != 200 || apiRes.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("API 响应异常: code=%d cache=%s", apiRes.Code, apiRes.Header().Get("Cache-Control"))
	}
}

func TestStatusIncludesBothConfiguredHotkeys(t *testing.T) {
	h := server(t, t.TempDir(), nil).Handler(origin, secret, nil)
	res := request(h, "settings", origin, secret, `{"settings":{"theme":"dark","mainKey":"Ctrl+Shift+O","miniKey":"Ctrl+Shift+M","opacity":100}}`)
	if res.Code != 200 {
		t.Fatal(res.Code)
	}
	statusRes := request(h, "status", origin, secret, "{}")
	var snapshot struct{ Settings config.Settings }
	if statusRes.Code != 200 || json.Unmarshal(statusRes.Body.Bytes(), &snapshot) != nil || snapshot.Settings.MainKey != "Ctrl+Shift+O" || snapshot.Settings.MiniKey != "Ctrl+Shift+M" {
		t.Fatal("状态接口未返回完整热键配置", statusRes.Code)
	}
}
