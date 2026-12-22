// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type wikiWire func(*http.Request) (*http.Response, error)

func (f wikiWire) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func wikiReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func wikiHero(t *testing.T, key string) Hero {
	t.Helper()
	for _, h := range Roster() {
		if h.Key == key {
			return h
		}
	}
	t.Fatal("missing hero", key)
	return Hero{}
}

func TestWikidataRoster(t *testing.T) {
	var raw struct {
		License, Date string
		Items         []Hero
	}
	if json.Unmarshal(heroData, &raw) != nil || raw.Date != SnapshotDate || len(raw.Items) != 55 || raw.License != "https://www.wikidata.org/wiki/Wikidata:Licensing" {
		t.Fatal("unexpected CC0 snapshot")
	}
	heroes := Roster()
	if len(heroes) != len(raw.Items) {
		t.Fatal("missing playable heroes")
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	roles := []string{"tank", "damage", "support"}
	for i, h := range heroes {
		if h.Name == "" || h.English == "" || !validQID.MatchString(h.QID) || seen[h.QID] || seen[h.Key] || h.Key != heroSlug(h.English) {
			t.Fatal("missing or duplicate hero", h)
		}
		if h.QID == "Q56818623" || h.QID == "Q133862064" {
			t.Fatal("non-playable item", h)
		}
		seen[h.Key], seen[h.QID] = true, true
		if rev, err := strconv.ParseUint(h.Revision, 10, 64); err != nil || rev == 0 {
			t.Fatal("revision", h)
		}
		if h.Birthday == "" {
			if h.Key != "bastion" && h.Key != "jetpack-cat" {
				t.Fatal("unexpected missing birthday", h)
			}
		} else if d, err := time.Parse("01-02", h.Birthday); err != nil || d.Format("01-02") != h.Birthday {
			t.Fatal("invalid birthday", h)
		}
		counts[h.Role]++
		if i > 0 {
			prev := heroes[i-1]
			if slices.Index(roles, prev.Role) > slices.Index(roles, h.Role) || prev.Role == h.Role && prev.Key >= h.Key {
				t.Fatal("unstable order", prev, h)
			}
		}
	}
	if counts["tank"] != 15 || counts["damage"] != 24 || counts["support"] != 16 {
		t.Fatal(counts)
	}
	for key, name := range map[string]string{"jetpack-cat": "飞天猫", "dva": "D.Va", "dmon": "D.Mon", "soldier-76": "士兵：76", "torbjorn": "托比昂", "lucio": "卢西奥", "hudson": "哈德逊"} {
		if h := wikiHero(t, key); h.Name != name {
			t.Errorf("%s: %s", key, h.Name)
		}
	}
	heroes[0].Name = "changed"
	if Roster()[0].Name == "changed" {
		t.Fatal("caller changed the offline seed")
	}
}

const testItem = `{"entities":{"Q142141609":{"id":"Q142141609","type":"item","lastrevid":3000000000,"labels":{"mul":{"value":"Hudson"}},"claims":{"P3150":[%s]}}}}`
const testDay = `{"rank":"normal","mainsnak":{"snaktype":"value","property":"P3150","datavalue":{"type":"wikibase-entityid","value":{"id":"Q2404"}}}}`
const testDateItem = `{"entities":{"Q2404":{"id":"Q2404","type":"item","labels":{"en":{"value":"March 14"}}}}}`

func TestWikidataFetchEntity(t *testing.T) {
	h := wikiHero(t, "hudson")
	if EntityURL(h.QID) != "https://www.wikidata.org/wiki/Q142141609" {
		t.Fatal("wrong source page")
	}
	for _, tc := range []struct{ statement, want string }{
		{testDay, "03-14"},
		{strings.Replace(testDay, "Q2404", "Q2913", 1) + "," + strings.Replace(testDay, "normal", "preferred", 1), "03-14"},
		{strings.Replace(testDay, "normal", "deprecated", 1), ""},
		{`{"rank":"normal","mainsnak":{"property":"P3150","snaktype":"novalue"}}`, ""},
		{`{"rank":"preferred","mainsnak":{"property":"P3150","snaktype":"somevalue"}}`, ""},
		{"", ""},
	} {
		calls := 0
		got, err := FetchEntity(t.Context(), h, wikiWire(func(r *http.Request) (*http.Response, error) {
			calls++
			q := r.URL.Query()
			if r.Method != "GET" || r.Body != nil || r.URL.Scheme != "https" || r.URL.Host != "www.wikidata.org" || r.URL.Path != "/w/api.php" ||
				r.URL.User != nil || len(q) != 5 || q.Get("action") != "wbgetentities" || q.Get("format") != "json" || q.Get("languages") != "en|mul" ||
				len(r.Header) != 2 || r.Header.Get("Accept") != "application/json" || !strings.Contains(r.UserAgent(), "https://github.com/WSJAAS/ow-cn-stats-tool") {
				t.Fatal("unexpected request or private metadata")
			}
			if _, ok := r.Context().Deadline(); !ok {
				t.Fatal("missing deadline")
			}
			switch calls {
			case 1:
				if r.URL.String() != WikiURL(h.QID) || q.Get("ids") != h.QID || q.Get("props") != "info|labels|claims" {
					t.Fatal("hero request")
				}
				return wikiReply(fmt.Sprintf(testItem, tc.statement)), nil
			case 2:
				if q.Get("ids") != "Q2404" || q.Get("props") != "labels" {
					t.Fatal("day request")
				}
				return wikiReply(testDateItem), nil
			default:
				t.Fatal("unexpected request count")
				return nil, nil
			}
		}))
		want := h
		want.Revision = "3000000000"
		want.Birthday = tc.want
		if err != nil || got != want || (calls == 2) != (tc.want != "") {
			t.Fatalf("got %+v %v calls=%d, want %+v", got, err, calls, want)
		}
	}
}

func TestWikidataRejectsInvalidInputs(t *testing.T) {
	never := wikiWire(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	h := wikiHero(t, "hudson")
	for _, raw := range []string{"", "Q0", "Q01", "q123", "Q1/Q2", "Q1|Q2", "Q1?ids=x", "Q1#fragment", "Q123\n", "Q12345678901234567"} {
		h.QID = raw
		if WikiURL(raw) != "" || EntityURL(raw) != "" {
			t.Fatal(raw)
		}
		if _, err := FetchEntity(t.Context(), h, never); err == nil {
			t.Fatal("invalid id", raw)
		}
	}
	h.QID = wikiHero(t, "ana").QID
	if _, err := FetchEntity(t.Context(), h, never); err == nil {
		t.Fatal("mismatched identity")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := FetchEntity(ctx, wikiHero(t, "ana"), never); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWikidataFailureDoesNotLeakOrPartiallyUpdate(t *testing.T) {
	h := wikiHero(t, "hudson")
	valid := fmt.Sprintf(testItem, testDay)
	for name, body := range map[string]string{
		"invalid": "{", "null": "null", "missing": `{"entities":{}}`, "empty claims": strings.Replace(valid, testDay, "null", 1),
		"wrong id":       strings.Replace(valid, `"id":"Q142141609"`, `"id":"Q1"`, 1),
		"wrong name":     strings.Replace(valid, "Hudson", "Tracer", 1),
		"zero revision":  strings.Replace(valid, "3000000000", "0", 1),
		"older revision": strings.Replace(valid, "3000000000", "1", 1),
		"bad day id":     strings.Replace(valid, "Q2404", "Q2404&ids=Q1", 1),
		"ambiguous day":  fmt.Sprintf(testItem, testDay+","+strings.Replace(testDay, "Q2404", "Q1", 1)),
		"invalid day":    strings.Replace(testDateItem, "March 14", "February 31", 1),
		"oversize":       valid + strings.Repeat(" ", 1<<20),
		"offline":        "", "redirect": "", "day offline": "",
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			got, err := FetchEntity(t.Context(), h, wikiWire(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 && (name == "invalid day" || name == "day offline") {
					return wikiReply(valid), nil
				}
				switch name {
				case "offline", "day offline":
					return nil, errors.New("private-account https://example.invalid/")
				case "redirect":
					resp := wikiReply("")
					resp.StatusCode = http.StatusFound
					resp.Header.Set("Location", "https://example.invalid/")
					return resp, nil
				default:
					return wikiReply(body), nil
				}
			}))
			wantCalls := 1
			if name == "invalid day" || name == "day offline" {
				wantCalls = 2
			}
			if err == nil || got != (Hero{}) || calls != wantCalls || strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "private-account") {
				t.Fatalf("unsafe result %+v, calls=%d", got, calls)
			}
		})
	}
}

func TestWikidataLive(t *testing.T) {
	if os.Getenv("OW_TEST_WIKIDATA") != "1" {
		t.Skip("only for explicit public-source checks")
	}
	for _, key := range []string{"hudson", "bastion", "junkrat"} {
		h, err := FetchEntity(t.Context(), wikiHero(t, key), nil)
		if err != nil {
			t.Fatal(key, err)
		}
		t.Log(h.English, h.Revision, h.Birthday)
	}
}
