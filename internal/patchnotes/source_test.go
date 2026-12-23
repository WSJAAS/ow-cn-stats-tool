// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

type patchWire func(*http.Request) (*http.Response, error)

func (f patchWire) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func patchReply(status int, text string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(text))}
}

func fakePatch(date, title string) string {
	return fmt.Sprintf(`<div class="PatchNotes-patch"><div class="anchor" id="patch-%s"></div><h3 class="PatchNotes-patchTitle">%s</h3><div class="PatchNotes-section"><h4 class="PatchNotes-sectionTitle">Tank</h4><p>Test change.</p></div></div>`, date, title)
}

func TestOfficialPatchURLs(t *testing.T) {
	for _, tc := range []struct {
		src        Source
		month, url string
	}{
		{Global, "", "https://overwatch.blizzard.com/en-us/news/patch-notes/live/"},
		{Global, "2016-05", "https://overwatch.blizzard.com/en-us/news/patch-notes/live/2016/05/"},
		{CN, "2025-02", "https://ow.blizzard.cn/news/patch-notes/live/2025/02/"},
		{CN, "2025-07", "https://ow.blizzard.cn/news/patch-notes/live/20250806/41653_1246344.html"},
		{CN, "2025-08", "https://ow.blizzard.cn/news/patch-notes/live/2025/08/"},
	} {
		if got := URL(tc.src, tc.month); got != tc.url || !AllowedURL(got) {
			t.Errorf("%s/%s got %q", tc.src, tc.month, got)
		}
	}
	if !AllowedURL(URL(CN, "")) || FirstMonth("other") != "" || URL("other", "2026-12") != "" ||
		URL(CN, "2025-01") != "" || URL(Global, "2016-04") != "" {
		t.Fatal("invalid source or date range")
	}
	for _, s := range []string{"2026-1", "2026/12", "2026-13", "abcd-01", "2026-00", "2026-12-01", "2026-12?url=test"} {
		if URL(CN, s) != "" || URL(Global, s) != "" {
			t.Error("accepted date", s)
		}
	}
	for _, raw := range []string{"", cnCalendar, cnBase, cnBase + "2025/07/", cnBase + "20250806/evil.html",
		cnBase + "2026/13/", cnBase + "2026/12/?foo", cnBase + "2026/12/#x", cnBase + "../live/2026/12/",
		globalBase + "2016/04/", globalBase + "2026/12/index.html", "http://ow.blizzard.cn/news/patch-notes/live/2026/12/",
		"https://ow.blizzard.cn@evil.example/news/patch-notes/live/2026/12/", "https://example.invalid/"} {
		if AllowedURL(raw) {
			t.Errorf("accepted unsafe or noncanonical link %q", raw)
		}
	}
}

func TestPatchFetchCalendar(t *testing.T) {
	for _, month := range []string{"2025-07", "2025-08", "2026-11", "2026-12"} {
		t.Run(month, func(t *testing.T) {
			link := URL(CN, month)
			calendarLink := link
			if strings.HasSuffix(link, "/") {
				calendarLink += "index.html"
			}
			var calls []string
			page, err := Fetch(t.Context(), CN, "", patchWire(func(req *http.Request) (*http.Response, error) {
				calls = append(calls, req.URL.String())
				if req.Method != "GET" || req.URL.RawQuery != "" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
					t.Fatal("unexpected request metadata")
				}
				if _, ok := req.Context().Deadline(); !ok {
					t.Fatal("missing request deadline")
				}
				if req.URL.String() == cnCalendar {
					return patchReply(200, fmt.Sprintf(`{"list":[{"url":%q},{"url":%q}]}`, calendarLink, cnBase+"2025/02/index.html")), nil
				}
				return patchReply(200, fakePatch(month+"-09", "Patch")), nil
			}))
			if err != nil || page.Month != month || page.URL != link || len(page.Notes) != 1 || !slices.Equal(calls, []string{cnCalendar, link}) {
				t.Fatalf("%+v %v calls=%v", page, err, calls)
			}
		})
	}
}

func TestPatchCalendarFallback(t *testing.T) {
	now := cnMonth()
	prev := now.AddDate(0, -1, 0).Format("2006-01")
	for _, calendar := range []string{`{"list":[{"url":"https://example.invalid/2026/12/"}]}`, `{"list":[]}`, `invalid`} {
		var calls []string
		page, err := Fetch(t.Context(), CN, "", patchWire(func(req *http.Request) (*http.Response, error) {
			link := req.URL.String()
			calls = append(calls, link)
			switch link {
			case cnCalendar:
				return patchReply(200, calendar), nil
			case URL(CN, now.Format("2006-01")):
				return patchReply(404, ""), nil
			case URL(CN, prev):
				return patchReply(200, fakePatch(prev+"-09", "Patch")), nil
			}
			t.Fatalf("untrusted URL %q", link)
			return nil, errors.New("unreachable")
		}))
		if err != nil || page.Month != prev || page.URL != URL(CN, prev) || len(calls) != 3 {
			t.Fatalf("fallback: %+v %v %v", page, err, calls)
		}
	}
}

func TestLatestDoesNotFallBackOnTemporaryFailure(t *testing.T) {
	for _, status := range []int{429, 503} {
		requests := 0
		_, err := Fetch(t.Context(), CN, "", patchWire(func(r *http.Request) (*http.Response, error) {
			requests++
			if r.URL.String() == cnCalendar {
				return patchReply(200, `{"list":[]}`), nil
			}
			return patchReply(status, ""), nil
		}))
		if err == nil || requests != 2 {
			t.Errorf("HTTP %d should not probe older months: requests=%d error=%v", status, requests, err)
		}
	}
}

func TestPatchRefreshOnlyRevalidatesTheSameURL(t *testing.T) {
	const tag = `W/"rev-7"`
	modified := "Tue, 01 Dec 2026 10:00:00 GMT"
	fresh, err := Fetch(t.Context(), Global, "", patchWire(func(r *http.Request) (*http.Response, error) {
		resp := patchReply(200, fakePatch("2026-12-01", "Initial"))
		resp.Header.Set("ETag", tag)
		resp.Header.Set("Last-Modified", modified)
		return resp, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	same, err := Refresh(t.Context(), Global, "", &fresh, patchWire(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("If-None-Match") != tag || r.Header.Get("If-Modified-Since") != modified {
			t.Fatal("missing validators")
		}
		return patchReply(304, ""), nil
	}))
	if err != nil || len(same.Notes) != 1 || &same.Notes[0] != &fresh.Notes[0] {
		t.Fatalf("304 should reuse the parsed page: %v", err)
	}
	for _, src := range []Source{CN, Global} {
		_, err := Refresh(t.Context(), src, "2026-12", &same, patchWire(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
				t.Fatal("validator crossed source or URL")
			}
			return patchReply(304, ""), nil
		}))
		if err == nil {
			t.Error("unexpected 304 without a matching cache entry")
		}
	}
}

func TestUnchangedCalendarStillChecksMonthlyBody(t *testing.T) {
	const month = "2026-11"
	var calendars, pages int
	wire := patchWire(func(r *http.Request) (*http.Response, error) {
		tag := r.Header.Get("If-None-Match")
		switch r.URL.String() {
		case cnCalendar:
			calendars++
			if calendars > 1 {
				if tag != `"index"` {
					t.Fatalf("missing calendar tag, got %q", tag)
				}
				return patchReply(304, ""), nil
			}
			resp := patchReply(200, fmt.Sprintf(`{"list":[{"url":%q}]}`, URL(CN, month)))
			resp.Header.Set("ETag", `"index"`)
			return resp, nil
		case URL(CN, month):
			pages++
			if pages > 1 && tag != fmt.Sprintf(`"page-%d"`, pages-1) {
				t.Fatalf("month tag not isolated, got %q", tag)
			}
			resp := patchReply(200, fakePatch(fmt.Sprintf("%s-%02d", month, pages), "Patch"))
			resp.Header.Set("ETag", fmt.Sprintf(`"page-%d"`, pages))
			return resp, nil
		}
		t.Fatalf("unexpected target %q", r.URL)
		return nil, errors.New("unreachable")
	})
	var previous *Page
	for i := 1; i <= 3; i++ {
		page, err := Refresh(t.Context(), CN, "", previous, wire)
		if err != nil || len(page.Notes) != 1 || page.Notes[0].Date != fmt.Sprintf("%s-%02d", month, i) {
			t.Fatalf("round %d: stale notes or error %v", i, err)
		}
		previous = &page
	}
}

func TestCalendarRateLimitStopsRequests(t *testing.T) {
	var requests int
	_, err := Fetch(t.Context(), CN, "", patchWire(func(*http.Request) (*http.Response, error) {
		requests++
		return patchReply(429, ""), nil
	}))
	if err == nil || requests != 1 {
		t.Fatalf("retry storm on rate limit: %v, %d", err, requests)
	}
}

func TestPatchFetchOrderAndMonth(t *testing.T) {
	body := fakePatch("2026-12-01", "First day") + fakePatch("2026-12-17", "Technical test") + fakePatch("2026-12-17", "Live patch")
	for _, month := range []string{"", "2026-12", "2026-11"} {
		page, err := Fetch(t.Context(), Global, month, patchWire(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != URL(Global, month) {
				t.Error(r.URL)
			}
			return patchReply(200, body), nil
		}))
		if month == "2026-11" {
			if !errors.Is(err, ErrNoNotes) || len(page.Notes) != 0 {
				t.Fatalf("wrong month: %+v %v", page, err)
			}
			continue
		}
		if err != nil || page.Month != "2026-12" || page.URL != URL(Global, month) || len(page.Notes) != 3 ||
			page.Notes[0].Title != "Technical test" || page.Notes[1].Title != "Live patch" || page.Notes[2].Date != "2026-12-01" {
			t.Fatalf("order or same-day records: %+v %v", page, err)
		}
	}
}

func TestPatchFetchErrors(t *testing.T) {
	for _, code := range []int{302, 404, 429, 503, 200} {
		calls := 0
		_, err := Fetch(t.Context(), Global, "2026-12", patchWire(func(r *http.Request) (*http.Response, error) {
			calls++
			resp := patchReply(code, "")
			if code == 302 {
				resp.Header.Set("Location", "https://example.invalid/")
			}
			if code == 200 {
				resp = patchReply(code, fakePatch("2026-12-01", "Patch")+strings.Repeat(" ", 4<<20))
			}
			return resp, nil
		}))
		if err == nil || calls != 1 {
			t.Fatalf("HTTP %d, calls=%d err=%v", code, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	never := patchWire(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	if _, err := Fetch(ctx, CN, "", never); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := Fetch(t.Context(), CN, "2026-13", never); err == nil {
		t.Fatal("invalid date accepted")
	}
	if _, err := Fetch(t.Context(), "other", "", never); err == nil {
		t.Fatal("invalid source accepted")
	}
}

// Explicit opt-in smoke test for the two public sites. No player login or
// local account data is involved. Only log dates and aggregate counts.
func TestOfficialPatchPagesLive(t *testing.T) {
	if os.Getenv("OW_TEST_PATCH_PAGES") != "1" {
		t.Skip("仅显式联测官方补丁页")
	}
	for _, tc := range []struct {
		src   Source
		month string
	}{
		{CN, ""}, {CN, "2026-12"}, {CN, "2026-11"}, {CN, "2026-02"},
		{CN, "2025-02"}, {CN, "2025-03"}, {CN, "2025-07"}, {CN, "2025-08"},
		{Global, ""}, {Global, "2026-12"}, {Global, "2026-11"}, {Global, "2016-05"},
	} {
		t.Run(string(tc.src)+"/"+tc.month, func(t *testing.T) {
			page, err := Fetch(t.Context(), tc.src, tc.month, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Notes) == 0 || !AllowedURL(page.URL) || tc.month != "" && page.Month != tc.month {
				t.Fatalf("unexpected month %q, link %q, notes %d", page.Month, page.URL, len(page.Notes))
			}
			for i, n := range page.Notes {
				if !strings.HasPrefix(n.Date, page.Month+"-") || i > 0 && page.Notes[i-1].Date < n.Date || len(n.Sections) == 0 {
					t.Fatalf("invalid note index %d, date %q, sections %d", i, n.Date, len(n.Sections))
				}
			}
			t.Logf("%s · %d updates · newest %s", page.Month, len(page.Notes), page.Notes[0].Date)
		})
	}
}
