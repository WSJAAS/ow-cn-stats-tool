package desktop

// The previous embedded UI is a test-only reference for behavioural parity.
// Neither its HTTP server nor its bundled assets are started by the product.
import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"time"
)

type referenceView struct {
	*browserView
	a      *App
	origin string
	assets fs.FS
	server *http.Server
}

func (v *referenceView) start(a *App) error {
	v.a = a
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return errors.New("无法启动本机界面服务")
	}
	v.origin = "http://" + listener.Addr().String()
	var key [32]byte
	rand.Read(key[:])
	secret := hex.EncodeToString(key[:])
	server := &http.Server{Handler: a.backend.Handler(v.origin, secret, v.assets), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	go server.Serve(listener)
	v.server = server
	v.browserView = &browserView{}

	v.browserView.create(a.hwnd, filepath.Join(a.dir, "webview_main"), func(ok bool) {
		a.post(func() {
			if a.quitting {
				return
			}
			if !ok || !secureView(v.browserView, v.origin) {
				a.backend.Log.Record("window", "failed", 0, 0, 0)

				a.quit()
				return
			}
			v.browserView.Resize()
			v.browserView.Init(`if (window===window.top && location.origin==="` + v.origin + `"){Object.defineProperty(window,"__appKey",{value:"` + secret + `"})}`)
			v.browserView.Navigate(v.origin + "/")
			a.display()
		})
	})
	return nil
}
func (v *referenceView) notify(kind, message string) {
	a := v.a
	raw, _ := json.Marshal(map[string]any{"kind": kind, "message": message, "mini": a.mini, "pin": a.pin, "maximized": a.maximized, "hotkeyIssue": a.hotkeyIssue()})
	v.browserView.Eval(`if(location.origin==="` + v.origin + `") window.dispatchEvent(new CustomEvent("desktop",{detail:` + string(raw) + `}))`)
}
func (v *referenceView) close() {
	closeView(v.browserView)
	if v.server != nil {
		v.server.Close()
	}
}
