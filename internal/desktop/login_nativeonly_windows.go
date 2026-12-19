//go:build nativeonly

package desktop

import "errors"

const supportsScan = false

// The shared window procedure has hooks for a login child HWND. This
// variant never creates one, including for a direct login command.
type loginWindow struct {
	hwnd  uintptr
	view  *browserView
	stage string
}

func (a *App) openLogin() {
	if ui, ok := a.main.(*nativeUI); ok {
		ui.openManual()
	}
}
func (*App) loginAction(string) error { return errors.New("当前版本仅支持手动登录") }
func (*App) layoutLogin()             {}
func (*App) pollLogin()               {}
func (*App) closeLogin()              {}

// The reference frontend is only compiled in tests.
func (*browserView) create(_ uintptr, _ string, done func(bool)) { done(false) }
