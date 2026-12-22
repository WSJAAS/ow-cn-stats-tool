// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type publicWire func(*http.Request) (*http.Response, error)

func (f publicWire) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func publicReply(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func publicFixture(t *testing.T, url, body string) publicWire {
	t.Helper()
	calls := 0
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("expected one public request, got %d", calls)
		}
	})
	return func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.Body != nil || r.URL.String() != url ||
			len(r.Header) != 2 || r.Header.Get("Accept") != "application/json" || r.UserAgent() != "OWCNStats/1.0 (https://github.com/WSJAAS/ow-cn-stats-tool/issues)" {
			t.Fatal("unexpected address or private request metadata")
		}
		if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 8*time.Second {
			t.Fatal("missing or excessive timeout")
		}
		return publicReply(body), nil
	}
}

func TestPublicStats(t *testing.T) {
	const url = "https://overfast-api.tekrop.fr/heroes/soldier-76?locale=zh-tw"
	h := Hero{Key: "soldier-76", Name: "private", English: "private", QID: "private", Revision: "private"}
	stats, err := FetchStats(t.Context(), h, publicFixture(t, url, `{
		"role":"damage","subrole":"Specialist","portrait":"private",
		"hitpoints":{"health":150,"armor":0,"shields":null,"total":150},
		"abilities":[{"name":"<b>甲</b>","description":"距離 <b>7.50</b> 公尺<br>+12.25%","icon":"private"},
			{"name":"<script>private</script>","description":"private"}],
		"perks":{"minor":[{"name":"乙","description":"&lt;b&gt;0.05&lt;/b&gt; 秒"}],
			"major":[{"name":"丙","description":"A &amp; B\u00ad\u00a0&lt; 5"}]},
		"stadium_powers":[{"name":"丁","description":"<script>private</script><a href=\"https://private.invalid\">說明</a> https://private.invalid/data"}]
	}`))
	if err != nil || stats.Role != "damage" || stats.Subrole != "specialist" ||
		stats.Health == nil || *stats.Health != 150 || stats.Armor == nil || *stats.Armor != 0 ||
		stats.Shields != nil || stats.Total == nil || *stats.Total != 150 {
		t.Fatal(stats, err)
	}
	for _, tc := range []struct {
		list []Skill
		want Skill
	}{
		{stats.Abilities, Skill{"甲", "距離 7.50 公尺 +12.25%"}},
		{stats.Minor, Skill{"乙", "0.05 秒"}},
		{stats.Major, Skill{"丙", "A & B < 5"}},
		{stats.Powers, Skill{"丁", "說明"}},
	} {
		if len(tc.list) != 1 || tc.list[0] != tc.want {
			t.Fatalf("expected %+v, got %+v", tc.want, tc.list)
		}
	}
}

func TestWorkshopProjection(t *testing.T) {
	const url = "https://workshop.codes/api/heroes.json"
	heroes, err := FetchWorkshop(t.Context(), publicFixture(t, url, `[
		{"name":" <i>Lúcio</i> ","role":"Support","subrole":"Medic","age":0,"stadium":false,
		 "release_date":"2024-01-12","birth_date":"02-29","story":"private","portrait":"private","description":"private"},
		{"name":"LÚCIO","role":"Support","subrole":"Medic","age":0,"stadium":false,
		 "release_date":"2024-01-12","birth_date":"02-29"},
		{"name":"D.Va","role":"Tank","age":null,"birth_date":"Unknown","release_date":"2025-02-29"},
		{"name":"D.va","role":"Tank","age":null,"birth_date":"Unknown","release_date":"2025-02-29"},
		{"name":"Echo","role":"Damage","age":-1,"birth_date":"04-31","stadium":true},
		{"name":"<script>private</script>","role":"Support"},
		{"name":"private","role":"<img>"}
	]`))
	if err != nil || len(heroes) != 3 {
		t.Fatal(heroes, err)
	}
	a, b, c := heroes[0], heroes[1], heroes[2]
	if a.English != "Lúcio" || a.Role != "support" || a.Subrole != "medic" || a.Age == nil || *a.Age != 0 ||
		a.Stadium == nil || *a.Stadium || a.Birthday != "02-29" || a.Release != "2024-01-12" {
		t.Fatal(a)
	}
	if b.English != "D.Va" || b.Age != nil || b.Stadium != nil || b.Birthday != "" || b.Release != "" ||
		c.Age != nil || c.Birthday != "" || c.Stadium == nil || !*c.Stadium {
		t.Fatal(b, c)
	}
	if raw, err := json.Marshal(heroes); err != nil || strings.Contains(string(raw), "private") {
		t.Fatal("unrequested data escaped projection")
	}
}

func TestWorkshopRejectsConflictingDuplicates(t *testing.T) {
	heroes, err := FetchWorkshop(t.Context(), publicFixture(t, WorkshopURL, `[
		{"name":"D.va","role":"Tank","age":20},
		{"name":"Ana","role":"Support","stadium":false},
		{"name":"D.Va","role":"Tank","age":21},
		{"name":"Mei","role":"Damage"},
		{"name":"D.va","role":"Tank","age":20},
		{"name":"ana","role":"Support","stadium":null}
	]`))
	if err != nil || len(heroes) != 1 || heroes[0].English != "Mei" {
		t.Fatalf("disputed data returned or unaffected hero lost: %+v, %v", heroes, err)
	}
}

func TestPublicRejectsInvalidKeys(t *testing.T) {
	never := publicWire(func(*http.Request) (*http.Response, error) {
		t.Fatal("requested an invalid hero")
		return nil, nil
	})
	for _, key := range []string{"", "private", "/dva", "a/b", "../abc", "x%2fy", "a?x=1", "https://private.invalid", "a#b", "a--b", "A", "a\n", strings.Repeat("a", 49)} {
		if _, err := FetchStats(t.Context(), Hero{Key: key}, never); err == nil || StatsURL(key) != "" {
			t.Errorf("accepted %q", key)
		}
	}
}

func TestPublicErrors(t *testing.T) {
	for _, body := range []string{
		"null", "[]", "{}", "<html>private", `{"role":"tank"} {}`,
		`{"role":"tank","hitpoints":{"armor":-1}}`, `{"role":"tank","hitpoints":{"health":1.5}}`,
		`{"role":"tank"}` + strings.Repeat(" ", publicLimit),
	} {
		_, err := FetchStats(t.Context(), Hero{Key: "winston"}, publicFixture(t, StatsURL("winston"), body))
		if err == nil {
			t.Error("invalid or oversized data accepted")
		}
	}
	for _, code := range []int{0, 302, 403, 429, 503} {
		calls := 0
		_, err := FetchWorkshop(t.Context(), publicWire(func(*http.Request) (*http.Response, error) {
			calls++
			if code == 0 {
				return nil, errors.New("https://private.invalid/id")
			}
			resp := publicReply("private")
			resp.StatusCode = code
			resp.Header = http.Header{"Location": {"https://private.invalid/id"}}
			return resp, nil
		}))
		if err == nil || calls != 1 || strings.ContainsAny(err.Error(), "/:") || strings.Contains(err.Error(), "private") {
			t.Fatalf("unsafe failure for status %d (calls=%d): %v", code, calls, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond*20)
	defer cancel()
	_, err := FetchWorkshop(ctx, publicWire(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
