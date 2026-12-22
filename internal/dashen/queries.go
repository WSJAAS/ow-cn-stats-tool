package dashen

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func (c *Client) Profile(ctx context.Context, id, name string, refresh bool) (Profile, error) {
	return c.ProfileForSeason(ctx, id, name, "", refresh)
}

func (c *Client) ProfileForSeason(ctx context.Context, id, name, season string, refresh bool) (Profile, error) {
	var empty Profile
	if !ValidSeason(season) {
		return empty, ErrFormat
	}
	var search object
	if c.token(id) == "" {
		if !strings.Contains(name, "#") {
			return empty, ErrPlayer
		}
		var err error
		search, err = asObject(c.request(ctx, "searchBnetAccount", nil, object{"roleId": c.cred.Role, "token": c.cred.Token, "dts": dts, "server": "1", "name": name}, refresh))
		if err == ErrEmpty {
			return empty, ErrSearch
		}
		if err != nil {
			return empty, err
		}
		if p := search.player(); p.ID == "" || id != "" && p.ID != id {
			return empty, ErrPlayer
		} else {
			id = p.ID
		}
		c.remember(search)
	}
	card, err := asObject(c.customer(ctx, id, "queryCard", "", url.Values{}, refresh))
	if err != nil {
		return empty, err
	}
	if p := card.player(); p.ID != "" && p.ID != id {
		return empty, ErrPlayer
	}
	c.remember(card)
	return c.withSummary(ctx, card, id, name, season, refresh)
}

func (c *Client) HasPlayer(id string) bool { return c.token(id) != "" }

// Self asks the account endpoint for the selected role's own identity.
// This endpoint supplies its own customer token even when search is empty.
func (c *Client) Self(ctx context.Context, refresh bool) (Profile, error) {
	return c.SelfForSeason(ctx, "", refresh)
}

func (c *Client) SelfForSeason(ctx context.Context, season string, refresh bool) (Profile, error) {
	if !ValidSeason(season) {
		return Profile{}, ErrFormat
	}
	q := url.Values{"roleId": {c.cred.Role}, "token": {c.cred.Token}, "dts": {dts}, "server": {"1"}}
	card, err := asObject(c.request(ctx, "queryCard", q, nil, refresh))
	if err != nil {
		return Profile{}, err
	}
	p := card.player()
	if p.ID == "" || card.str("customerToken") == "" {
		return Profile{}, ErrFormat
	}
	c.remember(card)
	return c.withSummary(ctx, card, p.ID, c.cred.Name, season, refresh)
}

func (c *Client) withSummary(ctx context.Context, card object, id, name, season string, refresh bool) (Profile, error) {
	count, err := asObject(c.customer(ctx, id, "queryCountInfo", season, url.Values{"gameMode": {"sport"}}, refresh))
	if err == ErrExpired || err == ErrNetwork || err == ErrBusy || err == ErrActivity {
		return Profile{}, err
	}
	profile := c.catalog.summary(card, count)
	profile.Season = season
	profile.Player.ID = id
	if profile.Player.Name == "" {
		profile.Player.Name = name
	}
	if profile.Player.Name == "" {
		return Profile{}, ErrPlayer
	}
	// A known player need not have played in the selected season.
	if err != nil && (season == "" || err != ErrEmpty) {
		profile.Warning = err.Error()
	}
	return profile, nil
}

func (c *Client) Matches(ctx context.Context, id, mode string, page int, refresh bool) ([]Match, error) {
	return c.MatchesForSeason(ctx, id, mode, "", page, refresh)
}

func (c *Client) MatchesForSeason(ctx context.Context, id, mode, season string, page int, refresh bool) ([]Match, error) {
	if !ValidSeason(season) || (mode != "sport" && mode != "leisure") || page < 1 || page > 1000 {
		return nil, ErrFormat
	}
	raw, err := c.customer(ctx, id, "queryMatchList", season, url.Values{"gameMode": {mode}, "page": {strconv.Itoa(page)}}, refresh)
	if season != "" && err == ErrEmpty {
		return []Match{}, nil
	}
	if err != nil {
		return nil, err
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, ErrFormat
	}
	rows := make([]Match, 0, len(items))
	for _, v := range items {
		if o, ok := v.(map[string]any); ok && belongsToMode(object(o).str("gameMode"), mode) {
			match := c.catalog.match(o)
			match.Season = season
			rows = append(rows, match)
		}
	}
	return rows, nil
}

// Some responses omit the row label. Trust the requested list in that case,
// but never include a positively identified match from a different queue.
func belongsToMode(label, requested string) bool {
	key := strings.ToLower(label)
	switch {
	case strings.HasSuffix(key, "fight"):
		return false
	case strings.HasPrefix(key, "sport"):
		return requested == "sport"
	case strings.HasPrefix(key, "quick"), strings.HasPrefix(key, "leisure"):
		return requested == "leisure"
	}
	return true
}

func (c *Client) matchInfo(ctx context.Context, id, matchID, season string, refresh bool) (object, error) {
	if !ValidSeason(season) || matchID == "" || len(matchID) > 128 {
		return nil, ErrFormat
	}
	return asObject(c.customer(ctx, id, "queryMatchInfo", season, url.Values{"matchId": {matchID}}, refresh))
}

type RowStats struct {
	FinalHit   string   `json:"finalHit"`
	PartyNames []string `json:"partyNames"`
}

// A list read shares the match cache without adding the roster to the player index.
func (c *Client) MatchRow(ctx context.Context, id, matchID string, refresh bool) (RowStats, error) {
	return c.MatchRowForSeason(ctx, id, matchID, "", refresh)
}

func (c *Client) MatchRowForSeason(ctx context.Context, id, matchID, season string, refresh bool) (RowStats, error) {
	data, err := c.matchInfo(ctx, id, matchID, season, refresh)
	if err != nil {
		return RowStats{}, err
	}
	for _, key := range []string{"teammateList", "enemyList"} {
		team := c.participants(data.items(key), false)
		for _, player := range team {
			if player.ID != id {
				continue
			}
			stats := RowStats{FinalHit: player.FinalHit}
			for _, mate := range team {
				if mate.Name != "" && slices.Contains(player.PartyWith, mate.ID) {
					stats.PartyNames = append(stats.PartyNames, mate.Name)
				}
			}
			return stats, nil
		}
	}
	return RowStats{}, nil
}

func (c *Client) Detail(ctx context.Context, id, matchID string, refresh bool) (Detail, error) {
	return c.DetailForSeason(ctx, id, matchID, "", refresh)
}

func (c *Client) DetailForSeason(ctx context.Context, id, matchID, season string, refresh bool) (Detail, error) {
	data, e := c.matchInfo(ctx, id, matchID, season, refresh)
	if e != nil {
		return Detail{}, e
	}
	bans := func(key string) []string {
		names := []string{}
		for _, v := range data.array(key) {
			if name := c.catalog.Name(str(v)); name != "" {
				names = append(names, name)
			}
		}
		return names
	}
	d := Detail{
		Match:     c.catalog.match(data),
		Team:      c.participants(data.items("teammateList"), true),
		Enemy:     c.participants(data.items("enemyList"), true),
		Bans:      bans("teamBanHeroGuids"),
		EnemyBans: bans("enemyBanHeroGuids"),
	}
	d.ID = matchID
	d.Season = season
	if len(d.Team)+len(d.Enemy) == 0 {
		return Detail{}, ErrEmpty
	}
	numberParties(d.Team, d.Enemy)
	return d, nil
}

// Keep only direct pairs on the same side. Either participant can supply the link.
func (c *Client) participants(rows []object, remember bool) []Participant {
	team := make([]Participant, len(rows))
	byID := make(map[string]int, len(rows))
	for i, row := range rows {
		if remember {
			c.remember(row)
		}
		team[i] = Participant{Player: row.player(), Stats: c.catalog.stats(row)}
		if id := team[i].ID; id != "" && id != "0" {
			if _, duplicate := byID[id]; duplicate {
				byID[id] = -1 // A link to this ID would be ambiguous.
			} else {
				byID[id] = i
			}
		}
	}
	for i, row := range rows {
		id := team[i].ID
		if index, ok := byID[id]; !ok || index != i {
			continue
		}
		for _, raw := range row.array("friendBnetIds") {
			other := str(raw)
			j, ok := byID[other]
			if !ok || j < 0 || other == id || slices.Contains(team[i].PartyWith, other) {
				continue
			}
			team[i].PartyWith = append(team[i].PartyWith, other)
			team[j].PartyWith = append(team[j].PartyWith, id)
		}
	}
	return team
}

// Each match has one sequence of display labels. Traverse each side separately
// in its original order, before a view sorts any rows. PartyWith only contains
// the direct, symmetric pairs above and is never extended by this traversal.
func numberParties(sides ...[]Participant) {
	next := 0
	for _, team := range sides {
		members := make(map[string]*Participant, len(team))
		for i := range team {
			if len(team[i].PartyWith) > 0 {
				members[team[i].ID] = &team[i]
			}
		}
		for i := range team {
			seed := &team[i]
			if seed.PartyGroup != 0 || len(seed.PartyWith) == 0 {
				continue
			}
			next++
			seed.PartyGroup = next
			group := []*Participant{seed}
			for j := 0; j < len(group); j++ {
				for _, id := range group[j].PartyWith {
					mate := members[id]
					if mate != nil && mate.PartyGroup == 0 {
						mate.PartyGroup = next
						group = append(group, mate)
					}
				}
			}
			// A shared link is useful for coloring but doesn't prove that
			// every pair was reported. Flag the whole group when incomplete.
			partial := slices.ContainsFunc(group, func(p *Participant) bool {
				return len(p.PartyWith) != len(group)-1
			})
			for _, p := range group {
				p.PartyPartial = partial
			}
		}
	}
}
