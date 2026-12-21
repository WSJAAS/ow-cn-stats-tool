package config

import (
	"encoding/json"
	"errors"
	"os"
	"ow-cn-stats-tool/internal/localfile"
	"path/filepath"
	"strconv"
	"strings"
)

const Product = "ow-cn-stats-tool"

func Directory() (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	return ResolveDirectory(exe, os.Getenv("LOCALAPPDATA"))
}

// ReadOnlyDirectory locates a sibling desktop installation without creating
// directories or performing a write probe. Missing settings grant no access.
func ReadOnlyDirectory() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return readOnlyDirectory(exe, os.Getenv("LOCALAPPDATA")), nil
}

func readOnlyDirectory(exe, home string) string {
	base := filepath.Dir(exe)
	if !portable(base) && home != "" {
		return filepath.Join(home, Product)
	}
	return filepath.Join(base, "data")
}

func portable(base string) bool {
	flag, err := os.Stat(filepath.Join(base, "portable.flag"))
	return err == nil && flag.Mode().IsRegular() && flag.Size() == 0
}

// ResolveDirectory checks a real write before opening SQLite and WebView2.
// A directory can exist but be read-only for a newly launched desktop process.
func ResolveDirectory(exe, home string) (string, error) {
	base := filepath.Dir(exe)
	if !portable(base) && home != "" {
		root := filepath.Join(home, Product)
		if probeDirectory(root) == nil {
			return root, nil
		}
	}
	root := filepath.Join(base, "data")
	if err := probeDirectory(root); err != nil {
		return "", err
	}
	return root, nil
}
func probeDirectory(root string) error {
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(root, ".write-check-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write([]byte{1})
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

type Settings struct {
	Theme              string `json:"theme"`
	Scale              string `json:"scale,omitempty"`
	MainKey            string `json:"mainKey"`
	MiniKey            string `json:"miniKey"`
	Opacity            int    `json:"opacity"`
	ExitOnClose        bool   `json:"exitOnClose"`
	Collapsed          bool   `json:"collapsed"`
	DisableArchive     bool   `json:"disableArchive,omitempty"`
	AllowAI            bool   `json:"allowAI,omitempty"`
	ReduceMotion       bool   `json:"reduceMotion,omitempty"`
	DisableUpdateCheck bool   `json:"disableUpdateCheck,omitempty"`
}

func Default() Settings { return Settings{Theme: "system", Scale: "auto", Opacity: 100} }
func Load(file string) Settings {
	fallback := Default()
	b, e := os.ReadFile(file)
	if errors.Is(e, os.ErrNotExist) {
		return fallback
	}
	// Read privacy separately so an invalid theme, opacity or hotkey cannot
	// undo an opt-out. Only a missing field gets the legacy default.
	var privacy *struct {
		DisableArchive     json.RawMessage `json:"disableArchive"`
		AllowAI            json.RawMessage `json:"allowAI"`
		DisableUpdateCheck json.RawMessage `json:"disableUpdateCheck"`
	}
	if e != nil || json.Unmarshal(b, &privacy) != nil || privacy == nil {
		fallback.DisableArchive = true
		fallback.DisableUpdateCheck = true
		return fallback
	}
	// Keep the opt-out even if an unrelated appearance preference is invalid.
	switch string(privacy.DisableUpdateCheck) {
	case "", "false":
	default:
		fallback.DisableUpdateCheck = true
	}
	switch string(privacy.DisableArchive) {
	case "", "false":
	case "true":
		fallback.DisableArchive = true
	default:
		fallback.DisableArchive = true
		return fallback
	}
	p := fallback
	if json.Unmarshal(b, &p) != nil || p.Check() != nil {
		return fallback
	}
	// A null value does not reset a previously decoded bool. Require the
	// effective value to be an explicit opt-in.
	p.AllowAI = string(privacy.AllowAI) == "true"
	if p.Scale == "" {
		p.Scale = "auto"
	}
	return p
}
func Save(file string, p Settings) error {
	if p.Scale == "" {
		p.Scale = "auto"
	}
	if e := p.Check(); e != nil {
		return e
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	return localfile.Write(file, b)
}
func (p Settings) Check() error {
	if p.Theme != "system" && p.Theme != "dark" && p.Theme != "light" || p.Opacity > 100 || p.Opacity < 70 {
		return errors.New("主题或透明度超出范围")
	}
	switch p.Scale {
	case "", "auto", "compact", "standard", "large":
	default:
		return errors.New("界面缩放超出范围")
	}
	a, e := ParseKey(p.MainKey)
	if e != nil {
		return e
	}
	b, e := ParseKey(p.MiniKey)
	if e != nil {
		return e
	}
	if a == b && a.Key != 0 {
		return errors.New("两项热键不能相同")
	}
	return nil
}

type Hotkey struct{ Mods, Key uint32 }

func ParseKey(s string) (Hotkey, error) {
	var k Hotkey
	if s == "" {
		return k, nil
	}
	bad := errors.New("请用 Ctrl 或 Alt 搭配字母、数字或 F1–F12，可加 Shift")
	parts := strings.Split(strings.ToUpper(s), "+")
	for _, part := range parts[:len(parts)-1] {
		flag := map[string]uint32{"CTRL": 2, "ALT": 1, "SHIFT": 4}[part]
		if flag == 0 || k.Mods&flag != 0 {
			return Hotkey{}, bad
		}
		k.Mods |= flag
	}
	if k.Mods&3 == 0 {
		return Hotkey{}, bad
	}
	key := parts[len(parts)-1]
	if len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= '0' && key[0] <= '9') {
		k.Key = uint32(key[0])
	} else if strings.HasPrefix(key, "F") {
		n, e := strconv.Atoi(key[1:])
		if e != nil || n < 1 || n > 12 {
			return Hotkey{}, bad
		}
		k.Key = uint32(111 + n)
	} else {
		return Hotkey{}, bad
	}
	if k.Mods == 1 && k.Key == 115 {
		return Hotkey{}, errors.New("Alt+F4 已用于关闭窗口")
	}
	return k, nil
}
