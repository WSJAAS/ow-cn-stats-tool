// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/config"
)

func TestWin32GuideOfflineAbilities(t *testing.T) {
	initial := config.Default()
	initial.Theme = "dark"
	wire := &guideFixture{}
	wire.offline.Store(true)
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := onUI(a, func() error {
			u.openSettings()
			u.openGuide("")
			u.guide.query = "迅影疾行"
			u.submitGuide()
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "signed-out ability book", func(u *nativeUI) bool {
			return u.guide.busy == 0 && u.guide.hero.Name == "血律" && u.guide.partial
		}); err != nil {
			return err
		}
		return onUI(a, func() error {
			if err := nativeShot(u, "guide-offline-dark"); err != nil {
				return err
			}
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			if err := nativeShot(u, "guide-offline-compact"); err != nil {
				return err
			}
			if err := nativeClick(u, "guideAbilityNext"); err != nil {
				return err
			}
			if u.guide.book.skills[u.guide.book.index].Name != "焕生无人机" {
				return errors.New("compact navigation skipped an ability")
			}
			if err := nativeClick(u, "guideAbilityPrev"); err != nil {
				return err
			}
			user.NewProc("UpdateWindow").Call(a.hwnd)
			if u.maxScroll < 100 {
				return errors.New("last rows are unreachable in compact view")
			}
			u.scrollPanel = u.maxScroll
			u.redraw()
			user.NewProc("UpdateWindow").Call(a.hwnd)
			last := fmt.Sprintf("guideFact-%d", len(u.guide.book.facts)-1)
			found := false
			for _, h := range u.hits {
				if h.id == last && h.h >= 30 {
					found = true
				}
			}
			if !found {
				return errors.New("last fact is clipped")
			}
			return nativeShot(u, "guide-offline-scroll")
		})
	}, initial)
}

func TestGuideOfflineSkillReader(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	wire.offline.Store(true)
	u.a.publicTransport, u.a.prefs = wire, config.Default()
	u.openSettings()
	u.openGuide("")
	v := &u.guide
	v.query, v.role = "屏障发射器", "tank"
	u.submitGuide()
	guideDrain(t, u)
	if v.hero.Name != "温斯顿" || !v.partial || v.tab != "book" {
		t.Fatalf("offline search opened %s / %s", v.hero.Name, v.tab)
	}
	render := func(w, h int) {
		u.hits = nil
		u.area = region{0, 0, w, h}
		u.layout(w, h)
		u.drawWindowButtons(w)
	}
	click := func(id string) {
		t.Helper()
		for _, hit := range u.hits {
			if hit.id == id && hit.run != nil && u.at(hit.x+hit.w/2, hit.y+hit.h/2).id == id {
				hit.run()
				return
			}
		}
		t.Fatalf("missing or covered %s in %s", id, v.tab)
	}
	render(1024, 710)
	body := fmt.Sprint(v.layout.rows)
	if !strings.Contains(body, "球形屏障") || strings.Contains(body, "https://") || wire.patch.Load() != 0 {
		t.Fatalf("offline text, privacy or unexpected traffic: %s", body)
	}
	click("guideAbility-0")
	render(1024, 710)
	if !strings.Contains(fmt.Sprint(v.layout.rows), "电击") {
		t.Fatal("changing ability did not update its effect")
	}
	click("guideAbility-2")
	render(1024, 710)
	click("guideFact-0")
	guideDrain(t, u)
	render(1024, 710)
	rows := fmt.Sprint(v.layout.rows)
	if !strings.Contains(rows, "离线") || !strings.Contains(rows, "625点") || strings.Contains(rows, "特斯拉炮") ||
		strings.Contains(rows, "6v6") || strings.Contains(rows, "2026-09-09") {
		t.Fatalf("offline drill-down lost date, skill or mode: %s", rows)
	}
	click("guideBack")
	render(672, 421)
	click("guideAbilityHistory")
	guideDrain(t, u)
	render(672, 421)
	if v.tab != "changes" || v.history.problem == "" {
		t.Fatal("failed month request was not reported")
	}
	click("guideBack")
	render(672, 421)
	if v.tab != "book" || !strings.Contains(fmt.Sprint(v.layout.rows), "球形屏障") {
		t.Fatal("back did not restore the selected skill")
	}
	click("guideTab-changes")
	if v.book.filter != "" {
		t.Fatal("opening the hero's full history retained the drill-down filter")
	}
	click("guideBack")
	if v.hero.Key != "" || v.role != "tank" || v.query != "屏障发射器" {
		t.Fatal("back lost the original search")
	}
}
