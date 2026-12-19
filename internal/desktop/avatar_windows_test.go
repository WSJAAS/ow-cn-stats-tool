// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"runtime"
	"testing"
	"unsafe"
)

type avatarTransport func(*http.Request) *http.Response

func (f avatarTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r), nil
}

func avatarPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestAvatarRedirectAndCrop(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 1))
	img.SetRGBA(1, 0, color.RGBA{0x12, 0x34, 0x56, 0xff})
	data := avatarPNG(t, img)
	calls := 0
	mock := avatarTransport(func(r *http.Request) *http.Response {
		calls++
		if r.Referer() != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("avatar request leaked headers")
		}
		if calls == 1 {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://d15f34w2p8l1cc.cloudfront.net/a.png"}}, Body: http.NoBody}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}
	})
	got := loadAvatar(t.Context(), "https://ld5picproxy.ds.163.com/profile", mock)
	if calls != 2 || got == nil || got.side != 1 || !bytes.Equal(got.bgra, []byte{0x56, 0x34, 0x12, 0xff}) {
		t.Fatalf("unexpected centered BGRA crop: %+v, requests: %d", got, calls)
	}
}

func TestAvatarChecksEveryOrigin(t *testing.T) {
	for _, target := range []string{
		"http://img.166.net/p.png", "https://img.166.net.other.test/p.png",
		"https://img.166.net@other.test/p.png", "https://user@img.166.net/p.png",
		"https://img.166.net:8888/p.png", "file:///a.png",
	} {
		calls := 0
		mock := avatarTransport(func(r *http.Request) *http.Response {
			calls++
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {target}}, Body: http.NoBody}
		})
		if loadAvatar(t.Context(), target, mock) != nil || calls != 0 {
			t.Fatalf("disallowed initial URL reached transport: %s", target)
		}
		if loadAvatar(t.Context(), "https://img.166.net/p.png", mock) != nil || calls != 1 {
			t.Fatalf("disallowed redirect reached transport: %s", target)
		}
	}
}

func TestAvatarLimitsAndSessionReset(t *testing.T) {
	valid := avatarPNG(t, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	for _, data := range [][]byte{
		[]byte("invalid"),
		avatarPNG(t, image.NewRGBA(image.Rect(0, 0, maxAvatarSide+1, 1))),
		append(valid, make([]byte, maxAvatarBytes)...),
	} {
		mock := avatarTransport(func(r *http.Request) *http.Response {
			return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(bytes.NewReader(data))}
		})
		if loadAvatar(t.Context(), "https://img.166.net/icon", mock) != nil {
			t.Fatal("invalid or oversized avatar accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	u := nativeUI{avatar: playerAvatar{source: "test", bitmap: &avatarBitmap{}, cancel: cancel}}
	u.resetReports()
	if ctx.Err() == nil || u.avatar.source != "" || u.avatar.bitmap != nil {
		t.Fatal("session reset did not cancel and clear the avatar")
	}
}

func TestAvatarGDI(t *testing.T) {
	// Only use an off-screen DIB. No desktop capture or network request.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dc := first(gdi.NewProc("CreateCompatibleDC").Call(0))
	if dc == 0 {
		t.Fatal("CreateCompatibleDC failed")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	header := avatarHeader{size: 40, width: 40, height: -40, planes: 1, bits: 32}
	var bits uintptr
	bmp := first(gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0))
	if bmp == 0 {
		t.Fatal("CreateDIBSection failed")
	}
	defer deleteObject.Call(bmp)
	original := first(selectObject.Call(dc, bmp))
	defer selectObject.Call(dc, original)
	c := canvas{dc: dc, dpi: 144}
	icon := avatarBitmap{side: 2, bgra: bytes.Repeat([]byte{0x56, 0x34, 0x12, 0xff}, 4)}
	if !c.paintAvatar(2, 2, 20, &icon) {
		t.Fatal("StretchDIBits failed")
	}
	if px := first(gdi.NewProc("GetPixel").Call(dc, 25, 25)); px != 0x563412 {
		t.Fatalf("unexpected scaled GDI color %#x", px)
	}
}
