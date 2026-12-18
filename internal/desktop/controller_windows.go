package desktop

import (
	"github.com/jchv/go-webview2/webviewloader"
	"runtime"
)

// One controller per surface. All completions run on the STA. In particular,
// never run a nested message loop while a controller is being constructed.
type browserView struct {
	hwnd   uintptr
	ctl    *comObject
	closed bool
}

func (v *browserView) create(hwnd uintptr, path string, done func(bool)) {
	v.hwnd = hwnd
	loaded := handler(func(hr, value uintptr) {
		if v.closed {
			return
		}
		if int32(hr) < 0 || value == 0 {
			done(false)
			return
		}
		env := (*comObject)(address(value))
		created := handler(func(result, c uintptr) {
			if int32(result) < 0 || c == 0 {
				if !v.closed {
					done(false)
				}
				return
			}
			ctl := (*comObject)(address(c))
			if v.closed {
				ctl.call(controllerClose)
				return
			}
			ctl.call(1)
			v.ctl = ctl
			done(true)
		})
		defer created.release()
		if int32(env.call(3, hwnd, ptr(created))) < 0 {
			done(false)
		}
	})
	defer loaded.release()
	dir := wide(path)
	res, err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(nil, dir, 0, ptr(loaded))
	runtime.KeepAlive(dir)
	if err != nil || int32(res) < 0 {
		done(false)
	}
}

func (v *browserView) Resize() {
	if v == nil || v.ctl == nil {
		return
	}
	var r Rect
	user.NewProc("GetClientRect").Call(v.hwnd, ptr(&r))
	v.ctl.call(6, ptr(&r))
}
func (v *browserView) NotifyParentWindowPositionChanged() {
	if v != nil && v.ctl != nil {
		v.ctl.call(23)
	}
}
func (v *browserView) Focus() {
	if v != nil && v.ctl != nil {
		v.ctl.call(12, 0)
	}
}
func (v *browserView) Show() {
	if v != nil && v.ctl != nil {
		v.ctl.call(4, 1)
	}
}
func (v *browserView) Hide() {
	if v != nil && v.ctl != nil {
		v.ctl.call(4, 0)
	}
}
func (v *browserView) textCommand(slot int, value string) {
	obj := core(v)
	if obj == nil {
		return
	}
	defer obj.call(2)
	buf := wide(value)
	if slot == 5 {
		obj.call(slot, ptr(buf))
	} else {
		obj.call(slot, ptr(buf), 0)
	}
	runtime.KeepAlive(buf)
}
func (v *browserView) Init(script string)  { v.textCommand(27, script) }
func (v *browserView) Eval(script string)  { v.textCommand(coreExecuteScript, script) }
func (v *browserView) Navigate(url string) { v.textCommand(5, url) }
