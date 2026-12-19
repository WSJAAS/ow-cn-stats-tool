package dashen

import "testing"

func TestMatchRoleAndQueue(t *testing.T) {
	c := NewCatalog()
	for field, want := range map[string]string{"tank": "tank", "dps": "dps", "healer": "healer", "Support": "healer", "damage": "dps", "open": "", "other": "", "": ""} {
		match := c.match(object{"roleType": field, "heroName": "天使", "rankInfo": map[string]any{"rankName": "None", "rankSubTier": "2"}})
		if match.RoleType != want || match.Rank != "" {
			t.Errorf("role=%q: %+v", field, match)
		}
	}
	for label, mode := range map[string]string{"SportPreset": "sport", "QuickOpen": "leisure", "LeisureV6": "leisure", "SportFight": "neither", "": "both"} {
		for _, requested := range []string{"sport", "leisure"} {
			if belongsToMode(label, requested) != (mode == "both" || mode == requested) {
				t.Errorf("unexpected %q in %q", label, requested)
			}
		}
	}
}
