package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/web"
)

// The mock transport is linked into the test binary only.
type mockReports struct{}

func (mockReports) RoundTrip(r *http.Request) (*http.Response, error) {
	var value any
	id := "12345"
	name := "北港夜航#12567"
	if r.URL.Query().Get("token") == "peer" {
		id = "45678"
		name = "海上来风#8282"
	}
	switch filepath.Base(r.URL.Path) {
	case "getReport":
		value = map[string]any{"user": map[string]any{"name": name}}
	case "searchBnetAccount":
		var search map[string]any
		_ = json.NewDecoder(r.Body).Decode(&search)
		tok := "me"
		if search["name"] == "海上来风#8282" {
			tok = "peer"
			id = "45678"
			name = "海上来风#8282"
		}
		value = map[string]any{"bnetId": id, "name": name, "customerToken": tok}
	case "queryCard":
		value = map[string]any{"bnetId": id, "name": name, "title": "时空旅人", "gameTime": "629.7", "level": 32}
		if r.URL.Path == "/v1/a19ld5tool/queryCard" {
			value.(map[string]any)["customerToken"] = "me"
		}
	case "queryCountInfo":
		value = json.RawMessage(`{"guideCountData":[
 {"roleType":"tank","lastRankInfo":{"rankName":"Diamond","rankSubTier":2},"maxRankInfo":{"rankName":"Master","rankSubTier":5},"matchSum":54,"winRate":"55.56","kda":"4.27"},
 {"roleType":"dps","lastRankInfo":{"rankName":"Emerald","rankSubTier":1},"maxRankInfo":{"rankName":"Diamond","rankSubTier":3},"matchSum":86,"winRate":"59.3","kda":"3.54"},
 {"roleType":"healer","lastRankInfo":{"rankName":"Master","rankSubTier":4},"maxRankInfo":{"rankName":"Master","rankSubTier":2},"matchSum":117,"winRate":"57.26","kda":"5.18"}],
 "presetsSummaryData":{"winRate":57.6,"matchSum":257},
 "presetsHeroUseSummaryList":[{"heroName":"天使","matchSum":48,"winRate":"62.5"},{"heroName":"猎空","matchSum":32,"winRate":"53.1"},{"heroName":"卢西奥","matchSum":25,"winRate":"56.0"},{"heroName":"莱因哈特","matchSum":22,"winRate":"45.5"},{"heroName":"雾子","matchSum":18,"winRate":"61.1"}]}`)
	case "queryMatchList":
		list := []any{}
		for i := 0; i < 9 && r.URL.Query().Get("page") == "1"; i++ {
			list = append(list, map[string]any{"matchId": fmt.Sprint(i + 10), "roleType": []string{"healer", "dps", "tank"}[i%3], "matchRet": []int{1, -1, 1, 1, 1, -1, 0, -1, 1}[i], "mapName": []string{"国王大道", "多拉多", "监测站：直布罗陀"}[i%3], "heroName": []string{"天使", "猎空", "莱因哈特"}[i%3], "beginTs": 1797603300000 - 1800000*i, "gameTimeSec": 640 + i*53, "teamScore": 3, "opponentScore": 2, "heroDamage": 3921 + i*751, "kill": 15 + i, "assist": 18 - i, "death": 4 + i, "cure": 10452 - i*42, "resistDamage": i * 465})
		}
		value = list
	case "queryMatchInfo":
		names := []string{"北港夜航#12567", "海上来风#8282", "蓝色信号#6755", "晚风#8878", "橘子汽水#9973", "山茶花#3423", "青柠#3382", "山间有雾#3018", "雁回#3389", "醒着的星#5060"}
		var players []map[string]any
		for i, n := range names {
			p := fmt.Sprint(40000 + i)
			tok := "peer"
			if i == 0 {
				p = "12345"
				tok = "me"
			} else if i == 1 {
				p = "45678"
			}
			players = append(players, map[string]any{"bnetId": p, "customerToken": tok, "name": n, "heroName": []string{"天使", "猎空", "雾子", "莱因哈特", "半藏"}[i%5], "heroDamage": 3921 + i*751, "kill": 15 + i, "finalHit": []int{0, 12, 3, 5, 7, 4, 8, 1, 6, 10}[i], "assist": 18 - i, "death": 4 + i, "cure": 10452 - i*42, "resistDamage": i * 465, "damageTaken": 4721, "healingTaken": 3629, "rankInfo": map[string]any{"rankName": "Diamond", "rankSubTier": 3}})
		}
		switch r.URL.Query().Get("matchId") {
		case "10":
			players[1]["friendBnetIds"] = []int{12345, 40002}
			players[3]["friendBnetIds"] = []int{40004}
			players[5]["friendBnetIds"] = []int{40008}
			players[6]["friendBnetIds"] = []int{40009}
		case "11":
			players[0]["finalHit"] = 11
		case "12":
			players[0]["finalHit"] = 15
			players[0]["friendBnetIds"] = []int{45678, 40002, 40003}
		case "13":
			delete(players[0], "finalHit")
		default:
			players[0]["finalHit"] = 4
		}
		value = map[string]any{"mapName": "国王大道", "matchRet": 1, "gameTimeSec": 804, "teamScore": 3, "opponentScore": 2, "teammateList": players[:5], "enemyList": players[5:], "teamBanHeroGuids": []string{"207165582859042819"}}
	default:
		return nil, errors.New("测试未授权的接口")
	}
	b, _ := json.Marshal(map[string]any{"code": 0, "data": value})
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func js(a *App, expression string) (string, error) {
	result := make(chan string, 1)
	e := onUI(a, func() error {
		if !readScript(a.main.(*referenceView).browserView, a.main.(*referenceView).origin, expression, func(s string) { result <- s }) {
			return errors.New("无法调用测试脚本")
		}
		return nil
	})
	if e != nil {
		return "", e
	}
	select {
	case x := <-result:
		return x, nil
	case <-time.After(4 * time.Second):
		return "", errors.New("界面脚本未回调")
	}
}
func waitJS(a *App, expr string) error {
	until := time.Now().Add(6 * time.Second)
	for time.Now().Before(until) {
		v, e := js(a, "Boolean("+expr+")")
		if e != nil {
			return e
		}
		if v == "true" {
			return nil
		}
		time.Sleep(75 * time.Millisecond)
	}
	info, _ := js(a, "[document.body.innerText.slice(0,510),document.querySelector('#formError')?.textContent,document.querySelector('#fatal').hidden]")
	return fmt.Errorf("未达到 %s，样例界面 %s", expr, info)
}
func screenshot(a *App, name string) error {
	dir := os.Getenv("OW_TEST_SHOTS")
	if dir == "" {
		return nil
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	time.Sleep(220 * time.Millisecond)
	ch := make(chan error, 1)
	e := onUI(a, func() error {
		view := core(a.main.(*referenceView).browserView)
		if view == nil {
			return errors.New("无 WebView")
		}
		defer view.call(2)
		stream := (*comObject)(address(first(windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHCreateMemStream").Call(0, 0))))
		if stream == nil {
			return errors.New("无截图缓冲")
		}
		handler := handler(func(hr, _ uintptr) {
			defer stream.call(2)
			if int32(hr) < 0 {
				ch <- fmt.Errorf("截图失败 %x", hr)
				return
			}
			var size uint64
			stream.call(5, 0, 2, uintptr(unsafe.Pointer(&size)))
			if size == 0 || size > 30<<20 {
				ch <- fmt.Errorf("截图长度错误 %d", size)
				return
			}
			stream.call(5, 0, 0, 0)
			data := make([]byte, size)
			var got uint32
			stream.call(3, uintptr(unsafe.Pointer(&data[0])), uintptr(size), uintptr(unsafe.Pointer(&got)))
			ch <- os.WriteFile(filepath.Join(dir, name+".png"), data[:got], 0600)
		})
		defer handler.release()
		if view.call(30, 0, uintptr(unsafe.Pointer(stream)), uintptr(unsafe.Pointer(handler))) != 0 {
			return errors.New("无法请求截图")
		}
		return nil
	})
	if e != nil {
		return e
	}
	select {
	case e = <-ch:
		return e
	case <-time.After(4 * time.Second):
		return errors.New("截图超时")
	}
}

func TestDesktopWorkflow(t *testing.T) {
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		steps := []string{
			"wait:document.querySelector('.welcome')", "shot:welcome",
			"click:theme", "wait:document.documentElement.dataset.theme==='light'",
			"click:manual",
			"js:document.querySelector('#role').value='12345';document.querySelector('#token').value='fixture';document.querySelector('#authForm').requestSubmit()",
			"wait:document.querySelectorAll('button.matchRow').length===9",
			"js:window.firstMatch=document.querySelector('button.matchRow');window.rowHeight=firstMatch.offsetHeight",
			"wait:[...document.querySelectorAll('button.matchRow .finalHit')].map(el=>el.textContent).join(',')==='0,11,15,—,4,4,4,4,4'",
			"assert:!document.querySelector('#score').open && firstMatch===document.querySelector('button.matchRow') && firstMatch.offsetHeight===rowHeight",
			"assert:firstMatch.querySelector('.partyBadge')?.title.includes('海上来风') && !document.querySelectorAll('button.matchRow')[1].querySelector('.partyBadge')",
			"assert:[...document.querySelectorAll('button.matchRow')].every(r=>r.offsetHeight===rowHeight && r.children[3].classList.contains('finalHit'))",
			"js:document.getElementById('matches').scrollIntoView()", "shot:list-light", "js:document.querySelector('main').scrollTop=0",
			"js:document.getElementById('toast').hidden=true", "shot:light", "click:favorite", "wait:document.querySelector('.player .starred')",
			"click:note", "js:document.querySelector('#note').value='好友';document.querySelector('#noteForm').requestSubmit()",
			"wait:document.querySelector('.player .note')?.textContent==='好友'",
			"js:document.querySelector('[data-act=\"matchResult\"][data-val=\"胜\"]').click()",
			"wait:document.querySelectorAll('button.matchRow').length===5",
			"js:document.querySelector('#heroFilter').value='天使';document.querySelector('#heroFilter').dispatchEvent(new Event('change',{bubbles:true}))",
			"assert:document.querySelectorAll('button.matchRow').length===2 && document.querySelectorAll('button.matchRow')[1].dataset.index==='3'",
			"assert:[...document.querySelectorAll('button.matchRow .finalHit')].map(el=>el.textContent).join(',')==='0,—'",
			"js:document.querySelector('#heroFilter').value='';document.querySelector('#heroFilter').dispatchEvent(new Event('change',{bubbles:true}))",
			"js:document.querySelector('[data-act=\"matchResult\"][data-val=\"all\"]').click()",
			"wait:document.querySelectorAll('button.matchRow').length===9",
			"click:detail", "wait:document.querySelectorAll('#score tbody tr').length===10 && document.activeElement?.id==='scoreTitle'",
			"assert:document.querySelector('#score .self .playerBadge')?.textContent==='我' && document.querySelector('#score .self .metricVal')?.textContent==='0'",
			"assert:document.querySelectorAll('#score .partyBadge').length===9 && document.querySelector('#score .party .playerLink')?.textContent.includes('海上来风')",
			"assert:document.querySelector('#score .self .partyBadge').textContent==='A组*' && new Set([...document.querySelectorAll('#score .partyBadge')].map(b=>getComputedStyle(b).color)).size===4",
			"assert:document.querySelectorAll('#score [data-sort=finalHit]').length===2 && document.querySelectorAll('#score .metricVal').length===60",
			"js:document.querySelector('#score [data-sort=finalHit]').click()",
			"assert:document.querySelector('#score tbody tr')?.classList.contains('party') && document.querySelector('#score tbody tr .metricVal')?.textContent.includes('12')",
			"js:document.querySelector('#score [data-sort=finalHit]').click()",
			"assert:document.querySelector('#score tbody tr')?.classList.contains('self')",
			"js:document.querySelector('#score [data-sort=\"damage\"]').click()",
			"wait:document.querySelector('#score th[aria-sort=\"descending\"]') && document.querySelector('#score tbody tr td')?.textContent.includes('橘子汽水')",
			"js:document.querySelector('#score [data-sort=\"damage\"]').click()",
			"js:document.querySelector('#score [data-sort=\"damage\"]').click()",
			"shot:detail",
			"js:document.querySelector('#score [data-sort=\"heal\"]').click()",
			"click:chain", "wait:document.querySelector('.player h1')?.textContent.includes('海上来风') && document.querySelector('button.matchRow') && document.querySelector('#progress').hidden",
			"wait:document.querySelector('button.matchRow .finalHit')?.textContent==='12' && document.querySelector('.matchRow .partyBadge')?.title.includes('蓝色信号')",
			"click:detail", "wait:document.querySelector('#score').open",
			"assert:document.querySelector('#score .self .playerLink')?.textContent.includes('北港夜航') && document.querySelector('.subject .playerBadge')?.textContent==='查看中' && document.querySelector('.subject .partyBadge')",
			"shot:party-peer", "click:scoreClose",
			"assert:document.querySelector('button.matchRow .finalHit')?.textContent==='12'",
			"click:back", "wait:document.querySelector('#score').open", "assert:document.querySelector('#score th[aria-sort=\"descending\"] [data-sort=\"heal\"]')", "click:scoreClose",
			"assert:document.querySelector('.matchRow .finalHit')?.textContent==='0' && document.querySelector('.matchRow .partyBadge')?.title.includes('海上来风') && !document.querySelector('.matchRow .partyBadge')?.title.includes('蓝色信号')",
			"click:settings", "wait:document.activeElement?.id==='panelTitle' && !!document.querySelector('#selScale')",
			"click:check", "wait:document.querySelector('#formInfo')?.textContent.includes('有效') && !document.querySelector('#formError')?.textContent",
			"js:document.querySelector('#selTheme').value='dark';document.querySelector('#selScale').value='large';document.querySelector('#settingsForm').requestSubmit()",
			"wait:document.documentElement.dataset.theme==='dark' && document.documentElement.dataset.scale==='large'",
			"click:settings", "js:document.querySelector('#selScale').value='auto';document.querySelector('#settingsForm').requestSubmit()",
			"wait:document.documentElement.dataset.scale==='auto'", "js:document.getElementById('toast').hidden=true", "shot:dark",
			"js:document.getElementById('matches').scrollIntoView()", "shot:list-dark", "js:document.querySelector('main').scrollTop=0",
			"click:detail", "wait:document.querySelector('#score').open", "shot:party-dark", "click:scoreClose",
			"click:mini", "wait:document.body.classList.contains('mini') && !!document.querySelector('#resize svg')", "shot:mini",
			"wait:document.querySelector('#miniBody').scrollHeight<=document.querySelector('#miniBody').clientHeight",
			"js:document.querySelector('.miniMode').click()", "wait:document.querySelector('.miniMode').textContent==='休闲'",
			"js:document.querySelector('.miniMode').click()", "wait:document.querySelector('.miniMode').textContent==='竞技'",
			"click:main", "wait:!document.body.classList.contains('mini')",
			"js:document.querySelector('#query').value='好友';document.querySelector('#search').requestSubmit()",
			"wait:document.querySelector('#query').value===''",
			"js:document.querySelector('[data-mode=leisure]').click()", "wait:document.querySelector('[data-mode=leisure]').classList.contains('active')",
			"click:next", "wait:document.querySelector('#toast').textContent.includes('最后一页')",
			"click:settings", "wait:document.getElementById('toast').hidden", "shot:settings", "click:logs", "wait:document.querySelectorAll('#logRows .logRow').length>3", "shot:logs",
			"click:exportLogs", "wait:document.querySelector('#logExport')?.textContent.includes('.json')",
			"click:clearLogs", "click:confirmClearLogs", "wait:document.querySelector('#logRows .noData')",
			"click:settings", "click:logout", "click:logoutYes", "wait:document.querySelector('.welcome')",
		}
		return runSteps(a, steps...)
	})
}

func TestCompactScore(t *testing.T) {
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		if err := runSteps(a, "wait:document.querySelector('.welcome')", "click:manual",
			"js:document.querySelector('#role').value='12345';document.querySelector('#token').value='fixture';document.querySelector('#authForm').requestSubmit()",
			"wait:document.querySelectorAll('.matchRow .finalHit')[8]?.textContent==='4'",
		); err != nil {
			return err
		}
		for _, width := range []int32{1384, 931, 732, 720} {
			if err := onUI(a, func() error {
				r := bounds(a.hwnd)
				r.Right = r.Left + scale(width, dpiOf(a.hwnd))
				r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
				relocate(a.hwnd, r, 0)
				return nil
			}); err != nil {
				return err
			}
			if err := runSteps(a, fmt.Sprintf("wait:innerWidth===%d", width),
				"js:document.getElementById('matches').scrollIntoView()", fmt.Sprintf("shot:list-%d", width),
				"assert:[...document.querySelectorAll('.matchRow,.matchRow .num,.matchRow .kdaCell,.matchRow .mapLine,.matchRow .grow small')].every(el=>el.scrollWidth<=el.clientWidth)",
				"assert:[...document.querySelectorAll('.finalHit')].every(el=>Math.abs(el.getBoundingClientRect().right-document.querySelector('.matchRow.heading').children[3].getBoundingClientRect().right)<1)",
			); err != nil {
				return fmt.Errorf("列表宽度 %d: %w", width, err)
			}
		}
		return runSteps(a,
			"click:detail", "wait:document.querySelector('#score').open",
			"shot:party-compact",
			"assert:[...document.querySelectorAll('#score .tableWrap,#score .metricVal,#score .identity')].every(el=>el.scrollWidth<=el.clientWidth)",
			"js:document.querySelector('#score .dialogBody').scrollTop=1000;document.querySelectorAll('#score [data-sort=finalHit]')[1].click()",
			"assert:document.querySelector('#score .dialogBody').scrollTop>0 && document.activeElement===document.querySelectorAll('#score [data-sort=finalHit]')[1]",
			"assert:document.querySelectorAll('#score tbody')[1].querySelector('tr .metricVal').textContent==='10'",
			"shot:party-compact-sorted",
		)
	})
}

func runSteps(a *App, steps ...string) error {
	for _, step := range steps {
		typ, v, _ := strings.Cut(step, ":")
		var err error
		switch typ {
		case "shot":
			err = screenshot(a, v)
		case "wait":
			err = waitJS(a, v)
		case "assert":
			var got string
			got, err = js(a, "Boolean("+v+")")
			if err == nil && got != "true" {
				err = errors.New("断言不成立")
			}
		case "js":
			_, err = js(a, v)
		case "click":
			code := fmt.Sprintf(`(()=>{const b=[...document.querySelectorAll('[data-act="%s"]')].find(el=>el.getClientRects().length);if(!b)return false;b.click();return true})()`, v)
			var got string
			got, err = js(a, code)
			if err == nil && got != "true" {
				err = fmt.Errorf("找不到按钮 %s", v)
			}
		default:
			return fmt.Errorf("未知测试步骤 %q", typ)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
	}
	return nil
}

// Delay one response after the mock server has handled it, so these tests
// control completion order without timing assumptions or external requests.
func TestLateResponses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []string
	}{
		{"mode", []string{
			"js:hold('detail')", "click:detail", "wait:window.releaseResponse",
			"js:document.querySelector('[data-mode=leisure]').click()",
			"wait:document.querySelector('[data-mode=leisure].active')",
			"js:releaseResponse()", "wait:document.querySelector('#progress').hidden",
			"assert:!document.querySelector('#score').open && document.querySelectorAll('button.matchRow .finalHit').length===9",
		}},
		{"row-switch", []string{
			`js:window.fetch=(url,options)=>{
				if(url!=='/api/match-row')return actual(url,options)
				if(window.releaseRow)return Promise.resolve(Response.json({finalHit:0}))
				window.heldSignal=options.signal
				return new Promise(resolve=>window.releaseRow=()=>resolve(Response.json({finalHit:'99',partyNames:['过期名单']})))
			};document.querySelector('[data-mode=leisure]').click()`,
			"wait:window.releaseRow && document.querySelector('[data-mode=leisure].active')",
			"assert:document.querySelector('.finalHit').textContent==='…' && document.getElementById('progress').hidden",
			"js:document.querySelector('[data-mode=sport]').click()",
			"wait:window.heldSignal.aborted && document.querySelector('[data-mode=sport].active')",
			"js:releaseRow()",
			"wait:[...document.querySelectorAll('.matchRow .finalHit')].every(el=>el.textContent==='0') && !document.querySelector('.matchRow .partyBadge')",
		}},
		{"row-rate-limit", []string{
			`js:window.rowRequests=0;window.fetch=(url,options)=>{
				if(url!=='/api/match-row')return actual(url,options)
				window.rowRequests++
				return Promise.resolve(Response.json({error:'查询较频繁'},{status:429}))
			};document.querySelector('[data-mode=leisure]').click()`,
			"wait:document.querySelector('[data-mode=leisure].active') && [...document.querySelectorAll('.matchRow .finalHit')].every(el=>el.textContent==='—')",
			"assert:rowRequests===1 && document.querySelectorAll('button.matchRow:enabled').length===9 && document.querySelector('.matchRow .finalHit').title.includes('重试')",
			"js:window.fetch=actual", "click:refresh",
			"wait:document.querySelector('.matchRow .finalHit').textContent==='0' && document.querySelector('.matchRow .partyBadge')",
		}},
		{"cancel-chain", []string{
			"click:detail", "wait:document.querySelector('#score').open",
			"js:hold('profile')", "click:chain", "wait:window.releaseResponse",
			"click:scoreClose", "js:releaseResponse()", "wait:document.querySelector('#progress').hidden",
			"assert:document.querySelector('.player h1').textContent.includes('北港夜航')",
		}},
		{"login-retry", []string{
			"js:window.dispatchEvent(new CustomEvent('desktop',{detail:{kind:'login-error',message:'模拟网络异常'}}))",
			"js:document.querySelector('main .notice button').click()",
			"assert:document.querySelector('#scanPane').open && window.loginRequests === 1",
		}},
		{"cross-player-retry", []string{
			"click:detail", "wait:document.querySelector('#score').open", "click:scoreClose",
			"js:document.querySelector('[data-mode=leisure]').click()", "wait:document.querySelector('[data-mode=leisure].active')",
			`js:window.fetch=(url,options)=>{
				if(url!=='/api/profile')return actual(url,options)
				window.fetch=actual
				return Promise.resolve(new Response('unavailable',{status:503}))
			};document.querySelector('#query').value='海上来风#8282';document.querySelector('#search').requestSubmit()`,
			"wait:document.querySelector('[data-act=retry]')",
			"assert:document.querySelector('.player h1').textContent.includes('北港夜航') && document.querySelector('[data-mode=leisure].active')",
			"click:retry", "wait:document.querySelector('.player h1').textContent.includes('海上来风') && document.querySelector('[data-mode=sport].active') && document.querySelectorAll('button.matchRow').length===9 && document.getElementById('progress').hidden",
		}},
		{"ime", []string{
			`js:const q=document.querySelector('#query');q.focus();q.dispatchEvent(new CompositionEvent('compositionstart'))
			q.value='海上来风#8282';q.dispatchEvent(new InputEvent('input',{isComposing:true}))
			window.enterAccepted=q.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',cancelable:true,isComposing:true}))`,
			"assert:!window.enterAccepted && document.querySelector('#results').hidden",
			"js:q.dispatchEvent(new CompositionEvent('compositionend'))",
			"wait:!document.querySelector('#results').hidden && document.querySelector('#cand-0')",
			"js:q.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowDown'}))",
			"assert:q.getAttribute('aria-activedescendant')==='cand-0' && document.querySelector('#cand-0').getAttribute('aria-selected')==='true'",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nativeRun(t, web.Files, mockReports{}, func(a *App) error {
				err := runSteps(a, "wait:document.querySelector('.welcome')", "click:manual",
					"js:document.querySelector('#role').value='12345';document.querySelector('#token').value='fixture';document.querySelector('#authForm').requestSubmit()",
					"wait:document.querySelectorAll('button.matchRow').length===9 && document.getElementById('progress').hidden",
					`js:const actual=window.fetch.bind(window);window.hold=route=>window.fetch=async(url,options)=>{
						const response=await actual(url,options)
						if(url==='/api/'+route)await new Promise(resolve=>window.releaseResponse=resolve)
						return response
					};window.loginRequests=0;window.fetch=(url,options)=>{
						if(url!=='/api/window')return actual(url,options)
						if(JSON.parse(options.body).action==='login')window.loginRequests++
						return Promise.resolve(Response.json(true))
					}`)
				if err != nil {
					return err
				}
				return runSteps(a, tc.steps...)
			})
		})
	}
}

func TestDisplaysAndControls(t *testing.T) {
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		var left Rect
		var dpi int32
		e := onUI(a, func() error {
			left, dpi = monitorFor(Rect{-2400, 50, -2300, 150})
			t.Log("工作区", left, "DPI", dpi)
			if left.Left >= 0 {
				return nil
			}
			dest := Place(Placement{}, left, dpi, false)
			relocate(a.hwnd, dest, 0)
			return nil
		})
		if e != nil {
			return e
		}
		if left.Left < 0 {
			if e = waitJS(a, fmt.Sprintf("Math.abs(devicePixelRatio-%f)<.05 && document.querySelector('main').clientWidth>480", float64(dpi)/96)); e != nil {
				return e
			}
			if e = screenshot(a, "second-screen"); e != nil {
				return e
			}
		}
		if e = onUI(a, func() error {
			r := bounds(a.hwnd)
			t.Log("实测主窗", r, "DPI", dpiOf(a.hwnd))
			if left.Left < 0 && (r.Left < left.Left || r.Right > left.Right || r.Left >= 0 || dpiOf(a.hwnd) != dpi) {
				return errors.New("跨屏主窗越界")
			}
			a.show(true)
			a.prefs.Opacity = 70
			a.applyTop()
			var alpha byte
			v := first(user.NewProc("GetLayeredWindowAttributes").Call(a.hwnd, 0, uintptr(unsafe.Pointer(&alpha)), 0))
			style := first(user.NewProc("GetWindowLongPtrW").Call(a.hwnd, ^uintptr(19)))
			t.Log("小窗", bounds(a.hwnd), "DPI", dpiOf(a.hwnd), "Alpha", alpha)
			if v == 0 || alpha != 179 || style&8 == 0 {
				return errors.New("小窗透明度或置顶错误")
			}
			p := a.prefs
			p.MainKey = "Ctrl+Alt+Shift+F8"
			p.MiniKey = "Ctrl+Alt+Shift+F9"
			if e := a.changeSettings(p); e != nil {
				return e
			}
			p.MainKey = ""
			p.MiniKey = ""
			if e := a.changeSettings(p); e != nil {
				return e
			}
			return nil
		}); e != nil {
			return e
		}
		if e = waitJS(a, "document.body.classList.contains('mini') && Math.abs(innerWidth-360)<4"); e != nil {
			return e
		}
		if e = screenshot(a, "mini-highdpi"); e != nil {
			return e
		}
		return onUI(a, func() error {
			a.show(false)
			if !expectTestTray() {
				return nil
			}
			windowProc(a.hwnd, wmTray, 1, 0x202)
			if shown(a.hwnd) || !a.tray {
				return errors.New("托盘左键未隐藏窗口")
			}
			windowProc(a.hwnd, wmTray, 1, 0x202)
			if !shown(a.hwnd) {
				return errors.New("托盘左键未唤起")
			}
			return nil
		})
	})
}

func TestOfficialSignInView(t *testing.T) {
	if os.Getenv("OW_TEST_SIGNIN_PAGE") != "1" {
		t.Skip("需要显式打开官方登录页")
	}
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		if _, e := js(a, `document.querySelector('main [data-act="login"]').click()`); e != nil {
			return e
		}
		time.Sleep(850 * time.Millisecond)
		deadline := time.Now().Add(24 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(500 * time.Millisecond)
			var stage string
			if e := onUI(a, func() error {
				if a.login == nil {
					return errors.New("登录窗口已提前关闭")
				}
				stage = a.login.stage
				if stage != "" {
					visible := shown(first(user.NewProc("GetWindow").Call(a.login.hwnd, 5)))
					if !visible || !shown(a.login.hwnd) || first(user.NewProc("GetParent").Call(a.login.hwnd)) != a.hwnd {
						return errors.New("官网已运行，但没有作为可见控件嵌入主窗口")
					}
				}
				return nil
			}); e != nil {
				return e
			}
			if stage == "qr-ready" {
				time.Sleep(2200 * time.Millisecond)
				evidence := make(chan string, 1)
				if e := onUI(a, func() error {
					if a.login == nil {
						return errors.New("没有登录面板")
					}
					if first(user.NewProc("GetWindow").Call(a.hwnd, 5)) != a.login.hwnd {
						return errors.New("扫码控件被主界面遮挡")
					}
					coverage := paintedFraction(a.login.hwnd)
					t.Logf("登录区非白色像素采样 %.1f%%", coverage*100)
					if coverage < 0.03 {
						return errors.New("扫码控件背景空白")
					}
					if !readScript(a.login.view, official, `({official:location.origin==="https://ds.163.com",signer:typeof window.sig?.default==="function",appKeyExposed:!!window.__appKey,loginText:/登录/.test(document.body.innerText),scanText:/扫码/.test(document.body.innerText),frames:document.querySelectorAll("iframe").length,qr:[...document.querySelectorAll('canvas,[class*=qrCode],[class*=qrcode],[class*=qrcode] img,iframe')].map(el=>{const r=el.getBoundingClientRect();return [el.tagName,Math.round(r.x),Math.round(r.y),Math.round(r.width),Math.round(r.height)]}).filter(([k,x,y,w,h])=>w>65&&h>65&&x>=0&&y>=0&&x+w<=innerWidth&&y+h<=innerHeight).slice(0,8)})`, func(r string) { evidence <- r }) {
						return errors.New("登录页不可用")
					}
					return nil
				}); e != nil {
					return e
				}
				select {
				case s := <-evidence:
					t.Log("官网未登录状态", s)
					if !strings.Contains(s, `"official":true`) || !strings.Contains(s, `"appKeyExposed":false`) || !strings.Contains(s, `"signer":true`) || strings.Contains(s, `"qr":[]`) {
						return errors.New("官网组件或窗口隔离未就绪")
					}
				case <-time.After(3 * time.Second):
					return errors.New("官网加载超时")
				}
				ok := false
				for _, event := range a.backend.Log.Recent() {
					if event.HTTP != 0 {
						t.Log("公开响应", event.Step, event.HTTP)
					}
					if event.Step == "website" && event.HTTP == 200 {
						ok = true
					}
				}
				if !ok {
					return errors.New("没有记录官网文档响应")
				}
				if _, e := js(a, `document.getElementById('newQR').click()`); e != nil {
					return e
				}
				time.Sleep(1600 * time.Millisecond)
				if e := waitJS(a, `document.getElementById('scanStatus').textContent.includes("扫一扫")`); e != nil {
					return e
				}
				if _, e := js(a, `document.querySelector('#scanPane [data-act="manual"]').click()`); e != nil {
					return e
				}
				if e := waitJS(a, `document.querySelector('#authForm')`); e != nil {
					return e
				}
				time.Sleep(250 * time.Millisecond)
				return onUI(a, func() error {
					if a.login != nil {
						return errors.New("手动模式未释放扫码视图")
					}
					return nil
				})
			}
		}
		return errors.New("未进入官网登录状态")
	})
}

// Sample the native client area. Discard all image data without capturing a QR to disk.
func paintedFraction(h uintptr) float64 {
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	dc := first(user.NewProc("GetDC").Call(h))
	defer user.NewProc("ReleaseDC").Call(h, dc)
	dst := first(gdi.NewProc("CreateCompatibleDC").Call(dc))
	defer gdi.NewProc("DeleteDC").Call(dst)
	var r Rect
	user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	bmp := first(gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(r.Right), uintptr(r.Bottom)))
	defer gdi.NewProc("DeleteObject").Call(bmp)
	old := first(gdi.NewProc("SelectObject").Call(dst, bmp))
	defer gdi.NewProc("SelectObject").Call(dst, old)
	if first(user.NewProc("PrintWindow").Call(h, dst, 3)) == 0 {
		return 0
	}
	var n, total int
	get := gdi.NewProc("GetPixel")
	for y := int32(2); y < r.Bottom; y += 17 {
		for x := int32(2); x < r.Right; x += 17 {
			px := first(get.Call(dst, uintptr(x), uintptr(y)))
			if px&255 < 240 || (px>>8)&255 < 240 || (px>>16)&255 < 240 {
				n++
			}
			total++
		}
	}
	return float64(n) / float64(max(total, 1))
}

func TestCancelWhileWebViewStarts(t *testing.T) {
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		for i := 0; i < 3; i++ {
			if _, e := js(a, `document.querySelector('main [data-act="login"]').click()`); e != nil {
				return e
			}
			time.Sleep(80 * time.Millisecond)
			if _, e := js(a, `document.querySelector('#scanPane [data-act="manual"]').click()`); e != nil {
				return e
			}
			if e := waitJS(a, `document.querySelector('#authForm')`); e != nil {
				return e
			}
			if _, e := js(a, `document.querySelector('#panel [data-act="panelClose"]').click()`); e != nil {
				return e
			}
			time.Sleep(140 * time.Millisecond)
		}
		time.Sleep(1200 * time.Millisecond)
		return onUI(a, func() error {
			if a.login != nil || a.opening || !shown(a.hwnd) {
				return errors.New("取消登录后旧控件仍在运行")
			}
			return nil
		})
	})
}
