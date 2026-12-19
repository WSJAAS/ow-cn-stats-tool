package desktop

import (
	"golang.org/x/sys/windows"
	"net/url"
	"strings"
	"time"
	"unsafe"
)

// Only enum values can cross this boundary. The handler does not request
// headers, response contents, cookies, POST data or QR image bytes.
func serviceKind(raw string) string {
	address, _, _ := strings.Cut(raw, "?")
	u, e := url.Parse(address)
	if e != nil || u.Scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.Path)
	switch {
	case host == "ds.163.com" && path == "/":
		return "website"
	case (host == "inf.ds.163.com" || host == "ds.163.com") && strings.HasSuffix(path, "/mine/userinfo"):
		return "web-account"
	case host == "inf.ds.163.com" && (strings.HasSuffix(path, "/getreporttoken") || strings.HasSuffix(path, "/getrolebindinglistbyappkey")):
		return "web-permission"
	case strings.HasSuffix(host, ".163.com") || strings.HasSuffix(host, ".netease.com"):
		switch {
		case strings.Contains(path, "qr") || strings.Contains(path, "scan"):
			if strings.Contains(path, "check") || strings.Contains(path, "status") || strings.Contains(path, "poll") || strings.Contains(path, "query") {
				return "web-poll"
			}
			return "web-qr"
		case strings.HasPrefix(host, "passport") || strings.HasPrefix(host, "reg.") || strings.HasPrefix(host, "dl.reg.") || strings.HasPrefix(host, "dl2.reg.") || strings.HasPrefix(host, "urs."):
			return "web-passport"
		}
	}
	return ""
}
func (a *App) observeLoginResponses(l *loginWindow) {
	obj := core(l.view)
	if obj == nil {
		return
	}
	defer obj.call(2)
	var v2 *comObject
	iid, _ := windows.GUIDFromString("{9E8F0CF8-E670-4B5E-B2BC-73E061E3184C}")
	if obj.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&v2))) != 0 || v2 == nil {
		return
	}
	defer v2.call(2)
	type last struct {
		code int32
		at   time.Time
	}
	recent := map[string]last{}
	hook := handler(func(_, arg uintptr) {
		if a.login != l || arg == 0 {
			return
		}
		args := (*comObject)(address(arg))
		var request, response *comObject
		if args.call(3, uintptr(unsafe.Pointer(&request))) != 0 || request == nil {
			return
		}
		defer request.call(2)
		kind := serviceKind(request.uri(3))
		if kind == "" || args.call(4, uintptr(unsafe.Pointer(&response))) != 0 || response == nil {
			return
		}
		defer response.call(2)
		var code int32
		if response.call(4, uintptr(unsafe.Pointer(&code))) != 0 || code < 100 || code > 599 {
			return
		}
		if prev := recent[kind]; prev.code == code && time.Since(prev.at) < 8*time.Second {
			return
		}
		recent[kind] = last{code, time.Now()}
		outcome := "ok"
		if code >= 400 {
			outcome = "failed"
		}
		a.backend.Log.Record(kind, outcome, int(code), 0, 0)
	})
	defer hook.release()
	var cookie int64
	v2.call(61, uintptr(unsafe.Pointer(hook)), uintptr(unsafe.Pointer(&cookie)))
}
