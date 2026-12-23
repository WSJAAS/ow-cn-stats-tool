// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/knowledge"
)

func TestGuideOfficialPortraits(t *testing.T) {
	u := patchCanvas(t)
	const primary = "https://img.166.net/gameyw-misc/opd/squash/20261201/000000-hero.png"
	small := "https://d15f34w2p8l1cc.cloudfront.net/overwatch/" + strings.Repeat("a", 64) + ".png"
	data := avatarPNG(t, image.NewRGBA(image.Rect(0, 0, 256, 256)))
	var requests atomic.Int32
	u.a.publicTransport = avatarTransport(func(r *http.Request) *http.Response {
		requests.Add(1)
		if r.Referer() != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("private portrait metadata")
		}
		switch r.URL.String() {
		case knowledge.PortraitIndexURL:
			body := fmt.Sprintf(`[{"name":"温斯顿","heroGuid":"207165582859042825","icon":%q,"smallIconUrl":%q}]`, primary, small)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
		case primary:
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://img.166.net/other.png"}}, Body: http.NoBody}
		case small:
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}
		default:
			t.Errorf("unexpected portrait request %s", r.URL)
			return &http.Response{StatusCode: 404, Body: http.NoBody}
		}
	})
	u.openSettings()
	u.openGuide("")
	p := &u.guide.cache.portraits
	settle := func() {
		u.a.cleanup.Wait()
		for len(u.a.queue) > 0 {
			(<-u.a.queue)()
		}
	}
	draw := func() { u.guidePortrait("winston", "tank", 20, 20, 42) }
	draw()
	draw()
	settle()
	draw()
	draw()
	settle()
	draw()
	photo := p.images["winston"]
	if requests.Load() != 3 || photo.bitmap == nil || photo.bitmap.side != 112 || photo.link != small || u.avatar.bitmap != nil || len(p.pending) > 0 {
		t.Fatal("failed fallback/cache/isolation", requests.Load())
	}
	if loadBitmap(t.Context(), "https://img.166.net/other.png", u.a.publicTransport, true) != nil || requests.Load() != 3 {
		t.Fatal("unexpected image accepted")
	}
	u.goBack()
	if p.ctx != nil {
		t.Fatal("work not canceled")
	}
}

func TestGuidePortraitRefreshKeepsLastGoodImage(t *testing.T) {
	u := patchCanvas(t)
	u.openGuide("")
	p := &u.guide.cache.portraits
	const oldURL = "https://img.166.net/gameyw-misc/opd/squash/20261201/a.png"
	const newURL = "https://img.166.net/gameyw-misc/opd/squash/20261201/b.png"
	original := time.Now().Add(-25 * time.Hour)
	p.indexed = original
	p.index = map[string]knowledge.Portrait{"winston": {GUID: "207165582859042825", Icon: oldURL}}
	previous := &avatarBitmap{}
	p.images = map[string]guidePhoto{"winston": {bitmap: previous, link: oldURL, loaded: original}}
	var offline atomic.Bool
	offline.Store(true)
	var pictures atomic.Int32
	var indexes atomic.Int32
	u.a.publicTransport = avatarTransport(func(r *http.Request) *http.Response {
		if r.URL.String() == knowledge.PortraitIndexURL {
			indexes.Add(1)
			if !offline.Load() {
				return publicReply(fmt.Sprintf(`[{"name":"温斯顿","heroGuid":"207165582859042825","icon":%q}]`, newURL))
			}
		}
		if r.URL.String() == newURL {
			pictures.Add(1)
		}
		return &http.Response{StatusCode: 503, Body: http.NoBody}
	})
	finish := func() {
		u.a.cleanup.Wait()
		for len(u.a.queue) != 0 {
			(<-u.a.queue)()
		}
	}
	u.requestPortrait("winston")
	finish()
	if p.indexed != original || p.images["winston"].bitmap != previous || p.retry.IsZero() {
		t.Fatal("expired index failure discarded the last good portrait")
	}
	offline.Store(false)
	p.retry = time.Time{}
	u.requestPortrait("winston")
	finish()
	u.requestPortrait("winston")
	finish()
	u.requestPortrait("winston")
	finish()
	photo := p.images["winston"]
	if pictures.Load() != 1 || photo.bitmap != previous || photo.loaded != original || photo.link != oldURL {
		t.Fatal("replacement failure lost or redated the image, or caused a retry loop")
	}
	if !p.hasFailedImages() {
		t.Fatal("failed image was not reported")
	}
	u.refreshPortraits()
	u.requestPortrait("winston")
	finish()
	if indexes.Load() != 2 || pictures.Load() != 2 || p.images["winston"].bitmap != previous {
		t.Fatal("manual image retry should keep the index and old bitmap")
	}
}

func TestGuideVisiblePortraitLimit(t *testing.T) {
	u := patchCanvas(t)
	u.openSettings()
	u.openGuide("")
	p := &u.guide.cache.portraits
	p.index = make(map[string]knowledge.Portrait)
	p.images = make(map[string]guidePhoto)
	for _, hero := range knowledge.Roster() {
		p.index[hero.Key] = knowledge.Portrait{Icon: "https://img.166.net/gameyw-misc/opd/squash/20261201/000000-" + hero.Key + ".png"}
	}
	var calls atomic.Int32
	u.a.publicTransport = avatarTransport(func(r *http.Request) *http.Response {
		calls.Add(1)
		return &http.Response{StatusCode: 404, Body: http.NoBody}
	})
	u.drawGuide(672, 421)
	u.a.cleanup.Wait()
	if calls.Load() != 4 || len(p.pending) != 4 {
		t.Fatalf("portrait concurrency: %d requests", calls.Load())
	}
	u.goBack()
	for len(u.a.queue) > 0 {
		(<-u.a.queue)()
	}
	if len(p.images) != 0 || len(p.pending) != 0 {
		t.Fatal("stale portrait delivery")
	}
}

// Opt-in check with a temporary, signed-out profile. Limit image traffic
// to one filtered row and never capture player details.
func TestWin32GuideOfficial(t *testing.T) {
	if os.Getenv("OW_TEST_GUIDE_LIVE") != "1" {
		t.Skip("explicit network check only")
	}
	initial := config.Default()
	initial.Theme = "light"
	nativeRun(t, nil, nil, func(a *App) error {
		u := a.main.(*nativeUI)
		if err := onUI(a, func() error {
			u.openSettings()
			u.openGuide("")
			u.guide.query = "屏障发射器"
			u.redraw()
			return nil
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "official portrait", func(u *nativeUI) bool { return u.guide.cache.portraits.images["winston"].bitmap != nil }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := nativeShot(u, "guide-official-list"); err != nil {
				return err
			}
			return nativeClick(u, "guideHero-winston")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "skills", func(u *nativeUI) bool { return len(u.guide.profile.Abilities) > 0 && u.guide.busy == 0 }); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if u.a.debug || u.guide.trace != nil || u.guide.profile.Name != "温斯顿" {
				return errors.New("unexpected profile")
			}
			if err := nativeShot(u, "guide-official"); err != nil {
				return err
			}
			return nativeClick(u, "guideFact-0")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "CN history", func(u *nativeUI) bool {
			return u.guide.tab == "changes" && !u.guide.history.loading
		}); err != nil {
			return err
		}
		return onUI(a, func() error {
			v := &u.guide
			if v.history.current == nil || v.history.visibleMonth() != "2026-12" || v.history.mode != "5v5" ||
				v.book.filter != "屏障发射器" || len(v.layout.rows) == 0 {
				return errors.New("missing or unscoped barrier changes")
			}
			if err := nativeShot(u, "guide-official-changes"); err != nil {
				return err
			}
			return nativeClick(u, "guideBack")
		})
	}, initial)
}
