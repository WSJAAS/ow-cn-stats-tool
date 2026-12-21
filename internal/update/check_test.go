// SPDX-License-Identifier: GPL-3.0-only

package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const newer = `{"tag_name":"v0.10.0","draft":false,"prerelease":false,
	"html_url":"https://example.invalid/ignore","assets":[{"name":"notes.txt"},
	{"name":"OWStats-win-x64.zip","state":"uploaded","browser_download_url":"https://example.invalid/ignore"}]}`

func reply(body string) roundTrip {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func TestCheckPublicRelease(t *testing.T) {
	const repo = "https://github.com/WSJAAS/ow-cn-stats-tool"
	if RepositoryURL != repo || ReleaseURL != repo+"/releases/latest" {
		t.Fatal("unexpected browser destination")
	}
	for _, test := range []struct{ current, want string }{
		{"v0.9.99", "v0.10.0"},
		{"v0.9.99.255", "v0.10.0"},
		{"v0.10.0", ""},
		{"v0.10.0.1", ""},
		{"v0.10.1", ""},
		{"v1.0.0", ""},
	} {
		got, err := Check(t.Context(), test.current, roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet || r.URL.String() != "https://api.github.com/repos/WSJAAS/ow-cn-stats-tool/releases/latest" || r.Body != nil {
				t.Fatal("unexpected request")
			}
			if len(r.Header) != 2 || r.UserAgent() != "ow-cn-stats-tool" || r.Header.Get("Accept") != "application/vnd.github+json" {
				t.Fatal("unexpected headers")
			}
			if _, ok := r.Context().Deadline(); !ok {
				t.Fatal("missing deadline")
			}
			return reply(newer)(r)
		}))
		if err != nil || got != test.want {
			t.Errorf("current=%s, got %q, %v", test.current, got, err)
		}
	}
}

func TestUnusableReleases(t *testing.T) {
	for _, tag := range []string{"", "1.2.3", "v1.2", "v1.2.3.4", "v1.2.3-rc1", "v1.2.3+build", "v01.2.3", "v1.2.65536", "v1.2.3/other"} {
		if got, err := Check(t.Context(), "v0.1.0", reply(strings.Replace(newer, "v0.10.0", tag, 1))); err == nil || got != "" {
			t.Errorf("accepted tag %q", tag)
		}
	}
	for name, body := range map[string]string{
		"truncated":   newer[:len(newer)-1],
		"trailing":    newer + "{}",
		"oversize":    newer + strings.Repeat(" ", maxResponse),
		"draft":       strings.Replace(newer, `"draft":false`, `"draft":true`, 1),
		"prerelease":  strings.Replace(newer, `"prerelease":false`, `"prerelease":true`, 1),
		"missing":     strings.Replace(newer, `"draft":false,`, "", 1),
		"null":        strings.Replace(newer, `"prerelease":false`, `"prerelease":null`, 1),
		"other asset": strings.Replace(newer, "OWStats-win-x64.zip", "OWStats-native-win-x64.zip", 1),
		"uploading":   strings.Replace(newer, "uploaded", "open", 1),
	} {
		if got, err := Check(t.Context(), "v0.1.0", reply(body)); err == nil || got != "" {
			t.Errorf("accepted %s", name)
		}
	}
	_, err := Check(t.Context(), "开发构建", roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid local version should not trigger a request")
		return nil, nil
	}))
	if err == nil {
		t.Fatal("unknown version treated as current")
	}
}

func TestCheckErrors(t *testing.T) {
	for _, test := range []struct {
		code       int
		key, value string
		limited    bool
	}{
		{429, "", "", true},
		{403, "X-RateLimit-Remaining", "0", true},
		{403, "Retry-After", "60", true},
		{403, "", "", false},
		{404, "", "", false},
		{503, "", "", false},
		{302, "Location", "https://example.invalid/redirect", false},
	} {
		calls := 0
		got, err := Check(t.Context(), "v0.1.0", roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("unexpected retry or redirect")
			}
			header := make(http.Header)
			if test.key != "" {
				header.Set(test.key, test.value)
			}
			return &http.Response{StatusCode: test.code, Header: header, Body: io.NopCloser(strings.NewReader(newer))}, nil
		}))
		if got != "" || err == nil || errors.Is(err, ErrRateLimited) != test.limited {
			t.Errorf("HTTP %d: %q, %v", test.code, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, err := Check(ctx, "v0.1.0", roundTrip(func(r *http.Request) (*http.Response, error) {
		cancel()
		return nil, r.Context().Err()
	}))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancellation: %v", err)
	}
}
