package desktop_test

import (
	"ow-cn-stats-tool/internal/desktop"
	"testing"
)

func TestBoundsAcrossDisplays(t *testing.T) {
	left := desktop.Rect{Left: -2560, Top: 0, Right: 0, Bottom: 1528}
	main := desktop.Rect{Left: 0, Top: 0, Right: 2560, Bottom: 1392}
	p := desktop.Placement{X: -2400, Y: 50, W: 1000, H: 680}
	v := desktop.Place(p, left, 144, false)
	if v.Left != -2400 || v.Right != -900 || v.Bottom != 1070 {
		t.Error(v)
	}
	for _, dpi := range []int32{96, 120, 144, 192, 240} {
		for _, mini := range []bool{true, false} {
			for _, screen := range []desktop.Rect{left, main, {Left: 0, Top: 0, Right: 1280, Bottom: 720}} {
				r := desktop.Place(p, screen, dpi, mini)
				if r.Left < screen.Left || r.Right > screen.Right || r.Top < screen.Top || r.Bottom > screen.Bottom || r.Right <= r.Left || r.Bottom <= r.Top {
					t.Errorf("窗口越界 dpi=%d %+v", dpi, r)
				}
			}
		}
	}
	m := desktop.Place(desktop.Placement{}, left, 144, true)
	if m.Right-m.Left != 540 || m.Bottom-m.Top != 375 {
		t.Errorf("小窗缩放错误 %+v", m)
	}
}
