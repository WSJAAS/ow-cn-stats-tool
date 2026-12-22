// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/config"
)

// Also exercise the fallback painter at the smallest logical client size,
// without a live account, an interactive desktop or a shell notification area.
func TestSettingsMenuAtMinimumSize(t *testing.T) {
	u := patchCanvas(t)
	u.a.prefs = config.Default()
	u.signedIn = true
	u.account = "设置测试#1234"
	u.query = "还没提交的搜索"
	u.openSettings()
	for _, palette := range []palette{lightColors, darkColors} {
		u.c = palette
		check := func(ids ...string) {
			t.Helper()
			u.hits = nil
			u.area = region{0, 0, 672, 421}
			u.drawPanel(672, 421)
			u.drawWindowButtons(672)
			for _, id := range ids {
				i := slices.IndexFunc(u.hits, func(h target) bool { return h.id == id && h.run != nil })
				if i < 0 {
					t.Fatalf("missing %s in %s", id, u.panel)
				}
				h := u.hits[i]
				if h.h < 26 || u.at(h.x+h.w/2, h.y+h.h/2).id != id {
					t.Fatalf("covered %s in %s", id, u.panel)
				}
			}
		}
		check("manual", "check", "logout", "archives", "guide", "ai", "mini", "pin", "preferences", "privacy", "logs", "about", "exit", "panelClose")
		u.openSettingsPage("preferences")
		check("settings", "theme-system", "theme-light", "theme-dark", "selScale", "selOpacity", "edit-keyMain", "edit-keyMini", "systemMotion", "reduceMotion", "resetSettings", "saveSettings")
		if slices.ContainsFunc(u.hits, func(h target) bool { return h.id == "exitOnClose" || h.id == "hideOnClose" }) {
			t.Fatal("obsolete close behavior control is still active")
		}
		u.setValue("keyMain", "Alt+F9")
		u.draft.Theme = "dark"
		u.goBack()
		u.openAI()
		u.goBack()
		if u.panel != "settings" || u.draft.MainKey != "Alt+F9" || u.draft.Theme != "dark" || !preferencesChanged(u.draft, u.a.prefs) || u.a.prefs != config.Default() {
			t.Fatal("return from AI overwrote the preference draft")
		}
		u.goBack()
		if u.panel != "" || u.query != "还没提交的搜索" {
			t.Fatal("lost original search")
		}
		u.openSettings()
		if u.draft != u.a.prefs {
			t.Fatal("discarded draft survived closing settings")
		}
	}
}

func TestAboutVersionResource(t *testing.T) {
	if v := executableVersion(filepath.Join(t.TempDir(), "absent.exe")); v != "开发构建" {
		t.Fatalf("unexpected fallback: %q", v)
	}
	// Do not make a build depend on the previous, possibly older EXE.
	path := os.Getenv("OW_TEST_RELEASE_EXE")
	if path == "" {
		return
	}
	resource, err := os.ReadFile(filepath.Join("..", "..", "assets", "app.rc"))
	if err != nil {
		t.Fatal(err)
	}
	version := executableVersion(path)
	if !strings.HasPrefix(version, "v") || !strings.Contains(string(resource), "VALUE \"ProductVersion\", \""+strings.TrimPrefix(version, "v")+"\\0\"") {
		t.Fatalf("ProductVersion differs from the release binary: %q", version)
	}
}

// The test uses a temporary settings file. Do not open external pages,
// modify the clipboard, clear any database or register a real shortcut.
func TestWin32SettingsDetails(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		checkControls := func(name string, ids ...string) error {
			return onUI(a, func() error {
				user.NewProc("UpdateWindow").Call(a.hwnd)
				for _, id := range ids {
					i := slices.IndexFunc(u.hits, func(hit target) bool { return hit.id == id && hit.run != nil })
					if i < 0 {
						return fmt.Errorf("missing %s on %s", id, name)
					}
					hit := u.hits[i]
					if hit.h < 26 || u.at(hit.x+hit.w/2, hit.y+hit.h/2).id != id {
						return fmt.Errorf("clipped or obscured %s on %s", id, name)
					}
				}
				return nativeShot(u, name)
			})
		}
		if err := onUI(a, func() error {
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			return nativeClick(u, "settings")
		}); err != nil {
			return err
		}
		if err := checkControls("settings-compact", "panelClose", "manual", "exit", "archives", "ai", "mini", "pin", "preferences", "privacy", "logs", "about"); err != nil {
			return err
		}
		for _, want := range []bool{true, false} {
			if err := click("pin"); err != nil {
				return err
			}
			if err := onUI(a, func() error {
				exStyle := first(user.NewProc("GetWindowLongPtrW").Call(a.hwnd, ^uintptr(19)))
				if a.pin != want || (exStyle&8 != 0) != want || u.panel != "settings" {
					return fmt.Errorf("pin=%v, extended style=%x, settings panel=%s", a.pin, exStyle, u.panel)
				}
				return nil
			}); err != nil {
				return err
			}
		}
		if err := onUI(a, func() error {
			if u.panel != "settings" || u.edits["keyMain"] != nil || u.edits["keyMini"] != nil ||
				slices.ContainsFunc(u.hits, func(hit target) bool { return hit.id == "saveSettings" || hit.id == "resetSettings" }) {
				return fmt.Errorf("preference editors or actions leaked into settings home")
			}
			return nativeClick(u, "preferences")
		}); err != nil {
			return err
		}
		if err := checkControls("preferences-compact", "settings", "saveSettings", "resetSettings", "reduceMotion", "selOpacity", "theme-system", "theme-light", "theme-dark", "selScale", "systemMotion"); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.setValue("keyMain", "Ctrl+Alt+H"); u.draft.Opacity = 75; return nil }); err != nil {
			return err
		}
		if err := click("reduceMotion"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("about"); err != nil {
			return err
		}
		if err := checkControls("about", "repo", "copyRepo", "issues", "settings"); err != nil {
			return err
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("privacy"); err != nil {
			return err
		}
		if err := checkControls("privacy", "archiveAuto", "archives", "clearArchives", "purge", "settings"); err != nil {
			return err
		}
		if err := click("archiveAuto"); err != nil {
			return err
		}
		if err := nativeWait(a, "privacy choice committed", func(u *nativeUI) bool { return !u.panelBusy && u.a.prefs.DisableArchive }); err != nil {
			return err
		}
		stored := config.Load(filepath.Join(a.dir, "settings.json"))
		if !stored.DisableArchive || stored.MainKey != "" || stored.ReduceMotion || stored.Opacity != 100 {
			return fmt.Errorf("privacy applied unrelated settings: %+v", stored)
		}
		if err := click("settings"); err != nil {
			return err
		}
		if err := click("preferences"); err != nil {
			return err
		}
		if err := nativeWait(a, "return to preferences", func(u *nativeUI) bool {
			return u.panel == "preferences" && u.value("keyMain") == "Ctrl+Alt+H" && u.draft.ReduceMotion && u.draft.Opacity == 75
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.setValue("keyMain", ""); return nativeClick(u, "saveSettings") }); err != nil {
			return err
		}
		if err := nativeWait(a, "saved appearance returns to settings", func(u *nativeUI) bool {
			return !u.saving && u.panel == "settings" && u.edits["keyMain"] == nil && u.edits["keyMini"] == nil
		}); err != nil {
			return err
		}
		stored = config.Load(filepath.Join(a.dir, "settings.json"))
		if !stored.ReduceMotion || !stored.DisableArchive || stored.Opacity != 75 || stored.MainKey != "" {
			return fmt.Errorf("settings mismatch: %+v", stored)
		}
		if err := click("panelClose"); err != nil {
			return err
		}
		return nativeWait(a, "settings returns to the player search", func(u *nativeUI) bool {
			return u.panel == "" && u.edits["query"] != nil
		})
	})
}
