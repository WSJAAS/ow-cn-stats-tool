// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/config"
)

// Only two tank games on the first page. The third one must be found on
// page two without navigating the main window or fetching any real data.
type miniReports struct{ mockReports }

func (m miniReports) RoundTrip(r *http.Request) (*http.Response, error) {
	if path.Base(r.URL.Path) != "queryMatchList" {
		return m.mockReports.RoundTrip(r)
	}
	q := r.URL.Query()
	base, mode := 10, "SportPreset"
	var roles []string
	switch q.Get("gameMode") + "/" + q.Get("page") {
	case "sport/1":
		roles = []string{"tank", "dps", "healer", "tank", "dps", "healer", "dps", "healer"}
	case "sport/2":
		base, roles = 20, []string{"tank", "healer", "dps"}
	case "leisure/1":
		base, mode, roles = 30, "QuickPreset", []string{"dps", "healer", "tank"}
	}
	heroes := map[string]string{"tank": "莱因哈特", "dps": "猎空", "healer": "天使"}
	rows := make([]map[string]any, len(roles))
	for i, role := range roles {
		ret, kills := []int{1, -1, 1}[i%3], 18-i
		if mode == "QuickPreset" {
			ret, kills = []int{-1, 1, -1}[i], 9+i
		}
		rows[i] = map[string]any{
			"matchId": strconv.Itoa(base + i), "gameMode": mode, "roleType": role,
			"heroName": heroes[role], "mapName": []string{"国王大道", "多拉多", "伊利奥斯", "漓江塔"}[(base-10+i)%4],
			"matchRet": ret, "teamScore": 2 + ret, "opponentScore": 2,
			"kill": kills, "assist": 8 + i, "death": i + 3, "heroDamage": 8095 - i*712,
			"cure": i * 1450, "resistDamage": 5200 - i*470, "gameTimeSec": 804 - 30*i,
			"beginTs": 1797603300000 - (base-10+i)*1800000,
		}
	}
	body, err := json.Marshal(map[string]any{"code": 0, "data": rows})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
}

func miniSignIn(a *App) error {
	u := a.main.(*nativeUI)
	if err := onUI(a, func() error { return nativeClick(u, "manual") }); err != nil {
		return err
	}
	if err := nativeWait(a, "manual form", func(u *nativeUI) bool { return u.edits["token"] != nil }); err != nil {
		return err
	}
	if err := onUI(a, func() error {
		u.setValue("role", "12345")
		u.setValue("token", "fixture")
		return nativeClick(u, "loginSubmit")
	}); err != nil {
		return err
	}
	if err := nativeWait(a, "competitive page", func(u *nativeUI) bool { return len(u.rows) == 8 }); err != nil {
		return err
	}
	return nil
}
func TestWin32MiniWorkflow(t *testing.T) {
	prefs := config.Default()
	prefs.Theme = "light"
	nativeRun(t, nil, miniReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := miniSignIn(a); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		for _, step := range []struct {
			button, mode, role, shot string
			ids                      [3]string
		}{
			{"mini", "sport", "", "mini-competitive", [3]string{"10", "11", "12"}},
			{"miniRole-tank", "sport", "tank", "mini-role", [3]string{"10", "13", "20"}},
			{"miniRole-dps", "sport", "dps", "", [3]string{"11", "14", "16"}},
			{"miniRole-healer", "sport", "healer", "", [3]string{"12", "15", "17"}},
			{"miniRole-healer", "sport", "", "", [3]string{"10", "11", "12"}},
			{"miniMode-leisure", "leisure", "", "mini-leisure", [3]string{"30", "31", "32"}},
			{"miniMode-sport", "sport", "", "", [3]string{"10", "11", "12"}},
		} {
			if err := onUI(a, func() error {
				switching := step.mode != u.mode
				if err := nativeClick(u, step.button); err != nil {
					return err
				}
				// Still on the UI thread, before even a cached response can arrive.
				if switching && len(u.miniMatches()) != 0 {
					return fmt.Errorf("%s retained stale rows", step.button)
				}
				return nil
			}); err != nil {
				return err
			}
			if err := nativeWait(a, step.button, func(u *nativeUI) bool {
				rows := u.miniMatches()
				if !u.mini || u.panel != "" || u.listBusy || u.motion.armed || u.mode != step.mode || u.miniRole != step.role || len(rows) != 3 {
					return false
				}
				for i, row := range rows {
					if row.ID != step.ids[i] || step.role != "" && row.RoleType != step.role {
						return false
					}
				}
				return step.mode != "leisure" || (rows[0].Result == "负" && rows[0].Kill == "9")
			}); err != nil {
				return err
			}
			if step.shot != "" {
				if err := onUI(a, func() error { return nativeShot(u, step.shot) }); err != nil {
					return err
				}
			}
		}
		// Rapid retargeting must keep only the final request and stop the
		// animation timer without changing the user's real system preference.
		if err := onUI(a, func() error {
			for _, id := range []string{"miniMode-leisure", "miniMode-sport", "miniRole-dps", "miniRole-healer", "miniAll"} {
				if err := nativeClick(u, id); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "latest choice", func(u *nativeUI) bool {
			rows := u.miniMatches()
			return !u.listBusy && !u.miniSearching && !u.motion.armed && u.mode == "sport" && u.miniRole == "" && len(rows) == 3 && rows[0].ID == "10"
		}); err != nil {
			return err
		}
		// Compact and enlarged layouts must keep all three rows selectable.
		if err := onUI(a, func() error {
			orig := bounds(a.hwnd)
			defer relocate(a.hwnd, orig, 0)
			defer func() { a.prefs.Theme = "light"; u.applyTheme() }()
			a.prefs.Theme = "dark"
			u.applyTheme()
			for _, size := range [][2]int32{{328, 225}, {432, 340}} {
				area, dpi := monitorFor(orig)
				if size[0] > 360 {
					area, dpi = monitorFor(Rect{-2400, 50, -2300, 150})
				}
				dest := Place(Placement{X: area.Left + 50, Y: area.Top + 50, W: size[0], H: size[1]}, area, dpi, true)
				relocate(a.hwnd, dest, 0)
				user.NewProc("UpdateWindow").Call(a.hwnd)
				for _, id := range []string{"miniMode-sport", "miniMode-leisure", "miniRole-tank", "miniRole-dps", "miniRole-healer", "miniMatch-10", "miniMatch-11", "miniMatch-12", "quick", "miniSelf", "miniCopy", "settings", "main", "miniMin", "miniClose", "resize"} {
					idx := slices.IndexFunc(u.hits, func(t target) bool { return t.id == id && t.run != nil })
					if idx < 0 {
						return fmt.Errorf("missing %s at %v", id, size)
					}
					hit := u.hits[idx]
					if u.at(hit.x+hit.w/2, hit.y+hit.h/2).id != id {
						return fmt.Errorf("covered %s at %v", id, size)
					}
				}
				t.Log("mini", size, "DPI", dpiOf(a.hwnd), "animation", u.animations)
				if err := nativeShot(u, fmt.Sprintf("mini-%d", size[0])); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := click("main"); err != nil {
			return err
		}
		if err := nativeWait(a, "back to main report", func(u *nativeUI) bool {
			return !u.mini && u.panel == "" && u.mode == "sport" && u.page == 1
		}); err != nil {
			return err
		}
		if err := wheelToEnd(a); err != nil {
			return err
		}
		if err := click("next"); err != nil {
			return err
		}
		if err := nativeWait(a, "second page", func(u *nativeUI) bool {
			return u.page == 2 && len(u.rows) == 3 && u.rows[0].ID == "20" && !slices.ContainsFunc(u.rows, func(row reportRow) bool { return row.pending })
		}); err != nil {
			return err
		}
		var before []reportRow
		if err := onUI(a, func() error { before = slices.Clone(u.rows); return nativeClick(u, "settings") }); err != nil {
			return err
		}
		if err := click("mini"); err != nil {
			return err
		}
		if err := nativeWait(a, "first page in mini", func(u *nativeUI) bool {
			rows := u.miniMatches()
			return u.mini && u.panel == "" && !u.motion.armed && len(rows) == 3 && rows[0].ID == "10"
		}); err != nil {
			return err
		}
		if err := click("miniMatch-10"); err != nil {
			return err
		}
		if err := nativeWait(a, "first page scoreboard", func(u *nativeUI) bool {
			return !u.mini && u.panel == "" && u.detail != nil && u.detail.ID == "10" && !u.motion.armed
		}); err != nil {
			return err
		}
		if err := click("scoreClose"); err != nil {
			return err
		}
		return onUI(a, func() error {
			if u.detail != nil || u.page != 2 || !reflect.DeepEqual(before, u.rows) {
				return fmt.Errorf("opening match 10 changed the original page %d", u.page)
			}
			return nil
		})
	}, prefs)
}

// Fail only the first supplemental page and the first switch to leisure.
// No synthetic failure should replace the visible matches or original mode.
type retryMiniReports struct {
	miniReports
	older, leisure atomic.Int32
}

func (r *retryMiniReports) RoundTrip(req *http.Request) (*http.Response, error) {
	if path.Base(req.URL.Path) == "queryMatchList" {
		q := req.URL.Query()
		if q.Get("page") == "2" && r.older.Add(1) == 1 || q.Get("gameMode") == "leisure" && r.leisure.Add(1) == 1 {
			return nil, io.ErrUnexpectedEOF
		}
	}
	return r.miniReports.RoundTrip(req)
}
func TestWin32MiniRecovery(t *testing.T) {
	wire := &retryMiniReports{}
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := miniSignIn(a); err != nil {
			return err
		}
		for _, id := range []string{"settings", "mini", "miniRole-tank"} {
			if err := click(id); err != nil {
				return err
			}
		}
		if err := nativeWait(a, "retain two tank matches", func(u *nativeUI) bool { return u.miniMoreError != "" && len(u.miniMatches()) == 2 }); err != nil {
			return err
		}
		if err := click("retry"); err != nil {
			return err
		}
		if err := nativeWait(a, "complete tank list", func(u *nativeUI) bool {
			return u.miniMoreError == "" && len(u.miniMatches()) == 3 && wire.older.Load() == 2
		}); err != nil {
			return err
		}
		if err := click("miniAll"); err != nil {
			return err
		}
		if err := click("miniMode-leisure"); err != nil {
			return err
		}
		if err := nativeWait(a, "restore competitive selection", func(u *nativeUI) bool {
			return u.reportError != "" && u.targetMode() == "sport" && len(u.miniMatches()) == 3
		}); err != nil {
			return err
		}
		if err := click("retry"); err != nil {
			return err
		}
		if err := nativeWait(a, "retry leisure only", func(u *nativeUI) bool { return u.reportError == "" && u.mode == "leisure" && wire.leisure.Load() == 2 }); err != nil {
			return err
		}
		if err := click("miniSelf"); err != nil {
			return err
		}
		if err := nativeWait(a, "keep mode on shortcut", func(u *nativeUI) bool {
			return !u.profileBusy && !u.listBusy && u.mode == "leisure" && len(u.miniMatches()) == 3
		}); err != nil {
			return err
		}
		return onUI(a, func() error {
			if err := nativeClick(u, "miniRole-dps"); err != nil {
				return err
			}
			a.hide()
			if u.motion.armed || u.miniSearching || u.miniReq.cancel != nil {
				return fmt.Errorf("hidden mini kept running")
			}
			if !expectTestTray() {
				if !a.mini || first(procIsIconic.Call(a.hwnd)) == 0 {
					return fmt.Errorf("lost mini window without a tray")
				}
				procShow.Call(a.hwnd, swRestore)
				if !u.mini || u.miniRole != "dps" || first(procIsIconic.Call(a.hwnd)) != 0 {
					return fmt.Errorf("restore lost mini role selection")
				}
			}
			return nil
		})
	})
}
