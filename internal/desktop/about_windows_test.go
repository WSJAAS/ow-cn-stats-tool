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
		if err := checkControls("settings-compact", "privacy", "logs", "about", "saveSettings", "resetSettings", "reduceMotion", "selOpacity"); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.setValue("keyMain", "Ctrl+Alt+H"); u.draft.Opacity = 75; return nil }); err != nil {
			return err
		}
		if err := click("reduceMotion"); err != nil {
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
		if err := nativeWait(a, "return to settings", func(u *nativeUI) bool {
			return u.panel == "settings" && u.value("keyMain") == "Ctrl+Alt+H" && u.draft.ReduceMotion && u.draft.Opacity == 75
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error { u.setValue("keyMain", ""); return nativeClick(u, "saveSettings") }); err != nil {
			return err
		}
		if err := nativeWait(a, "saved appearance", func(u *nativeUI) bool { return !u.saving && u.panel == "" }); err != nil {
			return err
		}
		stored = config.Load(filepath.Join(a.dir, "settings.json"))
		if !stored.ReduceMotion || !stored.DisableArchive || stored.Opacity != 75 {
			return fmt.Errorf("settings mismatch: %+v", stored)
		}
		return nil
	})
}
