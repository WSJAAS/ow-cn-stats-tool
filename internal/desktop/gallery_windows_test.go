// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"strconv"
	"testing"
)

func TestRankIndex(t *testing.T) {
	if len(rankNames) != 9 || len(rankOutfits) != len(rankNames) {
		t.Fatal("expected all nine tiers")
	}
	costumes := map[string]bool{}
	for i, name := range rankNames {
		if _, ok := tiers[name]; !ok {
			t.Fatalf("missing tier color: %s", name)
		}
		for _, text := range []string{name, " " + name + " 2 ", name + "5"} {
			if rankIndex(text) != i {
				t.Errorf("%q should select %d", text, i)
			}
		}
		gear := rankOutfits[i].name
		if gear == "" || costumes[gear] {
			t.Fatalf("missing or repeated costume: %s", gear)
		}
		costumes[gear] = true
	}
	for _, text := range []string{"", "未定级", "未知", "钻石级", "白银 10", "大师 0", "宗师 6", "英杰骑士"} {
		if rankIndex(text) != -1 {
			t.Errorf("unexpected tier mapping for %q", text)
		}
	}
}

func TestWin32Gallery(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := click("settings"); err != nil {
			return err
		}
		if err := nativeWait(a, "settings editors", func(u *nativeUI) bool { return u.edits["keyMini"] != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			u.setValue("keyMini", "Alt+F9")
			u.draft.Opacity = 85
			return nativeClick(u, "about")
		}); err != nil {
			return err
		}
		if err := click("gallery"); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if u.panel != "gallery" || u.galleryRank != 0 {
				return fmt.Errorf("about should start at bronze")
			}
			for i := range rankNames {
				if err := nativeClick(u, "gallery-"+strconv.Itoa(i)); err != nil {
					return err
				}
				if u.galleryRank != i {
					return fmt.Errorf("selected %d instead of %d", u.galleryRank, i)
				}
			}
			return nativeShot(u, "gallery")
		}); err != nil {
			return err
		}
		if err := pressKey(a, 27); err != nil {
			return err
		}
		if err := nativeWait(a, "return to about", func(u *nativeUI) bool { return u.panel == "about" }); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := nativeWait(a, "restore settings draft", func(u *nativeUI) bool {
			return u.panel == "settings" && u.value("keyMini") == "Alt+F9" && u.draft.Opacity == 85
		}); err != nil {
			return err
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		return onUI(a, func() error {
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			a.prefs.Theme = "dark"
			u.applyTheme()
			u.openGallery("翡翠 3")
			if u.galleryRank != 4 {
				return fmt.Errorf("did not select the current rank")
			}
			if err := nativeShot(u, "gallery-compact"); err != nil {
				return err
			}
			if err := nativeClick(u, "galleryClose"); err != nil {
				return err
			}
			if u.panel != "" {
				return fmt.Errorf("gallery opened from main did not return to main")
			}
			return nil
		})
	})
}
