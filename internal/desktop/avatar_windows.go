// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"time"
	"unicode/utf8"
	"unsafe"

	"ow-cn-stats-tool/internal/knowledge"
)

const (
	maxAvatarBytes = 2 << 20
	maxAvatarSide  = 2048
)

type playerAvatar struct {
	source string
	cancel context.CancelFunc
	bitmap *avatarBitmap
}

type avatarBitmap struct {
	side int
	bgra []byte
}

func (a *playerAvatar) clear() {
	if a.cancel != nil {
		a.cancel()
	}
	*a = playerAvatar{}
}

func allowedAvatar(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Path == "" {
		return false
	}
	switch u.Host {
	case "ld5picproxy.ds.163.com", "img.166.net", "d15f34w2p8l1cc.cloudfront.net":
		return true
	}
	return false
}

// Use a separate client without account credentials, cookies or referrers.
func loadAvatar(ctx context.Context, src string, transport http.RoundTripper) *avatarBitmap {
	return loadBitmap(ctx, src, transport, false)
}

func loadBitmap(ctx context.Context, src string, transport http.RoundTripper, hero bool) *avatarBitmap {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil || !allowedAvatar(req.URL) || hero && !knowledge.AllowedPortrait(src) {
		return nil
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif")
	client := http.Client{
		Transport: transport,
		Timeout:   8 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if hero || len(via) > 3 || !allowedAvatar(next.URL) {
				return http.ErrUseLastResponse
			}
			next.Header.Del("Referer")
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxAvatarBytes {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil || len(b) > maxAvatarBytes || ctx.Err() != nil {
		return nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxAvatarSide || cfg.Height > maxAvatarSide {
		return nil
	}
	if hero && (format != "png" || cfg.Width > 1024 || cfg.Height > 1024) {
		return nil
	}
	srcImage, _, err := image.Decode(bytes.NewReader(b))
	if err != nil || ctx.Err() != nil {
		return nil
	}
	// Match object-fit: cover. Flatten transparency over the blue avatar
	// background, then swap the red and blue bytes for a 32-bit DIB.
	bounds := srcImage.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	if side < 1 || side > maxAvatarSide {
		return nil
	}
	origin := bounds.Min.Add(image.Pt((bounds.Dx()-side)/2, (bounds.Dy()-side)/2))
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.RGBA{0x38, 0x6f, 0xd2, 0xff}), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Rect, srcImage, origin, draw.Over)
	if hero && side > 112 {
		side = 112
		dst = resizeSquare(dst, dst.Rect, side)
	}
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+2] = dst.Pix[i+2], dst.Pix[i]
	}
	return &avatarBitmap{side: side, bgra: dst.Pix}
}

func (u *nativeUI) requestAvatar(src string) {
	u.avatar.clear()
	u.avatar.source = src
	if src == "" {
		return
	}
	ctx, cancel := context.WithCancel(u.ctx)
	u.avatar.cancel = cancel
	a := u.a
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		bitmap := loadAvatar(ctx, src, nil)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if ctx.Err() == nil && !a.quitting {
				cancel()
				u.avatar.cancel = nil
				u.avatar.bitmap = bitmap
				u.redraw()
			}
		})
	}()
}

// BITMAPINFOHEADER, BI_RGB. A negative height gives top-down scanlines.
type avatarHeader struct {
	size                uint32
	width, height       int32
	planes, bits        uint16
	compression, length uint32
	xppm, yppm          int32
	colors, important   uint32
}

func (c *canvas) paintAvatar(x, y, size int, bitmap *avatarBitmap) bool {
	if c.useD2D() {
		if c.d2d.avatarId != bitmap || c.d2d.avatarB == nil {
			comRelease(c.d2d.avatarB)
			c.d2d.avatarB = c.d2d.createBitmap(bitmap.side, bitmap.side, bitmap.bgra)
			c.d2d.avatarId = bitmap
		}
		if c.d2d.avatarB == nil {
			return false
		}
		ok := c.d2d.drawBitmap(c.d2d.avatarB, bitmap.side, bitmap.side, float32(x), float32(y), float32(size), float32(size), float32(size)/2)
		if ok {
			c.d2d.strokeCircle(float32(x)+float32(size)/2, float32(y)+float32(size)/2, float32(size)/2, 1.5, c.c.accent, 0.72)
		}
		return ok
	}
	state := first(gdi.NewProc("SaveDC").Call(c.dc))
	if state == 0 {
		return false
	}
	defer gdi.NewProc("RestoreDC").Call(c.dc, state)
	r := c.rect(x, y, size, size)
	diameter := uintptr(c.px(size / 2))
	clip := first(gdi.NewProc("CreateRoundRectRgn").Call(uintptr(r.Left), uintptr(r.Top), uintptr(r.Right)+1, uintptr(r.Bottom)+1, diameter, diameter))
	if clip != 0 {
		gdi.NewProc("ExtSelectClipRgn").Call(c.dc, clip, 1) // RGN_AND
		deleteObject.Call(clip)
	}
	gdi.NewProc("SetStretchBltMode").Call(c.dc, 4) // HALFTONE
	gdi.NewProc("SetBrushOrgEx").Call(c.dc, 0, 0, 0)
	side := bitmap.side
	header := avatarHeader{size: 40, width: int32(side), height: -int32(side), planes: 1, bits: 32}
	lines := first(gdi.NewProc("StretchDIBits").Call(c.dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
		0, 0, uintptr(side), uintptr(side), uintptr(unsafe.Pointer(&bitmap.bgra[0])), uintptr(unsafe.Pointer(&header)), 0, 0x00cc0020))
	runtime.KeepAlive(bitmap)
	return int32(lines) > 0
}

func (u *nativeUI) drawAvatar(x, y, size int) {
	if u.profile.Icon != u.avatar.source {
		u.requestAvatar(u.profile.Icon)
	}
	if y+size <= u.area.y || y >= u.area.y+u.area.h {
		return
	}
	if u.avatar.bitmap != nil && u.paintAvatar(x, y, size, u.avatar.bitmap) {
		return
	}
	initial, _ := utf8.DecodeRuneInString(u.profile.Player.Name)
	if initial == utf8.RuneError {
		initial = '玩'
	}
	if u.useD2D() {
		r := float32(size) / 2
		u.d2d.fillEllipse(float32(x)+r, float32(y)+r, r, r, u.c.tint, 1)
		u.d2d.strokeCircle(float32(x)+r, float32(y)+r, r, 1.5, u.c.accent, 0.72)
		u.center(x, y, size, size, -size*2/5, u.c.accent, string(initial))
		return
	}
	u.box(x, y, size, size, size/4, u.c.tint)
	u.center(x, y, size, size, -size*2/5, u.c.accent, string(initial))
}
