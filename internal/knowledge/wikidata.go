// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"

	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ow-cn-stats-tool/internal/patchnotes"
)

// The snapshot contains only CC0 fields from Wikidata. Chinese names and
// gameplay roles are supplied locally, not claims about the Wikidata items.
// Each source revision can be inspected at www.wikidata.org/w/index.php?oldid=...
const SnapshotDate = "2026-12-22"

//go:embed heroes-cc0.json
var heroData []byte

var slugParts = strings.NewReplacer("ö", "o", "ú", "u", ".", "", ": ", "-", ":", "-", " ", "-")

func heroSlug(name string) string {
	return slugParts.Replace(strings.ToLower(strings.TrimSpace(name)))
}

// Order follows the role picker. Keep the small manual classification separate
// from the source data, so role changes don't alter the CC0 snapshot.
var roster = sync.OnceValue(func() []Hero {
	var seed struct {
		Date  string
		Items []Hero
	}
	if json.Unmarshal(heroData, &seed) != nil || seed.Date != SnapshotDate {
		panic("invalid embedded Wikidata snapshot")
	}
	roles := []struct{ role, keys string }{
		{"tank", "dmon dva domina doomfist hazard junker-queen mauga orisa ramattra reinhardt roadhog sigma winston wrecking-ball zarya"},
		{"damage", "anran ashe bastion cassidy echo emre freja genji hanzo hudson junkrat mei pharah reaper shion sierra sojourn soldier-76 symmetra torbjorn tracer vendetta venture widowmaker"},
		{"support", "ana baptiste brigitte doctrine illari jetpack-cat juno kiriko lifeweaver lucio mercy mizuki moira sombra wuyang zenyatta"},
	}
	byKey := make(map[string]Hero, len(seed.Items))
	for _, h := range seed.Items {
		h.Key = heroSlug(h.English)
		h.Name, _ = patchnotes.LocalChinese(h.English)
		byKey[h.Key] = h
	}
	heroes := make([]Hero, 0, len(seed.Items))
	for _, group := range roles {
		keys := strings.Fields(group.keys)
		slices.Sort(keys)
		for _, key := range keys {
			h, ok := byKey[key]
			if !ok {
				panic("missing Wikidata hero: " + key)
			}
			h.Role = group.role
			heroes = append(heroes, h)
		}
	}
	return heroes
})

// Roster returns a fresh copy in role order, then by normalized English name.
func Roster() []Hero { return slices.Clone(roster()) }

var validQID = regexp.MustCompile(`^Q[1-9][0-9]{0,15}$`)

// EntityURL links to the human-readable source, while WikiURL is the exact
// JSON request. Neither accepts a caller-provided host, path or query.
func EntityURL(qid string) string {
	if !validQID.MatchString(qid) {
		return ""
	}
	return "https://www.wikidata.org/wiki/" + qid
}

func WikiURL(qid string) string { return entityAPI(qid, true) }

func entityAPI(qid string, claims bool) string {
	if !validQID.MatchString(qid) {
		return ""
	}
	props := "labels"
	if claims {
		props = "info%7Clabels%7Cclaims"
	}
	return "https://www.wikidata.org/w/api.php?action=wbgetentities&format=json&ids=" + qid + "&languages=en%7Cmul&props=" + props
}

var errWikiData = errors.New("无法核实 Wikidata 条目")

type wikiEntity struct {
	ID, Type string
	Revision uint64 `json:"lastrevid"`
	Labels   map[string]struct{ Value string }
	Claims   *struct {
		Birthdays []birthdayClaim `json:"P3150"`
	}
}

func (e wikiEntity) label() string {
	if s := e.Labels["en"].Value; s != "" {
		return s
	}
	return e.Labels["mul"].Value
}

// P3150 references an item for a day of the year. A date item is not an
// integer offset, so read its public label instead of guessing the day.
type birthdayClaim struct {
	Rank     string
	MainSnak struct {
		SnakType, Property string
		DataValue          struct {
			Type  string
			Value struct{ ID string }
		}
	}
}

func (e wikiEntity) birthdayID() (string, error) {
	for _, claim := range e.Claims.Birthdays {
		switch claim.Rank {
		case "preferred", "normal", "deprecated":
		default:
			return "", errWikiData
		}
	}
	for _, rank := range []string{"preferred", "normal"} {
		var day string
		found := false
		for _, claim := range e.Claims.Birthdays {
			if claim.Rank != rank {
				continue
			}
			s := claim.MainSnak
			if s.Property != "P3150" {
				return "", errWikiData
			}
			var id string
			switch s.SnakType {
			case "novalue", "somevalue":
			case "value":
				id = s.DataValue.Value.ID
				if s.DataValue.Type != "wikibase-entityid" || !validQID.MatchString(id) {
					return "", errWikiData
				}
			default:
				return "", errWikiData
			}
			if found && day != id {
				return "", errWikiData
			}
			day, found = id, true
		}
		if found {
			return day, nil
		}
	}
	return "", nil
}

func getWikiItem(ctx context.Context, tr http.RoundTripper, qid string, claims bool) (wikiEntity, error) {
	var zero wikiEntity
	link := entityAPI(qid, claims)
	if link == "" {
		return zero, errWikiData
	}
	var data struct {
		Entities map[string]wikiEntity
	}
	if err := publicJSON(ctx, link, tr, &data); err != nil {
		return zero, err
	}
	e := data.Entities[qid]
	if e.ID != qid || e.Type != "item" || e.label() == "" {
		return zero, errWikiData
	}
	return e, nil
}

// FetchEntity checks a single known hero and at most one birthday reference.
// Never substitute a remote name, role or arbitrary link into the local card.
func FetchEntity(ctx context.Context, h Hero, tr http.RoundTripper) (Hero, error) {
	i := slices.IndexFunc(roster(), func(item Hero) bool { return item.QID == h.QID })
	if i < 0 || h.Key != roster()[i].Key || heroSlug(h.English) != h.Key {
		return Hero{}, errWikiData
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	e, err := getWikiItem(ctx, tr, h.QID, true)
	if err != nil {
		return Hero{}, err
	}
	previous, err := strconv.ParseUint(h.Revision, 10, 64)
	if err != nil || e.Claims == nil || e.Revision == 0 || e.Revision < previous || heroSlug(e.label()) != h.Key {
		return Hero{}, errWikiData
	}
	day, err := e.birthdayID()
	if err != nil {
		return Hero{}, err
	}
	h.Revision = strconv.FormatUint(e.Revision, 10)
	h.Birthday = ""
	if day != "" {
		item, err := getWikiItem(ctx, tr, day, false)
		if err != nil {
			return Hero{}, err
		}
		date, err := time.Parse("January 2", item.label())
		if err != nil {
			return Hero{}, errWikiData
		}
		h.Birthday = date.Format("01-02")
	}
	return h, nil
}
