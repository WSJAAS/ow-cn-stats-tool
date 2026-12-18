package dashen

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

func (c *Client) Profile(ctx context.Context, id, name string, refresh bool) (Profile, error) {
	var empty Profile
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
	card, err := asObject(c.customer(ctx, id, "queryCard", url.Values{}, refresh))
	if err != nil {
		return empty, err
	}
	if p := card.player(); p.ID != "" && p.ID != id {
		return empty, ErrPlayer
	}
	c.remember(card)
	return c.withSummary(ctx, card, id, name, refresh)
}

func (c *Client) HasPlayer(id string) bool { return c.token(id) != "" }

// Self asks the account endpoint for the selected role's own identity.
// This endpoint supplies its own customer token even when search is empty.
func (c *Client) Self(ctx context.Context, refresh bool) (Profile, error) {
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
	return c.withSummary(ctx, card, p.ID, c.cred.Name, refresh)
}

func (c *Client) withSummary(ctx context.Context, card object, id, name string, refresh bool) (Profile, error) {
	count, err := asObject(c.customer(ctx, id, "queryCountInfo", url.Values{"gameMode": {"sport"}}, refresh))
	if err == ErrExpired || err == ErrNetwork || err == ErrBusy {
		return Profile{}, err
	}
	profile := c.catalog.summary(card, count)
	profile.Player.ID = id
	if profile.Player.Name == "" {
		profile.Player.Name = name
	}
	if profile.Player.Name == "" {
		return Profile{}, ErrPlayer
	}
	if err != nil {
		profile.Warning = err.Error()
	}
	return profile, nil
}
func (c *Client) Matches(ctx context.Context, id, mode string, page int, refresh bool) ([]Match, error) {
	if (mode != "sport" && mode != "leisure") || page < 1 || page > 1000 {
		return nil, ErrFormat
	}
	raw, err := c.customer(ctx, id, "queryMatchList", url.Values{"gameMode": {mode}, "page": {strconv.Itoa(page)}}, refresh)
	if err != nil {
		return nil, err
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, ErrFormat
	}
	rows := make([]Match, 0, len(items))
	for _, v := range items {
		if o, ok := v.(map[string]any); ok {
			rows = append(rows, c.catalog.match(o))
		}
	}
	return rows, nil
}
func (c *Client) Detail(ctx context.Context, id, matchID string, refresh bool) (Detail, error) {
	if matchID == "" || len(matchID) > 128 {
		return Detail{}, ErrFormat
	}
	data, e := asObject(c.customer(ctx, id, "queryMatchInfo", url.Values{"matchId": {matchID}}, refresh))
	if e != nil {
		return Detail{}, e
	}
	team := func(key string) []Participant {
		out := []Participant{}
		for _, v := range data.items(key) {
			c.remember(v)
			out = append(out, Participant{v.player(), c.catalog.stats(v)})
		}
		return out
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
	d := Detail{c.catalog.match(data), team("teammateList"), team("enemyList"), bans("teamBanHeroGuids"), bans("enemyBanHeroGuids")}
	d.ID = matchID
	if len(d.Team)+len(d.Enemy) == 0 {
		return Detail{}, ErrEmpty
	}
	return d, nil
}
