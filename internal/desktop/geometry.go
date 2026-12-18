package desktop

type Rect struct{ Left, Top, Right, Bottom int32 }

// The origin is in virtual-screen pixels. The dimensions are in 96-DPI units.
type Placement struct{ X, Y, W, H int32 }
type placements struct{ Main, Mini Placement }

func scale(x, dpi int32) int32 { return (x*dpi + 48) / 96 }
func minimum(mini bool) (int32, int32) {
	if mini {
		return 328, 225
	}
	return 720, 520
}
func Place(p Placement, work Rect, dpi int32, mini bool) Rect {
	centered := p.W <= 0 || p.H <= 0
	if centered {
		p.W, p.H = 1024, 710
		if mini {
			p.W, p.H = 360, 250
		}
	}
	w, h := minimum(mini)
	width := min(scale(max(w, min(8192, p.W)), dpi), work.Right-work.Left)
	height := min(scale(max(h, min(8192, p.H)), dpi), work.Bottom-work.Top)
	if centered {
		p.X = work.Left + (work.Right-work.Left-width)/2
		p.Y = work.Top + (work.Bottom-work.Top-height)/2
	}
	x := min(max(p.X, work.Left), work.Right-width)
	y := min(max(p.Y, work.Top), work.Bottom-height)
	return Rect{x, y, x + width, y + height}
}
