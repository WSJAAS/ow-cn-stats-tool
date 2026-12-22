// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/knowledge"
)

type guideFixture struct {
	stats, workshop, wiki, patch atomic.Int32
	offline                      atomic.Bool
}

func (f *guideFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Method != "GET" {
		return nil, errors.New("unexpected private request")
	}
	var body string
	switch r.URL.Host {
	case "www.wikidata.org":
		f.wiki.Add(1)
		h, _ := knowledge.Find("温斯顿")
		if r.URL.Query().Get("ids") != h.QID {
			return nil, errors.New("unexpected entity")
		}
		body = fmt.Sprintf(`{"entities":{"%[1]s":{"id":"%[1]s","type":"item","lastrevid":%[2]s,"labels":{"en":{"value":"Winston"}},"claims":{}}}}`, h.QID, h.Revision)
	case "overfast-api.tekrop.fr":
		f.stats.Add(1)
		if r.URL.String() != knowledge.StatsURL("winston") {
			return nil, errors.New("wrong hero")
		}
		body = `{"role":"tank","subrole":"initiator","hitpoints":{"health":350,"armor":200,"shields":0,"total":550},
 "abilities":[{"name":"測試武器","description":"對目標造成傷害。"},{"name":"测试武器","description":"对目标造成伤害。"},{"name":"屏障","description":"在指定位置展開護盾。"}],
 "perks":{"minor":[{"name":"防禦強化","description":"測試說明"}],"major":[{"name":"範圍擴大"}]},
 "stadium_powers":[{"name":"測試異能","description":"延長時間。"}]}`
	case "workshop.codes":
		f.workshop.Add(1)
		body = `[{"name":"Winston","role":"tank","age":31,"birth_date":"06-06","stadium":true,"release_date":"2016-05-24"}]`
	case "ow.blizzard.cn":
		f.patch.Add(1)
		if strings.HasSuffix(r.URL.Path, ".json") {
			body = `{"list":[{"url":"https://ow.blizzard.cn/news/patch-notes/live/2026/11/index.html"}]}`
		} else {
			body = `<div class="PatchNotes-patch"><h3>补丁说明 2026年11月14日</h3><h4>5v5英雄更新</h4><p>温斯顿现在造成更多伤害。</p><p>温斯顿现在造成更多伤害。</p><p>猎空伤害降低。</p><h4>6v6英雄更新</h4><p>温斯顿冷却时间延长。</p></div>`
		}
	default:
		return nil, errors.New("unrelated endpoint")
	}
	if f.offline.Load() {
		return nil, errors.New("private proxy detail")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func guideDrain(t *testing.T, u *nativeUI) {
	t.Helper()
	for u.guide.busy > 0 || u.guide.history.loading {
		select {
		case done := <-u.a.queue:
			done()
		case <-time.After(3 * time.Second):
			t.Fatal("guide request never delivered")
		}
	}
}

func TestGuideFromMainToolbar(t *testing.T) {
	u := patchCanvas(t)
	u.a.backend = &api.Server{}
	u.a.publicTransport = &guideFixture{}
	u.a.prefs = config.Default()
	u.query = "未提交的查询"
	u.hits = nil
	u.area = region{0, 0, 720, 520}
	u.layout(720, 520)
	u.drawWindowButtons(720)
	i := slices.IndexFunc(u.hits, func(h target) bool { return h.id == "guide" })
	if i < 0 || u.hits[i].run == nil {
		t.Fatal("signed-out main window has no encyclopedia action")
	}
	u.hits[i].run()
	if u.panel != "guide" || u.guide.hero.Key != "" || u.guide.query != "" {
		t.Fatal("toolbar did not open a clean hero list")
	}
	u.goBack()
	if u.panel != "" || u.query != "未提交的查询" {
		t.Fatal("back from the toolbar list did not restore the main window")
	}

	u.signedIn = true
	p := reportProfile("fixture")
	u.setPlayer(p, false)
	u.page, u.hero, u.result, u.scroll = 2, "猎空", "胜", 96
	u.openGuide("")
	u.guide.role, u.guide.query, u.scrollPanel = "tank", "屏障", 45
	winston, _ := knowledge.Find("温斯顿")
	u.chooseGuide(winston)
	guideDrain(t, u)
	u.goBack()
	if u.panel != "guide" || u.guide.hero.Key != "" || u.guide.query != "屏障" || u.guide.role != "tank" || u.scrollPanel != 45 {
		t.Fatal("back from hero lost the toolbar's list and filters")
	}
	u.goBack()
	if u.panel != "" || u.profile != p || u.page != 2 || u.hero != "猎空" || u.result != "胜" || u.scroll != 96 {
		t.Fatal("returning from the toolbar guide lost the report")
	}
}

func TestGuideModesAndCache(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			u := patchCanvas(t)
			wire := &guideFixture{}
			u.a.publicTransport = wire
			u.a.prefs = config.Default()
			u.a.catalog = dashen.NewCatalog()
			u.a.debug = debug
			if debug {
				u.c = darkColors
			}
			v := &u.guide
			render := func() {
				u.hits = nil
				u.area = region{0, 0, 672, 421}
				u.layout(672, 421)
				u.drawWindowButtons(672)
			}
			hit := func(id string) func() {
				for _, h := range u.hits {
					if h.id == id && u.at(h.x+h.w/2, h.y+h.h/2).id == id {
						return h.run
					}
				}
				return nil
			}
			click := func(id string) {
				t.Helper()
				render()
				action := hit(id)
				if action == nil {
					t.Fatalf("missing/covered %s in %s", id, v.tab)
				}
				action()
			}
			rows := func() string { render(); return fmt.Sprint(v.layout.rows) }
			noTrace := func() {
				t.Helper()
				body := rows()
				for _, token := range []string{"溯源", "Wikidata", "Workshop.codes", "OverFast", "GUID", v.hero.QID, "proxy", "https://"} {
					if strings.Contains(body, token) {
						t.Fatalf("debug text in normal mode: %s", body)
					}
				}
				if v.trace != nil || v.tab == "trace" || hit("guideExitDebug") != nil || hit("guideTab-trace") != nil || slices.ContainsFunc(u.hits, func(h target) bool { return strings.HasPrefix(h.id, "guideSource-") }) {
					t.Fatal("debug controls or evidence survived in ordinary mode")
				}
			}
			u.openSettings()
			u.draft.Theme = "dark"
			click("guide")
			click("guideRole-tank")
			if len(v.filtered()) != 15 || wire.stats.Load() != 0 {
				t.Fatal("role search should be local")
			}
			v.query = "wInSt"
			click("guideHero-winston")
			if v.profile.Name != "温斯顿" || v.profile.Birthday == "" {
				t.Fatal("offline data missing during load")
			}
			guideDrain(t, u)
			if v.partial || v.busy != 0 || len(v.profile.Abilities) != 2 || v.profile.Abilities[0].Name != "测试武器" || v.profile.Release != "2016-05-24" || v.profile.Birthday != "06-06" || wire.patch.Load() != 0 {
				t.Fatalf("bad merge: %+v", v.profile)
			}
			if !debug {
				u.guideTab("trace")
				noTrace()
			}
			for tab, want := range map[string]string{"skills": "测试武器", "perks": "防御强化", "stadium": "测试异能"} {
				click("guideTab-" + tab)
				if !strings.Contains(rows(), want) {
					t.Fatalf("%s absent %s", want, rows())
				}
				if !debug {
					noTrace()
				}
			}
			click("guideTab-changes")
			guideDrain(t, u)
			if len(v.changes) != 2 || v.history.visibleMonth() != "2026-11" || len(v.modes()) != 3 {
				t.Fatalf("bad changes %#v, error=%s", v.changes, v.history.problem)
			}
			v.history.mode = "6v6"
			if body := rows(); !strings.Contains(body, "冷却时间延长") || strings.Contains(body, "更多伤害") || strings.Count(body, "2026") != 1 {
				t.Fatal("mixed modes", body)
			}
			if debug {
				click("guideTab-trace")
				body := rows()
				for _, want := range []string{"207165582859042825", "Wikidata", "OverFast", "Workshop.codes", "暴雪国服", "第 1 篇", "3 → 2"} {
					if !strings.Contains(body, want) {
						t.Fatalf("missing %s in %s", want, body)
					}
				}
				if hit("guideSource-国服补丁") == nil {
					t.Fatal("missing source action")
				}
				click("guideBack")
				if v.tab != "changes" {
					t.Fatal("trace lost return tab")
				}
				click("guideTab-trace")
				stale := hit("guideTab-trace")
				click("guideRefresh")
				click("guideExitDebug")
				stale()
				noTrace()
				guideDrain(t, u)
			}
			noTrace()
			click("guideBack")
			if v.query != "wInSt" || v.role != "tank" {
				t.Fatal("lost list selection")
			}
			n := wire.stats.Load()
			click("guideHero-winston")
			if v.busy != 0 || wire.stats.Load() != n {
				t.Fatal("ignored cache")
			}
			old := v.cache.inputs[v.hero.Key].StatsAt
			wire.offline.Store(true)
			click("guideRefresh")
			guideDrain(t, u)
			if !v.partial || !v.cache.inputs[v.hero.Key].StatsAt.Equal(old) || len(v.profile.Abilities) != 2 {
				t.Fatal("failed refresh discarded or redated cache")
			}
			noTrace()
			click("guideBack")
			click("guideBack")
			if u.panel != "settings" || u.draft.Theme != "dark" {
				t.Fatal("lost settings draft")
			}
		})
	}
}

func TestGuideRejectsLateCompletions(t *testing.T) {
	u := patchCanvas(t)
	u.a.publicTransport = &guideFixture{}
	u.a.debug = true
	u.openGuide("温斯顿")
	u.guideTab("changes")
	u.a.cleanup.Wait()
	if len(u.a.queue) < 4 {
		t.Fatal("expected pending results")
	}
	u.goBack()
	u.disableDebug()
	u.openGuide("猎空")
	guideDrain(t, u)
	if u.guide.hero.Key != "tracer" || len(u.guide.profile.Abilities) != 0 || u.guide.trace != nil || u.guide.history.current != nil || u.guide.profile.Release != "" {
		t.Fatal("late results leaked between heroes")
	}
	u.goBack()
	if u.panel != "" {
		t.Fatal("direct link did not return to profile")
	}
}

func TestWin32Guide(t *testing.T) {
	nativeRun(t, nil, &guideFixture{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		shot := func(name string) error { return onUI(a, func() error { return nativeShot(u, name) }) }
		if err := nativeWait(a, "home", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		if err := shot("guide-toolbar"); err != nil {
			return err
		}
		if err := click("guide"); err != nil {
			return err
		}
		if err := nativeWait(a, "toolbar hero list", func(u *nativeUI) bool {
			return u.edits["guideSearch"] != nil && u.edits["query"] == nil
		}); err != nil {
			return err
		}
		if err := click("guideBack"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := shot("guide-settings"); err != nil {
			return err
		}
		if err := click("guide"); err != nil {
			return err
		}
		if err := shot("guide-list"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.setValue("guideSearch", "winst")
			if u.guide.query != "winst" || len(u.guide.filtered()) != 1 {
				return errors.New("search did not filter locally")
			}
			return nativeClick(u, "guideHero-winston")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "profile", func(u *nativeUI) bool {
			return !u.guide.partial && len(u.guide.profile.Abilities) == 2 && u.guide.busy == 0
		}); err != nil {
			return err
		}
		if err := shot("guide-book"); err != nil {
			return err
		}
		if err := click("guideTab-skills"); err != nil {
			return err
		}
		if err := shot("guide-skills"); err != nil {
			return err
		}
		if err := click("guideTab-changes"); err != nil {
			return err
		}
		if err := nativeWait(a, "changes", func(u *nativeUI) bool { return len(u.guide.changes) == 2 }); err != nil {
			return err
		}
		if err := shot("guide-changes"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			a.debug = true
			u.presentGuide()
			return nativeClick(u, "guideTab-trace")
		}); err != nil {
			return err
		}
		if err := shot("guide-trace"); err != nil {
			return err
		}
		return onUI(a, func() error {
			sendMessage.Call(a.hwnd, wmWake, 0, 0)
			user.NewProc("UpdateWindow").Call(a.hwnd)
			if a.debug || u.guide.tab != "changes" || u.guide.trace != nil || slices.ContainsFunc(u.hits, func(h target) bool { return h.id == "guideTab-trace" }) {
				return errors.New("ordinary launch revealed debug state")
			}
			return nativeShot(u, "guide-normal")
		})
	})
}
