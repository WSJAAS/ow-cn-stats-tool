package desktop

import (
	"errors"
	"ow-cn-stats-tool/internal/config"
	"unsafe"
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
func (a *App) trayIcon(remove bool) {
	n := notifyData{Window: a.hwnd, ID: 1, Flags: 7, Callback: wmTray, Icon: a.icon}
	n.Size = uint32(unsafe.Sizeof(n))
	for i, r := range []rune(productTitle) {
		n.Tip[i] = uint16(r)
	}
	var op uintptr
	if remove {
		op = 2
	}
	a.tray = first(shell.NewProc("Shell_NotifyIconW").Call(op, ptr(&n))) != 0 && !remove
}
func (a *App) menu() {
	var pt point
	user.NewProc("GetCursorPos").Call(ptr(&pt))
	handle := first(user.NewProc("CreatePopupMenu").Call())
	if handle == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(handle)
	add := user.NewProc("AppendMenuW")
	for i, title := range []string{"打开主窗口", "置顶小窗", "切换主题", "账号与设置", "", "退出守望战报"} {
		if title == "" {
			add.Call(handle, 0x800, 0, 0)
			continue
		}
		add.Call(handle, 0, uintptr(i+1), ptr(wide(title)))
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
	for i := range 2 {
		procUnregisterKey.Call(a.hwnd, uintptr(i+1))
	}
}
func (a *App) register(p config.Settings) bool {
	for i, value := range []string{p.MainKey, p.MiniKey} {
		if value == "" {
			continue
		}
		k, err := config.ParseKey(value)
		if err != nil || first(procRegisterKey.Call(a.hwnd, uintptr(i+1), uintptr(k.Mods|0x4000), uintptr(k.Key))) == 0 {
			a.unregister()
			return false
		}
	}
	return true
}
func (a *App) changeSettings(p config.Settings) error {
	if p.MainKey != a.prefs.MainKey || p.MiniKey != a.prefs.MiniKey {
		a.unregister()
		if !a.register(p) {
			if !a.register(a.prefs) {
				a.prefs.MainKey = ""
				a.prefs.MiniKey = ""
			}
			return errors.New("组合键已被占用，请改用其他热键")
		}
	}
	a.prefs = p
	a.applyTop()
	return nil
}
