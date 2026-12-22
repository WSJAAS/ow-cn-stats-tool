// Package dashen implements the user-authorized CN report endpoints.
package dashen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/diagnostics"
	"strconv"
	"strings"
	"sync"
	"time"
)

const base = "https://datamsapi.ds.163.com/v1/a19ld5tool/"
const dts = "2026"

var (
	ErrNetwork  = errors.New("暂时无法连接网易大神，请检查网络后重试")
	ErrExpired  = errors.New("登录已失效，请重新扫码或更新凭据")
	ErrBusy     = errors.New("查询较频繁，请稍后再试")
	ErrActivity = errors.New("当前账号游戏活跃不足，暂时无法查看他人战绩")
	ErrPrivate  = errors.New("暂无权限查看该数据，请检查生涯可见范围和账号权限")
	ErrEmpty    = errors.New("没有查到数据，请确认国服战网名和编号")
	ErrSearch   = errors.New("网易大神没有返回该战网名。可先打开与这个玩家的共同对局，再点名字查询。")
	ErrFormat   = errors.New("网易大神返回格式发生变化，请稍后重试")
	ErrAccess   = errors.New("网易大神未能完成查询，请检查账号绑定或稍后重试")
	ErrPlayer   = errors.New("该玩家的查询信息不完整，请重新输入完整战网名")
)

type cacheItem struct {
	data     any
	expires  time.Time
	sequence uint64
}
type Client struct {
	Journal  *diagnostics.Journal
	cred     auth.Credential
	http     *http.Client
	catalog  *Catalog
	mu       sync.Mutex
	next     time.Time
	tokens   map[string]string
	cache    map[string]cacheItem
	sequence uint64
}

func newHTTP(tr http.RoundTripper) *http.Client {
	return &http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func New(cred auth.Credential, tr http.RoundTripper, catalog *Catalog) *Client {
	return &Client{cred: cred, http: newHTTP(tr), catalog: catalog, cache: make(map[string]cacheItem), tokens: make(map[string]string)}
}

// MatchesCredential checks the current vault without exposing the client's token.
func (c *Client) MatchesCredential(v auth.Credential) bool {
	return v.Role == c.cred.Role && v.Token == c.cred.Token
}

// Bound all calls for a session, including cache bypasses.
func (c *Client) pace(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		delay := time.Until(c.next)
		if delay <= 0 {
			c.next = time.Now().Add(255 * time.Millisecond)
			c.mu.Unlock()
			return ctx.Err()
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

// A 403 can apply to the viewer, not just to the requested profile. Never
// expose server text or let a denial clear otherwise valid login credentials.
func activityRestricted(payload object) bool {
	for _, field := range []string{"errMsg", "message", "msg", "errmsg", "errorMsg"} {
		text := payload.str(field)
		if (strings.Contains(text, "游戏活跃不足") || strings.Contains(text, "游戏活跃度不足")) &&
			(strings.Contains(text, "他人") || strings.Contains(text, "其他玩家")) {
			return true
		}
	}
	return false
}

func status(code, msg string) error {
	msg = strings.ToLower(msg)
	contains := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(msg, w) {
				return true
			}
		}
		return false
	}
	switch {
	case code == "401" || contains("未登录", "登录失效", "登录过期", "重新登录", "登录已过期", "凭证失效", "凭证过期", "token expired", "invalid token", "token失效", "token已过期"):
		return ErrExpired
	case code == "429" || contains("频繁", "请求过多", "限流"):
		return ErrBusy
	case code == "403" || contains("隐藏", "权限", "隐私", "不允许", "未公开"):
		return ErrPrivate
	case code == "404" || contains("不存在", "未找到", "查无", "没有找到", "未查询到"):
		return ErrEmpty
	case strings.HasPrefix(code, "5") && len(code) == 3:
		return ErrNetwork
	default:
		return ErrAccess
	}
}
func Outcome(err error) string {
	switch err {
	case nil:
		return "ok"
	case ErrNetwork:
		return "offline"
	case ErrExpired:
		return "expired"
	case ErrBusy:
		return "busy"
	case ErrActivity:
		return "activity"
	case ErrPrivate:
		return "denied"
	case ErrEmpty, ErrSearch:
		return "empty"
	case ErrFormat:
		return "format"
	case ErrPlayer:
		return "invalid"
	default:
		return "failed"
	}
}

var stepNames = map[string]string{
	"queryCard":       "card",
	"share/getReport": "validate", "searchBnetAccount": "search", "customer/queryCard": "card",
	"customer/queryCountInfo": "summary", "customer/queryMatchList": "matches", "customer/queryMatchInfo": "detail",
}

func (c *Client) request(ctx context.Context, path string, q url.Values, body object, refresh bool) (result any, retErr error) {
	start := time.Now()
	var httpCode, remoteCode int
	var outcome string
	defer func() {
		if outcome == "" {
			outcome = Outcome(retErr)
		}
		c.Journal.Record(stepNames[path], outcome, httpCode, remoteCode, time.Since(start))
	}()
	key := path + "?" + q.Encode()
	if body != nil {
		key = path + ":" + body.str("name")
	}
	c.mu.Lock()
	if v, ok := c.cache[key]; !refresh && ok && time.Now().Before(v.expires) {
		c.mu.Unlock()
		outcome = "cached"
		return v.data, nil
	}
	c.sequence++
	seq := c.sequence
	c.mu.Unlock()
	var req *http.Request
	if body != nil {
		raw, _ := json.Marshal(body)
		req, _ = http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	} else {
		req, _ = http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+q.Encode(), nil)
	}
	req.Header.Set("GL-Bigdata-Auth-Token", c.cred.Token)
	req.Header.Set("GL-Bigdata-Role-Id", c.cred.Role)
	req.Header.Set("GL-Bigdata-Dts", dts)
	req.Header.Set("GL-Bigdata-Server", "1")
	req.Header.Set("GL-ClientType", "60")
	req.Header.Set("Origin", "https://act.ds.163.com")
	req.Header.Set("Referer", "https://act.ds.163.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/136.0.0.0 Safari/537.36")
	var resp *http.Response
	e := c.pace(ctx)
	if e == nil {
		resp, e = c.http.Do(req)
	}
	// Transport errors can contain the full request URL. Never forward them.
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			outcome = "timeout"
		} else if errors.Is(e, context.Canceled) {
			outcome = "cancelled"
		}
		return nil, ErrNetwork
	}
	defer resp.Body.Close()
	httpCode = resp.StatusCode
	if httpCode != http.StatusOK && httpCode != http.StatusForbidden {
		return nil, status(fmt.Sprint(resp.StatusCode), "")
	}
	limit := int64(12 << 20)
	if httpCode == http.StatusForbidden {
		limit = 8 << 10
	}
	var payload object
	dec := json.NewDecoder(io.LimitReader(resp.Body, limit))
	dec.UseNumber()
	if dec.Decode(&payload) != nil {
		if httpCode == http.StatusForbidden {
			return nil, ErrPrivate
		}
		return nil, ErrFormat
	}
	code := payload.str("code")
	remoteCode, _ = strconv.Atoi(code)
	if (httpCode == http.StatusForbidden || code == "403") && activityRestricted(payload) {
		return nil, ErrActivity
	}
	if httpCode == http.StatusForbidden {
		return nil, ErrPrivate
	}
	if code == "" && payload["success"] != true {
		return nil, ErrFormat
	}
	if code != "" && code != "0" && code != "200" || payload["success"] == false {
		return nil, status(code, payload.str("message", "msg", "errmsg", "errorMsg"))
	}
	data := payload["data"]
	if data == nil {
		return nil, ErrEmpty
	}
	c.mu.Lock()
	// A later refresh may already have finished while this request was in flight.
	if newer, ok := c.cache[key]; ok && newer.sequence > seq {
		c.mu.Unlock()
		return newer.data, nil
	}
	if _, replacing := c.cache[key]; !replacing && len(c.cache) >= 48 {
		for k, v := range c.cache {
			if time.Now().After(v.expires) || len(c.cache) >= 48 {
				delete(c.cache, k)
			}
		}
	}
	c.cache[key] = cacheItem{data: data, expires: time.Now().Add(60 * time.Second), sequence: seq}
	c.mu.Unlock()
	return data, nil
}
func (c *Client) remember(v object) {
	id, token := v.player().ID, v.str("customerToken")
	if id == "" || token == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[id] = token
}
func (c *Client) token(id string) string { c.mu.Lock(); defer c.mu.Unlock(); return c.tokens[id] }
func (c *Client) customer(ctx context.Context, id, path, season string, params url.Values, refresh bool) (any, error) {
	token := c.token(id)
	if token == "" {
		return nil, ErrPlayer
	}
	params.Set("token", token)
	params.Set("season", season)
	return c.request(ctx, "customer/"+path, params, nil, refresh)
}
func asObject(v any, err error) (object, error) {
	if err != nil {
		return nil, err
	}
	o, ok := v.(map[string]any)
	if !ok {
		return nil, ErrFormat
	}
	return o, nil
}

// Validate uses the bound account's report, never a guessed BattleTag.
func (c *Client) Validate(ctx context.Context) (string, error) {
	q := url.Values{"gameMode": {"leisure"}, "roleType": {"preset"}, "timeType": {"sevenDays"}, "server": {"1"}, "dts": {dts}, "roleId": {c.cred.Role}, "token": {c.cred.Token}}
	report, e := asObject(c.request(ctx, "share/getReport", q, nil, true))
	if e != nil {
		return "", e
	}
	name := report.obj("user").str("name", "battleTag")
	if name == "" && report.obj("overview") == nil && report.obj("user") == nil {
		return "", ErrFormat
	}
	if name == "" || !strings.Contains(name, "#") && strings.Contains(c.cred.Name, "#") {
		name = c.cred.Name
	}
	return name, nil
}
