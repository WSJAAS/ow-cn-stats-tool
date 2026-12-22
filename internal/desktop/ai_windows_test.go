// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func aiTestPage() reportPage {
	return reportPage{
		profile: &dashen.Profile{
			Player: store.Player{Name: "星河#12345", ID: "private-player", Note: "private-note"},
			Icon:   "private-address", Warning: "private-warning", Games: "30", Win: "60",
			Roles: []dashen.Role{{Key: "healer", Current: "翡翠 3", Games: "18", Win: "50", KDA: "4.1"}},
		},
		mode: "sport", page: 2, hero: "天使", result: "胜",
		rows: []reportRow{
			{Match: dashen.Match{
				ID: "private-match", Map: "多拉多", RoleType: "healer", Result: "胜", Home: "3", Away: "2", Duration: "302",
				Stats: dashen.Stats{Hero: "天使", Kill: "2", Assist: "11", Death: "3", FinalHit: "0", Heal: "9823"},
			}, party: []string{"private-teammate"}},
			{Match: dashen.Match{Map: "private-lost", Result: "负", Stats: dashen.Stats{Hero: "天使"}}},
			{Match: dashen.Match{Map: "private-hero", Result: "胜", Stats: dashen.Stats{Hero: "猎空"}}},
		},
		recent: []dashen.Match{{Map: "private-first-page"}},
	}
}

func TestAIReportScope(t *testing.T) {
	u := &nativeUI{account: "private-account", query: "private-draft"}
	u.reportPage = aiTestPage()
	u.detail = &dashen.Detail{Team: []dashen.Participant{{Player: store.Player{Name: "private-roster"}}}}
	text := u.aiReport()
	if strings.Contains(text, "private") {
		t.Fatalf("report leaked non-selected or private fields: %s", text)
	}
	for _, want := range []string{"星河#12345", "竞技", "第 2 页", "筛选后 1 场", "翡翠 3", "多拉多 | 支援 | 天使 | 胜", "3 : 2", "2 / 11 / 3 | 0 | — | 9,823"} {
		if !strings.Contains(text, want) {
			t.Errorf("report does not contain %q: %s", want, text)
		}
	}
	u.mode = "leisure"
	u.rows[0].Map = "多拉多\r\n|另一项\x00"
	text = u.aiReport()
	if !strings.Contains(text, "休闲") || strings.Contains(text, "竞技") || strings.Contains(text, "翡翠") || !strings.Contains(text, "多拉多 ｜另一项") {
		t.Fatalf("unexpected casual report: %q", text)
	}
	for _, setup := range []func(){
		func() { u.listBusy = true },
		func() { u.profileBusy = true },
		func() { u.preview = &reportPreview{} },
		func() { u.hero = "查莉娅" },
		func() { u.profile = nil },
	} {
		u.reportState = reportState{reportPage: aiTestPage()}
		setup()
		if text := u.aiReport(); text != "" {
			t.Fatalf("expected no report while changing pages or with no matches: %q", text)
		}
	}
}

func TestAIClientConfig(t *testing.T) {
	text, err := aiClientConfig()
	if err != nil {
		t.Fatal(err)
	}
	path, err := os.Executable()
	if err != nil || !filepath.IsAbs(path) {
		t.Fatal("expected an absolute executable path")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"mcpServers": map[string]any{
		"owstats": map[string]any{"command": path, "args": []any{"--mcp"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Error("client config should contain only the executable and --mcp")
	}
}

// Use isolated settings. Check the copy targets without touching the clipboard.
func TestWin32AIWindow(t *testing.T) {
	initial := config.Default()
	initial.DisableArchive, initial.Opacity, initial.Theme = true, 85, "light"
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := nativeWait(a, "home", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("ai"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			user.NewProc("UpdateWindow").Call(a.hwnd)
			if u.panel != "ai" || a.prefs.AllowAI {
				return errors.New("opening the AI panel should not authorize access")
			}
			for _, hit := range u.hits {
				if hit.id == "aiCopyReport" && hit.run != nil {
					return errors.New("copy enabled without a player")
				}
			}
			u.reportPage = aiTestPage()
			u.redraw()
			user.NewProc("UpdateWindow").Call(a.hwnd)
			for _, id := range []string{"aiCopyReport", "aiToggle", "aiCopyConfig"} {
				found := false
				for _, hit := range u.hits {
					if hit.id == id && hit.run != nil && hit.h >= 30 && u.at(hit.x+hit.w/2, hit.y+hit.h/2).id == id {
						found = true
					}
				}
				if !found {
					return fmt.Errorf("missing AI panel action %q", id)
				}
			}
			return nativeShot(u, "ai")
		}); err != nil {
			return err
		}
		for _, allow := range []bool{true, false} {
			if err := click("aiToggle"); err != nil {
				return err
			}
			if err := nativeWait(a, "AI permission", func(u *nativeUI) bool {
				return !u.panelBusy && !u.saving && a.prefs.AllowAI == allow
			}); err != nil {
				return err
			}
			want := initial
			want.AllowAI = allow
			if stored := config.Load(filepath.Join(a.dir, "settings.json")); stored != want {
				return fmt.Errorf("unexpected saved settings: %+v", stored)
			}
			if allow {
				if err := onUI(a, func() error {
					r, dpi := bounds(a.hwnd), dpiOf(a.hwnd)
					r.Right, r.Bottom = r.Left+scale(720, dpi), r.Top+scale(520, dpi)
					relocate(a.hwnd, r, 0)
					return nativeShot(u, "ai-compact")
				}); err != nil {
					return err
				}
			}
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		if err := nativeWait(a, "AI returns to settings", func(u *nativeUI) bool {
			return u.panel == "settings" && !a.prefs.AllowAI
		}); err != nil {
			return err
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		return nativeWait(a, "unchanged report", func(u *nativeUI) bool {
			return u.panel == "" && u.hero == "天使" && u.page == 2 && u.result == "胜"
		})
	}, initial)
}
