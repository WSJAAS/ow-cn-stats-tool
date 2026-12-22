package desktop

import (
	"errors"
	"fmt"
	"testing"
	"time"
	"unsafe"

	"ow-cn-stats-tool/web"
)

// Exercise the installed WebView and the native host together. No saved account
// or real game data is used by this workflow.
func TestFramelessAndType(t *testing.T) {
	nativeRun(t, web.Files, mockReports{}, func(a *App) error {
		if err := onUI(a, func() error {
			style := first(user.NewProc("GetWindowLongPtrW").Call(a.hwnd, ^uintptr(15)))
			r := bounds(a.hwnd)
			var c Rect
			user.NewProc("GetClientRect").Call(a.hwnd, uintptr(unsafe.Pointer(&c)))
			if style&0x00c00000 != 0 || r.Right-r.Left != c.Right || r.Bottom-r.Top != c.Bottom {
				return fmt.Errorf("系统外框仍在，样式 %x，主窗 %+v 客户区 %+v", style, r, c)
			}
			return nil
		}); err != nil {
			return err
		}
		if err := waitJS(a, `document.fonts.status==='loaded'&&[...document.fonts].filter(f=>['ReportRound','ReportText'].includes(f.family)&&f.status==='loaded').length===2`); err != nil {
			return err
		}
		if err := waitJS(a, `['.brand b','.scene h1','h3'].every(k=>getComputedStyle(document.querySelector(k)).fontFamily.startsWith('ReportRound'))&&['body','#query','.scene p','kbd'].every(k=>getComputedStyle(document.querySelector(k)).fontFamily.startsWith('ReportText'))`); err != nil {
			return err
		}
		if err := waitJS(a, `document.querySelectorAll('.windowActions button').length===3 && document.querySelector('#bar').scrollWidth <= innerWidth`); err != nil {
			return err
		}
		if err := screenshot(a, "new-title"); err != nil {
			return err
		}
		if err := waitJS(a, `[...document.querySelectorAll('#edges i, #bar button, #query')].filter(e=>e.offsetWidth).every(e=>{const r=e.getBoundingClientRect();return e.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))})`); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			r := bounds(a.hwnd)
			r.Right = r.Left + scale(720, dpiOf(a.hwnd))
			r.Bottom = r.Top + scale(520, dpiOf(a.hwnd))
			relocate(a.hwnd, r, 0)
			return nil
		}); err != nil {
			return err
		}
		if err := waitJS(a, `innerWidth===720 && document.body.classList.contains('collapsed') && document.querySelector('#bar').scrollWidth<=innerWidth && document.querySelector('#query').clientWidth>145`); err != nil {
			return err
		}
		if err := screenshot(a, "min-width"); err != nil {
			return err
		}
		if err := runSteps(a,
			"click:collapse", "assert:!document.querySelector('#scrim').hidden",
			"js:document.querySelector('#scrim').click()", "assert:document.querySelector('#scrim').hidden",
			"click:collapse", "js:document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape'}))",
			"assert:document.querySelector('#collapseBtn').getAttribute('aria-expanded')==='false'",
		); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			work, dpi := monitorFor(bounds(a.hwnd))
			relocate(a.hwnd, Place(Placement{}, work, dpi, false), 0)
			return nil
		}); err != nil {
			return err
		}
		for i, action := range []string{"maximize", "maximize", "minimize"} {
			if _, e := js(a, `document.querySelector('[data-act="`+action+`"]').click()`); e != nil {
				return e
			}
			time.Sleep(300 * time.Millisecond)
			if action == "maximize" {
				if e := onUI(a, func() error {
					r := bounds(a.hwnd)
					work, _ := monitorFor(r)
					t.Log("切换最大化", a.maximized, r, "工作区", work)
					if a.maximized != (i == 0) || a.maximized && r != work {
						return errors.New("最大化没有占满正确工作区")
					}
					return nil
				}); e != nil {
					return e
				}
			}
			if action == "minimize" {
				if e := onUI(a, func() error {
					if first(procIsIconic.Call(a.hwnd)) == 0 {
						return errors.New("未最小化")
					}
					a.show(false)
					return nil
				}); e != nil {
					return e
				}
			}
		}
		// Schedule the click after WebView has returned the script result.
		if _, err := js(a, `setTimeout(() => document.querySelector('.windowActions [data-act="close"]').click(), 50)`); err != nil {
			return err
		}
		return waitForWindowExit(a)
	})
}
