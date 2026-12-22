// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/patchnotes"
)

// A hidden static host owns the search edit. The tests do not open the
// browser or sign in, take focus, or send mouse input to the desktop.
func patchCanvas(t *testing.T) *nativeUI {
	t.Helper()
	u := iconCanvas(t)
	hwnd := first(user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 800, 520, 0, 0, 0, 0))
	if hwnd == 0 {
		t.Fatal("create hidden host")
	}
	u.a = &App{hwnd: hwnd, done: make(chan struct{}), queue: make(chan func(), 16)}
	u.ctx, u.cancel = context.WithCancel(t.Context())
	u.edits = map[string]*editControl{}
	t.Cleanup(func() {
		u.cancel()
		u.a.cleanup.Wait()
		u.destroyEdits()
		procDestroy.Call(hwnd)
	})
	return u
}

type patchFixture struct {
	held         chan struct{}
	translations atomic.Int32
}

func (f *patchFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.URL.Host {
	case "ow.blizzard.cn":
		if strings.HasSuffix(r.URL.Path, ".json") {
			body = `{"list":[{"url":"https://ow.blizzard.cn/news/patch-notes/live/2026/11/index.html"}]}`
		} else {
			body = `<div class="PatchNotes-patch"><h3>补丁说明 2026年11月14日</h3><h4>5v5英雄更新</h4><p>部分技能冷却时间减少。</p><h4>6v6英雄更新</h4><p>部分技能冷却时间延长。</p></div>`
		}
	case "overwatch.blizzard.com":
		if strings.Contains(r.URL.Path, "/2026/10/") {
			<-r.Context().Done()
			close(f.held)
			return nil, r.Context().Err()
		}
		body = `<div class="PatchNotes-patch"><div id="patch-2026-11-17"></div><h3>Overwatch Retail Patch Notes</h3><h4>Tank</h4><p>Changes to enhance mobility.</p></div>
 <div class="PatchNotes-patch"><div id="patch-2026-11-17"></div><h3>Technical Test</h3><h4>Technical Test</h4><p>Testing.</p></div>`
	case "api.mymemory.translated.net":
		f.translations.Add(1)
		if r.URL.Query().Get("q") != "Changes to enhance mobility." {
			return nil, fmt.Errorf("unexpected translation")
		}
		body = `{"responseStatus":200,"responseData":{"translatedText":"提高机动性的调整。"}}`
	default:
		return nil, fmt.Errorf("unexpected public host")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestPatchReaderWorkflow(t *testing.T) {
	u := patchCanvas(t)
	wire := &patchFixture{held: make(chan struct{})}
	u.a.publicTransport = wire
	v := &u.patches
	settle := func() {
		t.Helper()
		select {
		case done := <-u.a.queue:
			done()
		case <-time.After(3 * time.Second):
			t.Fatal("public request never delivered")
		}
	}
	render := func() {
		u.hits = nil
		u.area = region{0, 0, 672, 421}
		u.drawPatches(672, 421)
		u.drawWindowButtons(672)
	}
	hit := func(id string) target {
		for _, h := range u.hits {
			if h.id == id && h.run != nil && u.at(h.x+h.w/2, h.y+h.h/2).id == id {
				return h
			}
		}
		return target{}
	}
	click := func(id string) {
		t.Helper()
		render()
		h := hit(id)
		if h.run == nil {
			t.Fatalf("%s missing or obscured", id)
		}
		h.run()
	}
	u.openPatches()
	settle()
	render()
	if v.source != patchnotes.CN || v.visibleMonth() != "2026-11" || v.canTranslate() || hit("patchTranslate").run != nil {
		t.Fatal("Chinese default or translation gating failed")
	}
	u.translatePatch()
	if v.translating || wire.translations.Load() != 0 {
		t.Fatal("sent Chinese announcement")
	}
	click("patchMode-6v6")
	render()
	if len(v.layout.rows) != 2 || v.layout.rows[1].text != "部分技能冷却时间延长。" {
		t.Fatal("mixed modes", v.layout.rows)
	}
	click("patch-global")
	settle()
	if !v.canTranslate() || len(v.current.Notes) != 2 || v.mode != "" {
		t.Fatal("missing newest English announcement")
	}
	click("patchTranslate")
	settle()
	if !v.translated || !patchnotes.IsChinese(*v.note()) || patchnotes.IsChinese(*v.original()) {
		t.Fatal("translation replaced source")
	}
	click("patchTranslate")
	click("patchTranslate")
	if !v.translated || wire.translations.Load() != 1 {
		t.Fatal("did not reuse cached translation")
	}
	click("patchVersion-1")
	render()
	if v.canTranslate() || v.translated || hit("patchTranslate").run != nil || patchKind(*v.note()) != "技术测试" {
		t.Fatal("same-day versions were merged")
	}
	click("patchReload")
	settle()
	if v.index != 1 || patchKind(*v.note()) != "技术测试" || v.canTranslate() {
		t.Fatal("refresh switched to the wrong announcement")
	}
	click("patchLatest")
	settle()
	if v.index != 0 || !v.translated || wire.translations.Load() != 1 {
		t.Fatal("latest lost its cached translation")
	}
	click("patchPrev")
	if v.visibleMonth() != "2026-10" || v.note() != nil {
		t.Fatal("new month displayed stale content")
	}
	click("patch-cn")
	select {
	case <-wire.held:
	case <-time.After(3 * time.Second):
		t.Fatal("month change failed to cancel request")
	}
	if v.canTranslate() || v.note() == nil || !patchnotes.IsChinese(*v.note()) {
		t.Fatal("wrong source after cancelled request")
	}
	click("patchBack")
	if u.panel != "" || v.current != nil {
		t.Fatal("reader did not close")
	}
}

func TestPatchCacheAndSearch(t *testing.T) {
	old := &patchMonth{source: patchnotes.Global, latest: true, Page: patchnotes.Page{Month: "2026-11", Notes: []patchnotes.Note{{Title: "old"}}}, translation: &patchnotes.Note{Title: "旧译文"}}
	next := &patchMonth{source: patchnotes.Global, latest: true, Page: patchnotes.Page{Month: "2026-12", Notes: []patchnotes.Note{{Title: "new"}}}}
	u := &nativeUI{}
	u.patches.remember(old)
	u.patches.remember(next)
	u.patches.current = old
	u.choosePatch(0)
	if u.patches.translated || u.patches.canTranslate() || u.patches.cached(patchnotes.Global, "") != next {
		t.Fatal("old translation shown with no access to original")
	}
	section := patchnotes.Section{Title: "重装", Lines: []patchnotes.Line{
		{Kind: "hero", Text: "英雄甲"}, {Kind: "ability", Text: "火焰"}, {Kind: "bullet", Text: "数值调整"}, {Kind: "ability", Text: "护盾"}, {Kind: "bullet", Text: "冷却时间缩短"}, {Kind: "hero", Text: "英雄乙"}, {Kind: "ability", Text: "另一技能"},
	}}
	for query, want := range map[string][]int{"英雄甲": {0, 1, 2, 3, 4}, "冷却": {0, 3, 4}, "火焰": {0, 1, 2}, "无匹配": {}, "重装": {0, 1, 2, 3, 4, 5, 6}} {
		var expected []patchnotes.Line
		for _, idx := range want {
			expected = append(expected, section.Lines[idx])
		}
		if got := matchPatchLines(section, query); !slices.Equal(got, expected) {
			t.Errorf("query %s: %+v", query, got)
		}
	}
}

func TestPatchTextReflow(t *testing.T) {
	u := patchCanvas(t)
	text := strings.Repeat("英雄技能调整，机动性提升 25%，testing balance. 🎯", 40)
	compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for _, width := range []int{30, 340, 670} {
		lines := u.patchWrap(text, width, 15)
		if len(lines) < 2 || compact(strings.Join(lines, "")) != compact(text) {
			t.Errorf("lost text at width %d", width)
		}
	}
}

func TestPatchToolbarNarrow(t *testing.T) {
	u := patchCanvas(t)
	u.a.backend = &api.Server{}
	u.signedIn = true
	u.stack = []reportPage{{profile: reportProfile("fixture")}}
	u.query = "查询中"
	for _, width := range []int{672, 720, 870, 889, 890, 1024} {
		u.hits = nil
		u.area = region{0, 0, width, 421}
		u.layout(width, 421)
		u.drawWindowButtons(width)
		for _, id := range []string{"back", "collapse", "edit-query", "clearQuery", "search", "guide", "patches", "settings", "windowMin"} {
			idx := slices.IndexFunc(u.hits, func(h target) bool { return h.id == id })
			if idx < 0 {
				t.Fatalf("missing %s at %d", id, width)
			}
			h := u.hits[idx]
			if id == "edit-query" && h.w < 140 {
				t.Fatalf("player search squeezed to %d at %d", h.w, width)
			}
			if u.at(h.x+h.w/2, h.y+h.h/2).id != id {
				t.Fatalf("covered %s at %d", id, width)
			}
		}
		for _, id := range []string{"archives", "mini", "pin", "theme", "ai"} {
			if slices.ContainsFunc(u.hits, func(h target) bool { return h.id == id }) {
				t.Fatalf("unexpected toolbar control %s at %d", id, width)
			}
		}
	}
}
