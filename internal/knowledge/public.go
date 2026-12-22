// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	WorkshopURL = "https://workshop.codes/api/heroes.json"
	publicLimit = 1 << 20
)

var (
	publicSlug    = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	publicLink    = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://|www\.)[^\s<>]+`)
	errPublicData = errors.New("无法识别英雄资料")
)

// StatsURL only accepts a catalog key. No localized name, free-text query
// or player information is needed for the public request.
func StatsURL(key string) string {
	if len(key) > 48 || !publicSlug.MatchString(key) || !slices.ContainsFunc(roster(), func(h Hero) bool { return h.Key == key }) {
		return ""
	}
	return "https://overfast-api.tekrop.fr/heroes/" + key + "?locale=zh-tw"
}

func publicJSON(ctx context.Context, link string, tr http.RoundTripper, dst any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return errPublicData
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "OWCNStats/1.0 (https://github.com/WSJAAS/ow-cn-stats-tool/issues)")
	client := &http.Client{
		Transport:     tr,
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		// Transport errors can contain the URL, headers or proxy details.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("暂时无法读取英雄资料，请稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("英雄资料暂时不可用")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, publicLimit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > publicLimit || !utf8.Valid(data) || json.Unmarshal(data, dst) != nil {
		return errPublicData
	}
	return nil
}

// Keep inline punctuation and numbers together. No remote attributes or
// embedded elements become display text, and no resource is fetched here.
func publicText(s string) string {
	s = html.UnescapeString(s)
	if strings.Contains(s, "<") {
		doc, err := html.Parse(strings.NewReader(s))
		if err != nil {
			return ""
		}
		var text strings.Builder
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.TextNode {
				text.WriteString(n.Data)
				return
			}
			if n.Type == html.ElementNode {
				switch n.Data {
				case "head", "script", "style", "iframe", "object", "picture", "svg", "video", "template", "noscript":
					return
				case "br", "p", "div", "li":
					text.WriteByte(' ')
					defer text.WriteByte(' ')
				}
			}
			for child := range n.ChildNodes() {
				walk(child)
			}
		}
		walk(doc)
		s = text.String()
	}
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(publicLink.ReplaceAllString(s, "")), " ")
}

func publicRoles(role, subrole string) (string, string) {
	role = strings.ToLower(strings.TrimSpace(role))
	switch role {
	case "tank", "damage", "support":
	default:
		return "", ""
	}
	subrole = strings.ToLower(strings.TrimSpace(subrole))
	if len(subrole) > 48 || !publicSlug.MatchString(subrole) {
		subrole = ""
	}
	return role, subrole
}

func publicSkills(skills []Skill) []Skill {
	out := skills[:0]
	for _, skill := range skills {
		// Bound layout work per provider, even for a malformed successful response.
		if len(out) >= 128 {
			break
		}
		if len(skill.Name) > 1024 || len(skill.Description) > 8192 {
			continue
		}
		skill.Name = publicText(skill.Name)
		skill.Description = publicText(skill.Description)
		if skill.Name != "" {
			out = append(out, skill)
		}
	}
	return out
}

func FetchStats(ctx context.Context, h Hero, tr http.RoundTripper) (Stats, error) {
	link := StatsURL(h.Key)
	if link == "" {
		return Stats{}, errPublicData
	}
	var raw struct {
		Role, Subrole string
		Hitpoints     struct{ Health, Armor, Shields, Total *int }
		Abilities     []Skill
		Perks         struct{ Minor, Major []Skill }
		Powers        []Skill `json:"stadium_powers"`
	}
	if err := publicJSON(ctx, link, tr, &raw); err != nil {
		return Stats{}, err
	}
	role, subrole := publicRoles(raw.Role, raw.Subrole)
	hp := raw.Hitpoints
	for _, value := range []*int{hp.Health, hp.Armor, hp.Shields, hp.Total} {
		if value != nil && (*value < 0 || *value > 1_000_000) {
			return Stats{}, errPublicData
		}
	}
	if role == "" {
		return Stats{}, errPublicData
	}
	return Stats{
		Role: role, Subrole: subrole, Health: hp.Health, Armor: hp.Armor, Shields: hp.Shields, Total: hp.Total,
		Abilities: publicSkills(raw.Abilities), Minor: publicSkills(raw.Perks.Minor),
		Major: publicSkills(raw.Perks.Major), Powers: publicSkills(raw.Powers),
	}, nil
}

func publicDate(layout, value string) string {
	if _, err := time.Parse(layout, value); err != nil {
		return ""
	}
	return value
}

func FetchWorkshop(ctx context.Context, tr http.RoundTripper) ([]WorkshopHero, error) {
	// Only these fields are decoded. The feed also includes stories, portrait
	// links and other material that isn't part of the comparison.
	var raw []struct {
		Name, Role, Subrole string
		Birthday            string `json:"birth_date"`
		Release             string `json:"release_date"`
		Age                 *int
		Stadium             *bool
	}
	if err := publicJSON(ctx, WorkshopURL, tr, &raw); err != nil {
		return nil, err
	}
	seen := make(map[string]int)
	var heroes []WorkshopHero
	for _, h := range raw {
		name := publicText(h.Name)
		key := strings.ToLower(name)
		role, subrole := publicRoles(h.Role, h.Subrole)
		if name == "" || role == "" {
			continue
		}
		if h.Age != nil && *h.Age < 0 {
			h.Age = nil
		}
		row := WorkshopHero{
			English: name, Role: role, Subrole: subrole, Age: h.Age, Stadium: h.Stadium,
			Birthday: publicDate("01-02", h.Birthday), Release: publicDate(time.DateOnly, h.Release),
		}
		if i, found := seen[key]; found {
			// Compare values (including optional fields), ignoring only the
			// spelling case. A later copy cannot revive a disputed record.
			row.English = heroes[i].English
			if !reflect.DeepEqual(heroes[i], row) {
				heroes[i] = WorkshopHero{}
			}
			continue
		}
		seen[key] = len(heroes)
		heroes = append(heroes, row)
	}
	heroes = slices.DeleteFunc(heroes, func(h WorkshopHero) bool { return h.English == "" })
	if len(heroes) == 0 {
		return nil, errPublicData
	}
	return heroes, nil
}
