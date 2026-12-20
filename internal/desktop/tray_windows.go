package desktop

import (
	"errors"
	"strings"
	"unsafe"

	"ow-cn-stats-tool/internal/config"
)

type notifyData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	Balloon             uintptr
}

func newIcon(instance, size uintptr) uintptr {
	h := first(user.NewProc("LoadImageW").Call(instance, 1, 1, size, size, 0x8000))
	if h == 0 {
		h = first(user.NewProc("LoadIconW").Call(0, 32512))
	}
	return h
}

// Some shell surfaces query the HWND directly without checking the class
// icons. Use shared icon resources so switching monitors needs no DestroyIcon.
func (a *App) setWindowIcons() {
	dpi := dpiOf(a.hwnd)
	a.icon = newIcon(a.instance, uintptr(scale(32, dpi)))
	small := newIcon(a.instance, uintptr(scale(16, dpi)))
	const wmSetIcon = 0x80
	sendMessage.Call(a.hwnd, wmSetIcon, 1, a.icon)
	sendMessage.Call(a.hwnd, wmSetIcon, 0, small)
}

func (a *App) trayIcon(remove bool) {
	n := notifyData{Window: a.hwnd, ID: 1, Flags: 7, Callback: wmTray, Icon: a.icon}
	n.Size = uint32(unsafe.Sizeof(n))
	for i, r := range []rune(productTitle) {
		n.Tip[i] = uint16(r)
	}
	notify := shell.NewProc("Shell_NotifyIconW")
	if remove {
		notify.Call(2, uintptr(unsafe.Pointer(&n))) // NIM_DELETE
		a.tray = false
		return
	}
	// The shell may have restarted or dropped our icon. NIM_MODIFY also
	// confirms that there is still a real entry through which to restore.
	if a.tray && first(notify.Call(1, uintptr(unsafe.Pointer(&n)))) != 0 {
		return
	}
	a.tray = first(notify.Call(0, uintptr(unsafe.Pointer(&n)))) != 0 // NIM_ADD
}
func (a *App) menu() {
	var pt point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	handle := first(user.NewProc("CreatePopupMenu").Call())
	if handle == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(handle)
	add := user.NewProc("AppendMenuW")
	for i, title := range []string{"打开主窗口", "置顶小窗", "切换主题", "账号与设置", "", "退出飞天小鱿"} {
		if title == "" {
			add.Call(handle, 0x800, 0, 0)
			continue
		}
		add.Call(handle, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(title))))
	}
	procForeground.Call(a.hwnd)
	id := first(user.NewProc("TrackPopupMenu").Call(handle, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0))
	procPost.Call(a.hwnd, 0, 0, 0)
	switch id {
	case 1:
		a.show(false)
	case 2:
		a.show(true)
	case 3:
		a.notify("theme", "")
	case 4:
		a.show(false)
		a.notify("settings", "")
	case 6:
		a.quit()
	}
}
func (a *App) unregister() {
	for i, key := range a.activeKeys {
		if key != "" {
			procUnregisterKey.Call(a.hwnd, uintptr(i+1))
		}
	}
	a.activeKeys = [2]string{}
}

// Preferences survive a transient OS conflict. Track the live bindings separately.
func (a *App) register(p config.Settings) {
	a.unregister()
	for i, value := range []string{p.MainKey, p.MiniKey} {
		if value == "" {
			continue
		}
		k, err := config.ParseKey(value)
		if err == nil && first(procRegisterKey.Call(a.hwnd, uintptr(i+1), uintptr(k.Mods|0x4000), uintptr(k.Key))) != 0 {
			a.activeKeys[i] = value
		}
	}
}
func (a *App) hotkeyIssue() string {
	var conflicts []string
	if a.activeKeys[0] != a.prefs.MainKey {
		conflicts = append(conflicts, "主窗")
	}
	if a.activeKeys[1] != a.prefs.MiniKey {
		conflicts = append(conflicts, "小窗")
	}
	if len(conflicts) == 0 {
		return ""
	}
	return strings.Join(conflicts, "、") + "热键被占用，本次未启用。已保留原设置。"
}
func (a *App) changeSettings(p config.Settings) error {
	mainChanged := p.MainKey != a.prefs.MainKey
	miniChanged := p.MiniKey != a.prefs.MiniKey
	if mainChanged || miniChanged || a.hotkeyIssue() != "" {
		defer a.notify("view", "")
		a.register(p)
		if (mainChanged && a.activeKeys[0] != p.MainKey) || (miniChanged && a.activeKeys[1] != p.MiniKey) {
			a.register(a.prefs)
			return errors.New("组合键已被占用，请改用其他热键")
		}
	}
	a.prefs = p
	a.applyTop()
	return nil
}
