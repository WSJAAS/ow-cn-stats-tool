package desktop

import (
	"runtime"
	"unsafe"
)

// One controller per surface. All completions run on the STA. In particular,
// never run a nested message loop while a controller is being constructed.
type browserView struct {
	hwnd   uintptr
	ctl    *comObject
	closed bool
}

func (v *browserView) Resize() {
	if v == nil || v.ctl == nil {
		return
	}
	var r Rect
	user.NewProc("GetClientRect").Call(v.hwnd, uintptr(unsafe.Pointer(&r)))
	v.ctl.call(6, uintptr(unsafe.Pointer(&r)))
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
		obj.call(slot, uintptr(unsafe.Pointer(buf)))
	} else {
		obj.call(slot, uintptr(unsafe.Pointer(buf)), 0)
	}
	runtime.KeepAlive(buf)
}
func (v *browserView) Init(script string)  { v.textCommand(27, script) }
func (v *browserView) Eval(script string)  { v.textCommand(coreExecuteScript, script) }
func (v *browserView) Navigate(url string) { v.textCommand(5, url) }
