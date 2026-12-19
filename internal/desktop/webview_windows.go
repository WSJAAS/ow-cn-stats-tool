package desktop

import (
	"net/url"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These small adapters complete the base WebView2 interfaces missing in pkg/edge.
// The slot numbers include IUnknown. No newer runtime interfaces are required.
type comObject struct{ vtbl *[64]uintptr }

const (
	controllerClose        = 24
	controllerCore         = 25
	coreSource             = 4
	coreNavigationStarting = 7
	coreExecuteScript      = 29
	coreBrowserProcessID   = 37
	coreNewWindowRequested = 44
)

// Pass pointer lifetimes through this wrapper to the synchronous COM call.
//
//go:uintptrescapes
func (obj *comObject) call(slot int, args ...uintptr) uintptr {
	parameters := append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)
	result, _, _ := syscall.SyscallN(obj.vtbl[slot], parameters...)
	runtime.KeepAlive(obj)
	return result
}
func (obj *comObject) uri(slot int) string {
	var p *uint16
	if obj.call(slot, uintptr(unsafe.Pointer(&p))) != 0 || p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}
func core(v *browserView) *comObject {
	if v == nil || v.ctl == nil {
		return nil
	}
	var obj *comObject
	v.ctl.call(controllerCore, uintptr(unsafe.Pointer(&obj)))
	return obj
}
func processHandle(v *browserView) windows.Handle {
	if v == nil {
		return 0
	}
	obj := core(v)
	if obj == nil {
		return 0
	}
	defer obj.call(2)
	var pid uint32
	if obj.call(coreBrowserProcessID, uintptr(unsafe.Pointer(&pid))) != 0 || pid == 0 {
		return 0
	}
	h, _ := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	return h
}

func waitClosed(h windows.Handle) {
	if h == 0 {
		return
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, 3500)
}
func closeView(v *browserView) {
	if v == nil || v.closed {
		return
	}
	v.closed = true
	if ctl := v.ctl; ctl != nil {
		v.ctl = nil
		ctl.call(controllerClose)
		ctl.call(2)
	}
}

type eventHandler struct {
	vtbl   *[4]uintptr
	refs   atomic.Int32
	pin    runtime.Pinner
	invoke func(uintptr, uintptr)
}

var handlerTable = [4]uintptr{
	syscall.NewCallback(func(h *eventHandler, id uintptr, out **eventHandler) uintptr {
		if out == nil {
			return 0x80004003
		}
		*out = h
		h.refs.Add(1)
		return 0
	}),
	syscall.NewCallback(func(h *eventHandler) uintptr { return uintptr(h.refs.Add(1)) }),
	syscall.NewCallback(func(h *eventHandler) uintptr { return h.release() }),
	syscall.NewCallback(func(h *eventHandler, a, b uintptr) uintptr { h.invoke(a, b); return 0 }),
}

func (h *eventHandler) release() uintptr {
	n := h.refs.Add(-1)
	if n == 0 {
		h.pin.Unpin()
	}
	return uintptr(n)
}
func handler(f func(uintptr, uintptr)) *eventHandler {
	h := &eventHandler{vtbl: &handlerTable, invoke: f}
	h.refs.Store(1)
	h.pin.Pin(h)
	return h
}

// COM callback parameters are valid only until the callback returns.
func address(value uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&value)) }

func sameOrigin(raw, origin string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.User == nil && u.Scheme+"://"+u.Host == origin
}

func secureView(v *browserView, origin string) bool {
	obj := core(v)
	if obj == nil {
		return false
	}
	defer obj.call(2)
	var settings *comObject
	if obj.call(3, uintptr(unsafe.Pointer(&settings))) != 0 || settings == nil {
		return false
	}
	defer settings.call(2)
	// Web messages, status bar, devtools, context menus, host objects and zoom.
	for _, slot := range []int{6, 10, 12, 14, 16, 18} {
		if settings.call(slot, 0) != 0 {
			return false
		}
	}
	var cookie int64
	permission := handler(func(_, args uintptr) {
		if args != 0 {
			(*comObject)(address(args)).call(7, 2)
		}
	})
	defer permission.release()
	if obj.call(23, uintptr(unsafe.Pointer(permission)), uintptr(unsafe.Pointer(&cookie))) != 0 {
		return false
	}
	nav := handler(func(_, args uintptr) {
		arg := (*comObject)(address(args))
		if !sameOrigin(arg.uri(3), origin) {
			arg.call(8, 1)
		} // NavigationStartingEventArgs.put_Cancel
	})
	defer nav.release()
	popup := handler(func(_, args uintptr) {
		(*comObject)(address(args)).call(6, 1) // NewWindowRequestedEventArgs.put_Handled
	})
	defer popup.release()
	return obj.call(coreNavigationStarting, uintptr(unsafe.Pointer(nav)), uintptr(unsafe.Pointer(&cookie))) == 0 && obj.call(coreNewWindowRequested, uintptr(unsafe.Pointer(popup)), uintptr(unsafe.Pointer(&cookie))) == 0
}

// readScript receives a JSON result through the native completion callback. No
// page, including a nested frame, gets a host object or a message bridge.
func readScript(v *browserView, origin, script string, done func(string)) bool {
	obj := core(v)
	if obj == nil {
		return false
	}
	defer obj.call(2)
	if !sameOrigin(obj.uri(coreSource), origin) {
		return false
	}
	h := handler(func(hr, result uintptr) {
		if int32(hr) < 0 || result == 0 {
			done("")
			return
		}
		done(windows.UTF16PtrToString((*uint16)(address(result))))
	})
	defer h.release()
	code := wide(script)
	hr := obj.call(coreExecuteScript, uintptr(unsafe.Pointer(code)), uintptr(unsafe.Pointer(h)))
	runtime.KeepAlive(code)
	return hr == 0
}
