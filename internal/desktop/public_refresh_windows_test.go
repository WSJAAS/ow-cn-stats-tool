// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/knowledge"
	"ow-cn-stats-tool/internal/patchnotes"
)

type publicTestTransport func(*http.Request) (*http.Response, error)

func (f publicTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func publicReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func patchSample(month string, day int, text string) string {
	return fmt.Sprintf(`<div class="PatchNotes-patch"><div id="patch-%s-%02d"></div><h3>更新 %d</h3><h4>5v5英雄更新</h4><p>温斯顿的伤害提高%s点。</p></div>`, month, day, day, text)
}

func settlePublic(t *testing.T, u *nativeUI) {
	t.Helper()
	for u.patches.loading || u.patches.translating || u.guide.busy > 0 || u.guide.history.loading {
		select {
		case f := <-u.a.queue:
			f()
		case <-time.After(3 * time.Second):
			t.Fatal("public read did not finish")
		}
	}
}

func TestCurrentPatchMonthRevalidatesInBothReaders(t *testing.T) {
	u := patchCanvas(t)
	now := patchNow()
	var calls atomic.Int32
	u.a.publicTransport = publicTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != patchnotes.URL(patchnotes.CN, now) {
			return nil, errors.New("unexpected target")
		}
		calls.Add(1)
		return publicReply(patchSample(now, 1, "5")), nil
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.CN, now, false)
	settlePublic(t, u)
	old := u.patches.current
	if old == nil || calls.Load() != 1 {
		t.Fatal("failed to load fixture")
	}
	old.loaded = time.Now().Add(-16 * time.Minute)
	u.loadPatches(patchnotes.CN, now, false)
	if !u.patches.loading || u.patches.current != old {
		t.Fatal("this month's stale page should stay readable during a refresh")
	}
	settlePublic(t, u)
	fresh := u.patches.current
	if fresh == nil || !fresh.loaded.After(old.loaded) || calls.Load() != 2 {
		t.Fatal("reader did not revalidate the current month")
	}
	u.openPanel("guide")
	u.guide.hero, _ = knowledge.Find("温斯顿")
	u.guide.tab = "changes"
	u.guideMonth(now, false)
	if u.guide.history.current != fresh || u.guide.history.loading || len(u.guide.changes) != 1 || calls.Load() != 2 {
		t.Fatal("the hero reader did not reuse the same month")
	}
}

func TestPatchFailureCooldownAndExplicitRetry(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	u.a.publicTransport = wire
	u.openPatches()
	settlePublic(t, u)
	current := u.patches.current
	wire.offline.Store(true)
	u.refreshPatches()
	settlePublic(t, u)
	count := wire.patch.Load()
	u.goBack()
	u.openGuide("")
	u.guide.hero, _ = knowledge.Find("温斯顿")
	u.guideTab("changes")
	settlePublic(t, u)
	if current == nil || u.guide.history.current != current || u.guide.history.problem == "" || wire.patch.Load() != count {
		t.Fatal("failed check was forgotten or retried by the other reader")
	}
	wire.offline.Store(false)
	u.guideMonth("", true)
	settlePublic(t, u)
	// Two simulated reads can finish in the same Windows clock tick. Verify
	// the calendar + body round trips and replacement instead of elapsed time.
	retried := u.guide.history.current
	if wire.patch.Load() != count+2 || u.guide.history.problem != "" || retried == nil || retried == current || retried.loaded.Before(current.loaded) {
		t.Fatalf("retry did not bypass the delay: requests=%d, problem=%q", wire.patch.Load()-count, u.guide.history.problem)
	}
}

func TestPatchMonthBoundaryAndRateLimit(t *testing.T) {
	u := patchCanvas(t)
	now := patchNow()
	month, _ := time.ParseInLocation("2006-01", now, patchZone)
	last := month.AddDate(0, -1, 0).Format("2006-01")
	old := &patchMonth{
		Page:   patchnotes.Page{Month: last, Notes: []patchnotes.Note{{Date: last + "-01"}}},
		source: patchnotes.CN, latest: true, loaded: month.Add(-time.Second),
	}
	u.patches.remember(old)
	var calls atomic.Int32
	u.a.publicTransport = publicTestTransport(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.CN, last, false)
	if u.patches.loading || u.patches.current != old {
		t.Fatal("a historical month should stay cached")
	}
	u.loadPatches(patchnotes.CN, "", false)
	settlePublic(t, u)
	if u.patches.current != old || u.patches.problem == "" || !u.patches.cache.limited(&u.patches) || calls.Load() != 1 {
		t.Fatal("latest did not check the new month, or ignored throttling")
	}
	u.refreshPatches()
	u.loadPatches(patchnotes.CN, now, true)
	settlePublic(t, u)
	if u.patches.current != nil || u.patches.problem == "" || calls.Load() != 1 {
		t.Fatal("changing month bypassed the source limit or showed a different month")
	}
	u.loadPatches(patchnotes.Global, now, true)
	settlePublic(t, u)
	if calls.Load() != 2 {
		t.Fatal("a CN throttle blocked the international source")
	}
}

func TestPatchLatestKeepsKnownCurrentMonthWhileChecking(t *testing.T) {
	u := patchCanvas(t)
	now := patchNow()
	u.a.publicTransport = publicTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == patchnotes.URL(patchnotes.Global, now) {
			return publicReply(patchSample(now, 1, "5")), nil
		}
		return nil, errors.New("offline")
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.Global, now, false)
	settlePublic(t, u)
	page := u.patches.current
	u.loadPatches(patchnotes.Global, "", false)
	if !u.patches.loading || page == nil || u.patches.current != page {
		t.Error("known current month disappeared during a latest check")
	}
	settlePublic(t, u)
	if u.patches.current != page || page.latest || u.patches.problem == "" {
		t.Error("failure should retain the month without certifying it as latest")
	}
}

func TestPatchRefreshPreservesSelectionAndHandlesNewPost(t *testing.T) {
	u := patchCanvas(t)
	month := patchNow()
	body := patchSample(month, 2, "8") + patchSample(month, 1, "3")
	var updated atomic.Bool
	u.a.publicTransport = publicTestTransport(func(*http.Request) (*http.Response, error) {
		if updated.Load() {
			return publicReply(patchSample(month, 3, "9") + body), nil
		}
		return publicReply(body), nil
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.Global, "", false)
	settlePublic(t, u)
	updated.Store(true)
	u.refreshPatches()
	u.choosePatch(1)
	v := &u.patches
	v.query, v.mode, u.scrollPanel = "温斯顿", "5v5", 57
	settlePublic(t, u)
	if v.index != 2 || v.original().Date != month+"-01" || v.query != "温斯顿" || v.mode != "5v5" || u.scrollPanel != 57 || v.notice == "" {
		t.Fatal("new release interrupted reading or the selected item was not preserved")
	}
}

func TestPatchRefreshKeepsSameDayEdition(t *testing.T) {
	u := patchCanvas(t)
	month := patchNow()
	body := patchSample(month, 2, "8") + patchSample(month, 2, "3")
	var calls atomic.Int32
	u.a.publicTransport = publicTestTransport(func(*http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			return publicReply(body), nil
		}
		return publicReply(patchSample(month, 2, "9") + body), nil
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.Global, "", false)
	settlePublic(t, u)
	u.choosePatch(1)
	u.scrollPanel = 89
	u.refreshPatches()
	settlePublic(t, u)
	if u.patches.index != 2 || u.scrollPanel != 89 {
		t.Fatal("two announcements had the same date and heading, but different bodies")
	}
}

func TestGuideRefreshKeepsReadingPosition(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	u.a.publicTransport = wire
	u.openGuide("温斯顿")
	u.guideTab("changes")
	settlePublic(t, u)
	v := &u.guide
	previous := v.history.current
	if previous == nil {
		t.Fatal("missing preloaded page")
	}
	v.history.mode = "6v6"
	u.scrollPanel = 87
	wire.offline.Store(true)
	u.guideMonth("", true)
	if u.scrollPanel != 87 || v.history.current != previous {
		t.Error("refresh jumped to the top or cleared the current page")
	}
	settlePublic(t, u)
	if u.scrollPanel != 87 || v.history.current != previous || v.history.problem == "" || v.history.mode != "6v6" || len(v.changes) != 2 {
		t.Error("failed refresh lost content, mode or scroll offset")
	}
}

func TestPatchRefreshCoalescesClicks(t *testing.T) {
	u := patchCanvas(t)
	month := patchNow()
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var calls, cancelled atomic.Int32
	u.a.publicTransport = publicTestTransport(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return publicReply(patchSample(month, 1, "3")), nil
		case <-r.Context().Done():
			cancelled.Add(1)
			return nil, r.Context().Err()
		}
	})
	u.openPanel("patches")
	u.loadPatches(patchnotes.Global, month, false)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("missing first request")
	}
	u.refreshPatches()
	u.loadPatches(patchnotes.Global, month, true)
	close(release)
	settlePublic(t, u)
	u.a.cleanup.Wait()
	if calls.Load() != 1 || cancelled.Load() != 0 || u.patches.current == nil {
		t.Fatalf("same month requested %d times, cancelled %d times", calls.Load(), cancelled.Load())
	}
}

func TestHeroRetryOnlyMissingData(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	var failures atomic.Int32
	u.a.publicTransport = publicTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "overfast-api.tekrop.fr" && failures.Add(1) == 2 {
			return nil, errors.New("transient")
		}
		return wire.RoundTrip(r)
	})
	u.openSettings()
	u.openGuide("")
	h, _ := knowledge.Find("温斯顿")
	u.chooseGuide(h)
	settlePublic(t, u)
	v := &u.guide
	first := v.cache.inputs[h.Key]
	u.loadGuide(true)
	settlePublic(t, u)
	if !v.partial || v.cache.inputs[h.Key].StatsAt != first.StatsAt || len(v.profile.Abilities) == 0 {
		t.Fatal("a failed provider discarded or redated its last good response")
	}
	u.goBack()
	u.chooseGuide(h)
	settlePublic(t, u)
	if !v.partial || failures.Load() != 2 {
		t.Fatal("returning to a hero forgot the failed check or retried too soon")
	}
	u.loadGuide(true)
	settlePublic(t, u)
	if v.partial || failures.Load() != 3 || wire.workshop.Load() != 2 || wire.wiki.Load() != 2 {
		t.Fatalf("retry reread successful providers: stats=%d workshop=%d wiki=%d", failures.Load(), wire.workshop.Load(), wire.wiki.Load())
	}
}

func TestHeroRefreshRejectsEmptyReplacement(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	var incomplete atomic.Bool
	u.a.publicTransport = publicTestTransport(func(r *http.Request) (*http.Response, error) {
		if incomplete.Load() && r.URL.String() == knowledge.StatsURL("winston") {
			return publicReply(`{"role":"tank"}`), nil
		}
		return wire.RoundTrip(r)
	})
	u.openGuide("温斯顿")
	settlePublic(t, u)
	v := &u.guide
	previous := v.cache.inputs[v.hero.Key].StatsAt
	incomplete.Store(true)
	u.loadGuide(true)
	settlePublic(t, u)
	if !v.partial || v.cache.inputs[v.hero.Key].StatsAt != previous || len(v.profile.Abilities) == 0 || v.profile.Total == nil {
		t.Fatal("a role-only response replaced the previous skills and health")
	}
}

func TestPublicRecheckTargetsVisiblePageOnly(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	u.a.publicTransport = wire
	u.openGuide("温斯顿")
	settlePublic(t, u)
	v := &u.guide
	in := v.cache.inputs[v.hero.Key]
	in.StatsAt = time.Now().Add(-16 * time.Minute)
	v.cache.inputs[v.hero.Key] = in
	u.a.minimized = true
	u.recheckPublic()
	settlePublic(t, u)
	if wire.stats.Load() != 1 {
		t.Fatal("updated a minimized window")
	}
	u.a.minimized = false
	u.recheckPublic()
	u.recheckPublic()
	settlePublic(t, u)
	if wire.stats.Load() != 2 || wire.workshop.Load() != 1 || wire.wiki.Load() != 1 || wire.patch.Load() != 0 {
		t.Fatalf("unexpected traffic: stats=%d workshop=%d entity=%d patches=%d", wire.stats.Load(), wire.workshop.Load(), wire.wiki.Load(), wire.patch.Load())
	}
	u.guideTab("changes")
	settlePublic(t, u)
	v.history.current.loaded = time.Now().Add(-16 * time.Minute)
	u.guideTab("skills")
	u.recheckPublic()
	if wire.patch.Load() != 2 || v.history.loading {
		t.Fatal("queried another tab")
	}
	u.guideTab("changes")
	settlePublic(t, u)
	if wire.patch.Load() != 4 || v.history.problem != "" {
		t.Fatal("returning to a stale month did not update it")
	}
	u.openPatches()
	if u.patches.loading || wire.patch.Load() != 4 {
		t.Fatal("standalone patch reader ignored the hero page's updated cache")
	}
	u.patches.current.loaded = time.Now().Add(-16 * time.Minute)
	u.patches.mode, u.scrollPanel = "5v5", 92
	u.recheckPublic()
	settlePublic(t, u)
	if wire.patch.Load() != 6 || u.patches.mode != "5v5" || u.scrollPanel != 92 {
		t.Fatal("automatic patch check lost the reader's place")
	}
}

func TestHeroSwitchSharesWorkshopRequest(t *testing.T) {
	u := patchCanvas(t)
	wire := &guideFixture{}
	wait, release := make(chan struct{}), make(chan struct{})
	var shared atomic.Int32
	u.a.publicTransport = publicTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != knowledge.WorkshopURL {
			return wire.RoundTrip(r)
		}
		if shared.Add(1) == 1 {
			close(wait)
		}
		select {
		case <-release:
			return publicReply(`[{"name":"Winston","role":"tank","age":31},{"name":"Tracer","role":"damage","age":28}]`), nil
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	u.openGuide("")
	first, _ := knowledge.Find("温斯顿")
	next, _ := knowledge.Find("猎空")
	u.chooseGuide(first)
	select {
	case <-wait:
	case <-time.After(3 * time.Second):
		t.Fatal("missing shared request")
	}
	u.goBack()
	u.chooseGuide(next)
	close(release)
	settlePublic(t, u)
	if shared.Load() != 1 || u.guide.hero != next || u.guide.profile.Age == nil || *u.guide.profile.Age != 28 {
		t.Fatalf("switching heroes: shared reads=%d profile=%+v", shared.Load(), u.guide.profile)
	}
}

func TestWin32PublicRefresh(t *testing.T) {
	wire := &guideFixture{}
	nativeRun(t, nil, wire, func(a *App) error {
		u := a.main.(*nativeUI)
		click := func(id string) error { return onUI(a, func() error { return nativeClick(u, id) }) }
		if err := nativeWait(a, "home", func(u *nativeUI) bool { return u.edits["query"] != nil }); err != nil {
			return err
		}
		if err := click("patches"); err != nil {
			return err
		}
		if err := nativeWait(a, "patch list", func(u *nativeUI) bool {
			return u.patches.current != nil && u.edits["patchQuery"] != nil
		}); err != nil {
			return err
		}
		if err := click("patchMode-6v6"); err != nil {
			return err
		}
		wire.offline.Store(true)
		if err := onUI(a, func() error {
			u.setValue("patchQuery", "温斯顿")
			return nativeClick(u, "patchReload")
		}); err != nil {
			return err
		}
		if err := nativeWait(a, "offline retry", func(u *nativeUI) bool {
			return !u.patches.loading && u.patches.problem != ""
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if u.patches.current == nil || u.patches.mode != "6v6" || u.value("patchQuery") != "温斯顿" {
				return errors.New("refresh cleared patch reader filters")
			}
			return nativeShot(u, "patch-refresh-offline")
		}); err != nil {
			return err
		}
		wire.offline.Store(false)
		if err := click("patchReload"); err != nil {
			return err
		}
		if err := nativeWait(a, "patch retry", func(u *nativeUI) bool {
			return !u.patches.loading && u.patches.notice != "" && u.patches.problem == ""
		}); err != nil {
			return err
		}
		if err := onUI(a, func() error {
			if err := nativeShot(u, "patch-refresh-ok"); err != nil {
				return err
			}
			u.patches.current.loaded = time.Now().Add(-16 * time.Minute)
			procShow.Call(a.hwnd, swMinimize)
			sendMessage.Call(a.hwnd, wmTimer, publicTimer, 0)
			if !a.minimized || u.patches.loading {
				return errors.New("timer refreshed a minimized window")
			}
			procShow.Call(a.hwnd, swRestore)
			return nil
		}); err != nil {
			return err
		}
		return nativeWait(a, "restore and recheck", func(u *nativeUI) bool {
			return !a.minimized && !u.patches.loading && !u.patches.needsUpdate() &&
				u.patches.query == "温斯顿" && u.patches.mode == "6v6"
		})
	})
}
