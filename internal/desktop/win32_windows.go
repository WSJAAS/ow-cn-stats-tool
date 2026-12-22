// Package desktop owns the HWNDs and WebView2 controllers on the main STA.
package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/localfile"
)

var (
	user              = windows.NewLazySystemDLL("user32.dll")
	shell             = windows.NewLazySystemDLL("shell32.dll")
	kernel            = windows.NewLazySystemDLL("kernel32.dll")
	shcore            = windows.NewLazySystemDLL("shcore.dll")
	dwm               = windows.NewLazySystemDLL("dwmapi.dll")
	gdi               = windows.NewLazySystemDLL("gdi32.dll")
	procDef           = user.NewProc("DefWindowProcW")
	procPost          = user.NewProc("PostMessageW")
	procSetPos        = user.NewProc("SetWindowPos")
	procShow          = user.NewProc("ShowWindow")
	procVisible       = user.NewProc("IsWindowVisible")
	procForeground    = user.NewProc("SetForegroundWindow")
	procDestroy       = user.NewProc("DestroyWindow")
	procDPI           = user.NewProc("GetDpiForWindow")
	procIsIconic      = user.NewProc("IsIconic")
	procIsZoomed      = user.NewProc("IsZoomed")
	procGetRect       = user.NewProc("GetWindowRect")
	procMonitor       = user.NewProc("MonitorFromRect")
	procMonitorInfo   = user.NewProc("GetMonitorInfoW")
	procDpiMonitor    = shcore.NewProc("GetDpiForMonitor")
	procGetMessage    = user.NewProc("GetMessageW")
	procTranslate     = user.NewProc("TranslateMessage")
	procDispatch      = user.NewProc("DispatchMessageW")
	procSetLong       = user.NewProc("SetWindowLongPtrW")
	procRegisterKey   = user.NewProc("RegisterHotKey")
	procUnregisterKey = user.NewProc("UnregisterHotKey")
	nativeCallback    = syscall.NewCallback(windowProc)
)

const (
	className    = "OWCN.Stats.Window.1"
	productTitle = "飞天小鱿"
	// Keep native resizing, the system menu and window commands. The app
	// draws the toolbar over the entire client area without WS_CAPTION.
	styleFrameless = 0x820F0000
	// The mini window must be restorable from the taskbar after minimizing.
	// WS_EX_APPWINDOW keeps a taskbar button while preserving layering and pinning.
	styleMini           = 0x820A0000 // WS_POPUP | WS_CLIPCHILDREN | WS_SYSMENU | WS_MINIMIZEBOX
	exMini              = 0x000C0008
	dwmUseDarkMode      = 20
	dwmCornerPreference = 33
	dwmBorderColor      = 34
	dwmCornerDoNotRound = 1
	dwmCornerRound      = 2
	dwmColorNone        = 0xfffffffe
	wmClose             = 0x10
	wmSize              = 5
	wmMove              = 3
	wmFocus             = 7
	wmMinMax            = 0x24
	wmNCCalcSize        = 0x83
	wmSysCommand        = 0x112
	wmDestroy           = 2
	wmDPI               = 0x02E0
	wmHotkey            = 0x312
	wmTray              = 0x8001
	wmDispatch          = 0x8002
	wmWake              = 0x8003
	wmDisplayChange     = 0x007e
	wmTimer             = 0x113
	swHide              = 0
	swShow              = 5
	swMinimize          = 6
	swRestore           = 9
	noMoveSize          = 0x13
	noZOrder            = 4
	noActivate          = 16
	frameChanged        = 32
	topmost             = ^uintptr(0)
	notTopmost          = ^uintptr(1)
)

type point struct{ X, Y int32 }
type winMessage struct {
	Hwnd    uintptr
	Msg     uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	SmallIcon                          uintptr
}
type monitorInfo struct {
	Size         uint32
	Screen, Work Rect
	Flags        uint32
}
type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack point }

func wide(s string) *uint16                       { return windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", "")) }
func first(r uintptr, _ uintptr, _ error) uintptr { return r }
func shown(h uintptr) bool                        { return h != 0 && first(procVisible.Call(h)) != 0 }
func dpiOf(h uintptr) int32 {
	dpi := first(procDPI.Call(h))
	if dpi == 0 {
		return 96
	}
	return int32(dpi)
}
func bounds(h uintptr) Rect { var r Rect; procGetRect.Call(h, uintptr(unsafe.Pointer(&r))); return r }
func relocate(h uintptr, r Rect, opts uintptr) {
	if a := running; a != nil {
		old := a.placing
		a.placing = true
		defer func() { a.placing = old }()
	}
	procSetPos.Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), opts|noZOrder|noActivate)
}
func screenInfo(mon uintptr) monitorInfo {
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if first(procMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info)))) == 0 {
		info.Work = Rect{0, 0, 1280, 720}
	}
	return info
}
func monitorFor(r Rect) (Rect, int32) {
	mon := first(procMonitor.Call(uintptr(unsafe.Pointer(&r)), 2))
	var x, y uint32
	procDpiMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if x == 0 {
		x = 96
	}
	return screenInfo(mon).Work, int32(x)
}
func destination(p Placement, mini bool, ref Rect) Rect {
	if p.W > 0 && p.H > 0 {
		ref = Rect{p.X, p.Y, p.X + 100, p.Y + 80}
	}
	work, dpi := monitorFor(ref)
	return Place(p, work, dpi, mini)
}
func (a *App) currentPlacement() *Placement {
	if a.mini {
		return &a.place.Mini
	}
	return &a.place.Main
}
func (a *App) rememberPosition() {
	if a.hwnd == 0 || first(procIsIconic.Call(a.hwnd)) != 0 || first(procIsZoomed.Call(a.hwnd)) != 0 {
		return
	}
	r := bounds(a.hwnd)
	dpi := dpiOf(a.hwnd)
	if r.Right > r.Left && r.Bottom > r.Top {
		*a.currentPlacement() = Placement{r.Left, r.Top, ((r.Right-r.Left)*96 + dpi/2) / dpi, ((r.Bottom-r.Top)*96 + dpi/2) / dpi}
	}
}
func (a *App) persistPosition() {
	a.rememberPosition()
	raw, _ := json.Marshal(a.place)
	_ = localfile.Write(filepath.Join(a.dir, "windows.json"), raw)
}
func (a *App) loadPosition() {
	if raw, e := os.ReadFile(filepath.Join(a.dir, "windows.json")); e == nil {
		_ = json.Unmarshal(raw, &a.place)
	}
}
func (a *App) registerClass() bool {
	a.instance = first(kernel.NewProc("GetModuleHandleW").Call(0))
	a.icon = newIcon(a.instance, 32)
	cursor := first(user.NewProc("LoadCursorW").Call(0, 32512))
	// Receive WM_NCLBUTTONDBLCLK on the integrated drag surface.
	wc := windowClass{Style: 0x0008, Proc: nativeCallback, Instance: a.instance, Icon: a.icon, SmallIcon: newIcon(a.instance, 16), Cursor: cursor, Class: wide(a.class)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	return first(user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))) != 0
}

// Match the exposed pixels during a resize to the current theme.
func (a *App) background(dark bool) {
	a.dark = dark
	color := uintptr(0xfbf6f3)
	if dark {
		color = 0x241710
	}
	if ui, ok := a.main.(*nativeUI); ok {
		color = uintptr(ui.c.bg)
	}
	brush := first(gdi.NewProc("CreateSolidBrush").Call(color))
	if brush != 0 {
		old := first(user.NewProc("SetClassLongPtrW").Call(a.hwnd, ^uintptr(9), brush)) // GCLP_HBRBACKGROUND
		if old != 0 {
			gdi.NewProc("DeleteObject").Call(old)
		}
	}
	a.applyFrame()
}

// Keep the mini window's outline, but let the main toolbar reach the edge.
// On Windows 10 these attributes are safely ignored without jagged regions.
func (a *App) applyFrame() {
	if a.hwnd == 0 {
		return
	}
	setAttr := dwm.NewProc("DwmSetWindowAttribute")
	darkVal := uint32(0)
	if a.dark {
		darkVal = 1
	}
	setAttr.Call(a.hwnd, dwmUseDarkMode, uintptr(unsafe.Pointer(&darkVal)), 4)
	corner := uint32(dwmCornerRound)
	border := uint32(dwmColorNone)
	if a.mini {
		border = uint32(lightColors.edgeStrong)
		if a.dark {
			border = uint32(darkColors.edgeStrong)
		}
	} else if a.maximized {
		corner = dwmCornerDoNotRound
	}
	setAttr.Call(a.hwnd, dwmCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)
	setAttr.Call(a.hwnd, dwmBorderColor, uintptr(unsafe.Pointer(&border)), 4)
}

func (a *App) create(title string, r Rect) uintptr {
	h := first(user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(a.class))), uintptr(unsafe.Pointer(wide(title))), styleFrameless,
		uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0, 0, a.instance, 0))
	if h != 0 {
		a.hwnd = h
		a.setWindowIcons()
		a.applyFrame()
	}
	return h
}
func alert(message string) {
	user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide(productTitle))), 0x10)
}
func (a *App) applyStyle() {
	h := a.hwnd
	style, ex := uintptr(styleFrameless), uintptr(0)
	if a.mini {
		style = styleMini
		ex = exMini
	}
	if shown(h) {
		style |= 0x10000000
	}
	procSetLong.Call(h, ^uintptr(15), style) // GWL_STYLE = -16
	procSetLong.Call(h, ^uintptr(19), ex)    // GWL_EXSTYLE = -20
	a.applyTop()
	a.applyFrame()
}
func (a *App) applyTop() {
	z := notTopmost
	if a.pin || a.mini {
		z = topmost
	}
	procSetPos.Call(a.hwnd, z, 0, 0, 0, 0, noMoveSize|frameChanged)
	if a.mini {
		user.NewProc("SetLayeredWindowAttributes").Call(a.hwnd, 0, uintptr((a.prefs.Opacity*255+50)/100), 2)
	}
}
func (a *App) show(mini bool) {
	h := a.hwnd
	if first(procIsIconic.Call(h)) != 0 {
		procShow.Call(h, swRestore)
	}
	if mini != a.mini {
		if mini {
			a.closeLogin()
		}
		if first(procIsZoomed.Call(h)) != 0 {
			procShow.Call(h, swRestore)
		}
		a.rememberPosition()
		ref := bounds(h)
		a.mini = mini
		if mini {
			a.backend.Event("mini")
		} else {
			a.backend.Event("main")
		}
		procShow.Call(h, swHide)
		a.applyStyle()
		relocate(h, destination(*a.currentPlacement(), mini, ref), frameChanged)
		a.main.Resize()
	}
	procShow.Call(h, swShow)
	procForeground.Call(h)
	a.main.Show()
	a.main.Focus()
	a.notify("view", "")
}
func (a *App) requestClose() {
	// Let the current input handler finish before destroying the window.
	procPost.Call(a.hwnd, wmClose, 0, 0)
}

func (a *App) minimize() {
	a.rememberPosition()
	procShow.Call(a.hwnd, swMinimize)
}

// Only explicit visibility toggles (tray, hotkeys) request hiding.
func (a *App) hide() {
	a.trayIcon(false)
	if !a.tray {
		a.notify("warn", "系统托盘不可用，已改为最小化")
		a.minimize()
		return
	}
	a.persistPosition()
	a.main.Hide()
	procShow.Call(a.hwnd, swHide)
}
func (a *App) toggle(mini bool) {
	if shown(a.hwnd) && first(procIsIconic.Call(a.hwnd)) == 0 && a.mini == mini {
		a.hide()
	} else {
		a.show(mini)
	}
}

// WM_SYSCOMMAND handles the complete mouse gesture, including monitor changes.
var sizing = map[string]uintptr{
	"drag": 0xf012, "resize": 0xf008,
	"w": 0xf001, "e": 0xf002, "n": 0xf003, "nw": 0xf004,
	"ne": 0xf005, "s": 0xf006, "sw": 0xf007, "se": 0xf008,
}

func (a *App) moveOrResize(mode uintptr) {
	if first(user.NewProc("GetAsyncKeyState").Call(1))&0x8000 == 0 {
		return
	}
	user.NewProc("ReleaseCapture").Call()
	procPost.Call(a.hwnd, wmSysCommand, mode, 0)
}
