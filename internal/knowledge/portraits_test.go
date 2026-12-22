// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"os"
	"strings"
	"testing"
)

const (
	iconExample  = "https://img.166.net/gameyw-misc/opd/squash/20261009/Example_1-X.png"
	smallExample = "https://d15f34w2p8l1cc.cloudfront.net/overwatch/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.png"
)

func TestAllowedPortrait(t *testing.T) {
	for _, url := range []string{iconExample, smallExample} {
		if !AllowedPortrait(url) {
			t.Fatal("expected official image path")
		}
		for _, bad := range []string{
			" " + url, url + "\n", url + "?x=1", url + "#a", url + "/../../file.png",
			strings.Replace(url, "https:", "http:", 1),
			strings.Replace(url, "https://", "https://user@", 1),
			strings.Replace(url, ".net/", ".net.evil.invalid/", 1),
			strings.Replace(url, ".net/", ".net:443/", 1),
			strings.Replace(url, ".png", ".svg", 1),
		} {
			if AllowedPortrait(bad) {
				t.Errorf("accepted %q", bad)
			}
		}
	}
	for _, bad := range []string{
		strings.Replace(iconExample, "20261009", "2026100", 1),
		strings.Replace(iconExample, "Example_1-X", "%2e%2e", 1),
		strings.Replace(smallExample, "abc", "Abc", 1),
		strings.Replace(smallExample, "abc", "ac", 1),
	} {
		if AllowedPortrait(bad) {
			t.Errorf("accepted invalid image name %q", bad)
		}
	}
}

func TestPortraitIndex(t *testing.T) {
	const index = "https://s.166.net/config/ds_ow/ow_hero_config.json"
	const body = `[
		{"name":" 美 ","heroGuid":" 207100000000000001 ","smallIconUrl":" ` + smallExample + ` ","icon":" ` + iconExample + ` "},
		{"name":"Mei","heroGuid":"207100000000000001","smallIconUrl":"` + smallExample + `","icon":"` + iconExample + `"},
		{"name":"士兵：76","heroGuid":"207100000000000002","smallIconUrl":"https://evil.invalid","icon":"` + iconExample + `"},
		{"name":"D.va","heroGuid":"207100000000000003","smallIconUrl":"` + smallExample + `","icon":1},
		{"name":"美国","heroGuid":"207100000000000004","icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":"20710000000000005","icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":"207200000000000005","icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":"20710000000000000A","icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":207100000000000005,"icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":"207100000000000005","icon":"https://evil.invalid/image.png"}
	]`
	got, err := FetchPortraits(t.Context(), publicFixture(t, index, body))
	if err != nil || len(got) != 3 ||
		got["mei"] != (Portrait{"207100000000000001", smallExample, iconExample}) ||
		got["soldier-76"] != (Portrait{"207100000000000002", "", iconExample}) ||
		got["dva"] != (Portrait{"207100000000000003", smallExample, ""}) {
		t.Fatal(got, err)
	}
}

func TestPortraitConflicts(t *testing.T) {
	const body = `[
		{"name":"D.Va","heroGuid":"207100000000000001","icon":"` + iconExample + `"},
		{"name":"D.va","heroGuid":"207100000000000002","icon":"` + iconExample + `"},
		{"name":"D.Va","heroGuid":"207100000000000001","icon":"` + iconExample + `"},
		{"name":"美","heroGuid":"207100000000000003","icon":"` + iconExample + `"},
		{"name":"安娜","heroGuid":"207100000000000003","icon":"` + iconExample + `"},
		{"name":"美","heroGuid":"207100000000000003","icon":"` + iconExample + `"},
		{"name":"温斯顿","heroGuid":"207100000000000004","icon":"` + iconExample + `"}
	]`
	got, err := FetchPortraits(t.Context(), publicFixture(t, PortraitIndexURL, body))
	if err != nil || len(got) != 1 || got["winston"].GUID != "207100000000000004" {
		t.Fatal(got, err)
	}
	if got, err := FetchPortraits(t.Context(), publicFixture(t, PortraitIndexURL, "[]")); err == nil || len(got) != 0 {
		t.Fatal("empty index must not replace a previously valid one")
	}
}

// Check one public index on demand, without downloading a roster of images.
func TestPortraitIndexLive(t *testing.T) {
	if os.Getenv("OW_TEST_GUIDE_LIVE") != "1" {
		t.Skip("explicit network check only")
	}
	got, err := FetchPortraits(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range Roster() {
		p := got[h.Key]
		if !portraitGUID.MatchString(p.GUID) || !AllowedPortrait(p.Icon) || !AllowedPortrait(p.Small) {
			t.Errorf("missing portrait for %s", h.Key)
		}
	}
	t.Logf("matched %d / %d", len(got), len(Roster()))
}
