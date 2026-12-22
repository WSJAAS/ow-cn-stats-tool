// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

const PortraitIndexURL = "https://s.166.net/config/ds_ow/ow_hero_config.json"

type Portrait struct{ GUID, Small, Icon string }

var (
	portraitGUID = regexp.MustCompile(`^2071[0-9]{14}$`)
	portraitURL  = regexp.MustCompile(`^https://(img\.166\.net/gameyw-misc/opd/squash/[0-9]{8}/[a-zA-Z0-9_-]+\.png|d15f34w2p8l1cc\.cloudfront\.net/overwatch/[a-f0-9]{64}\.png)$`)
)

func AllowedPortrait(raw string) bool { return portraitURL.MatchString(raw) }

// FetchPortraits reads the public index only. A bad field cannot supply a
// fallback URL, and numeric JSON values must never be rounded into a GUID.
func FetchPortraits(ctx context.Context, tr http.RoundTripper) (map[string]Portrait, error) {
	var rows []struct {
		Name, Icon   any
		HeroGUID     any `json:"heroGuid"`
		SmallIconURL any `json:"smallIconUrl"`
	}
	if err := publicJSON(ctx, PortraitIndexURL, tr, &rows); err != nil {
		return nil, err
	}
	text := func(value any) string {
		s, _ := value.(string)
		return strings.TrimSpace(s)
	}
	url := func(value any) string {
		if raw := text(value); AllowedPortrait(raw) {
			return raw
		}
		return ""
	}
	byKey := make(map[string]Portrait)
	owners := make(map[string]string)
	for _, row := range rows {
		h, ok := Find(text(row.Name))
		guid := text(row.HeroGUID)
		if !ok || !portraitGUID.MatchString(guid) {
			continue
		}
		p := Portrait{GUID: guid, Small: url(row.SmallIconURL), Icon: url(row.Icon)}
		if p.Small == "" && p.Icon == "" {
			continue
		}
		// Reject conflicts in either direction. Keep tombstones until the
		// last row so a repeated entry cannot revive an ambiguous mapping.
		if other, found := owners[guid]; found && other != h.Key {
			byKey[other], byKey[h.Key] = Portrait{}, Portrait{}
			continue
		}
		owners[guid] = h.Key
		if old, found := byKey[h.Key]; found && old != p {
			byKey[h.Key] = Portrait{}
			continue
		}
		byKey[h.Key] = p
	}
	for key, p := range byKey {
		if p.GUID == "" {
			delete(byKey, key)
		}
	}
	if len(byKey) == 0 {
		return nil, errPublicData
	}
	return byKey, nil
}
