package config_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"ow-cn-stats-tool/internal/config"
)

func TestSettingsAndHotkeys(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	p := config.Load(file)
	if p.MainKey != "" || p.MiniKey != "" || p.Theme != "system" || p.Scale != "auto" || p.Opacity != 100 || p.DisableArchive || p.ReduceMotion {
		t.Fatalf("首次启动 %+v", p)
	}
	p.MainKey = "Ctrl+Shift+O"
	p.MiniKey = "Alt+F12"
	p.Theme = "dark"
	p.Scale = "large"
	p.Opacity = 70
	p.DisableArchive, p.ReduceMotion = true, true
	if e := config.Save(file, p); e != nil || p != config.Load(file) {
		t.Fatal(e)
	}
	badScale := p
	badScale.Scale = "huge"
	if config.Save(file, badScale) == nil {
		t.Fatal("接受了无效界面缩放")
	}
	if e := os.WriteFile(file, []byte(`{"theme":"light","opacity":90}`), 0600); e != nil {
		t.Fatal(e)
	}
	if legacy := config.Load(file); legacy.Scale != "auto" || legacy.Theme != "light" || legacy.Opacity != 90 || legacy.DisableArchive || legacy.ReduceMotion {
		t.Fatalf("旧版配置兼容性异常 %+v", legacy)
	}
	for _, bad := range []string{"O", "Alt+F4", "Shift+O", "Ctrl+Ctrl+O", "Ctrl+Shift+o", "Ctrl+A+B", "Win+Q"} {
		p.MiniKey = bad
		if config.Save(file, p) == nil {
			t.Fatal("接受了无效或重复的热键", bad)
		}
	}
}

func TestLegacyCloseSettingIsIgnored(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	for _, legacy := range []string{"false", "true"} {
		raw := `{"exitOnClose":` + legacy + `,"theme":"dark","opacity":85,"disableArchive":true,"mainKey":"Alt+F9"}`
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		p := config.Load(file)
		if p.Theme != "dark" || p.Opacity != 85 || !p.DisableArchive || p.MainKey != "Alt+F9" {
			t.Fatalf("legacy file dropped other settings: %+v", p)
		}
		if err := config.Save(file, p); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(file)
		if err != nil || bytes.Contains(b, []byte("exitOnClose")) {
			t.Fatal("obsolete close switch persisted", err)
		}
	}
}

func TestUpdateCheckPreferences(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	for _, raw := range []string{`{}`, `{"theme":"dark","opacity":100}`} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if config.Load(file).DisableUpdateCheck {
			t.Fatal("existing installs should receive update reminders")
		}
	}
	p := config.Default()
	p.DisableUpdateCheck = true
	if err := config.Save(file, p); err != nil || config.Load(file) != p {
		t.Fatal("update preference didn't survive a restart", err)
	}
	if err := os.WriteFile(file, []byte(`{"disableUpdateCheck":true,"theme":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !config.Load(file).DisableUpdateCheck {
		t.Fatal("invalid theme undid update opt-out")
	}
}

func TestArchivePrivacyOnSettingsFallback(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	if got := config.Load(file); got != config.Default() {
		t.Fatal("首次启动应使用正常默认设置", got)
	}
	paused := config.Default()
	paused.DisableArchive = true
	unreadable := paused
	unreadable.DisableUpdateCheck = true
	if got := config.Load(dir); got != unreadable {
		t.Fatal("无法读取配置时应暂停自动归档和更新检查", got)
	}
	for _, tc := range []struct {
		name, raw string
		want      config.Settings
	}{
		{"invalid opacity", `{"disableArchive":true,"opacity":69}`, paused},
		{"invalid shortcut", `{"mainKey":"O","disableArchive":true}`, paused},
		{"invalid theme", `{"theme":"unknown","disableArchive":false}`, config.Default()},
		{"invalid type disabled", `{"scale":42,"disableArchive":true}`, paused},
		{"invalid type enabled", `{"scale":42,"disableArchive":false}`, config.Default()},
		{"invalid privacy", `{"disableArchive":"false"}`, paused},
		{"null privacy", `{"disableArchive":null}`, paused},
		{"null document", "null", unreadable},
		{"broken document", `{"disableArchive":false,`, unreadable},
		{"empty document", "", unreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			if got := config.Load(file); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestFirstRunDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LOCALAPPDATA", home)
	d, e := config.Directory()
	if e != nil {
		t.Fatal(e)
	}
	if d != filepath.Join(home, config.Product) {
		t.Fatal("写入目录错误")
	}
	s, e := os.Stat(d)
	if e != nil || !s.IsDir() {
		t.Fatal("首次启动未能创建本地目录", e)
	}
}

func TestDesktopUserDirectory(t *testing.T) {
	if os.Getenv("OW_TEST_PATH") != "1" {
		t.Skip("仅发行版目录验收")
	}
	d, e := config.Directory()
	if e != nil {
		t.Fatalf("当前用户目录不可用 %v", e)
	}
	if d != filepath.Join(os.Getenv("LOCALAPPDATA"), config.Product) {
		t.Fatal("数据位置与预期不符")
	}
	f, e := os.CreateTemp(d, ".write-check-*")
	if e != nil {
		t.Fatal(e)
	}
	f.Close()
	if e = os.Remove(f.Name()); e != nil {
		t.Fatal(e)
	}
}

func TestPortableOnUnusableDataRoot(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "OWStats.exe")
	home := filepath.Join(root, "unusable")
	if err := os.WriteFile(home, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	dir, e := config.ResolveDirectory(exe, home)
	if e != nil || dir != filepath.Join(root, "data") {
		t.Fatal("便携目录回退失败", dir, e)
	}
	if b, e := os.ReadFile(home); e != nil || string(b) != "unchanged" {
		t.Fatal("覆盖了原始位置")
	}
	if e = os.WriteFile(filepath.Join(root, "portable.flag"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if next, e := config.ResolveDirectory(exe, t.TempDir()); e != nil || dir != next {
		t.Fatal("便携标志未生效")
	}
}
