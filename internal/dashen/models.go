package dashen

import (
	"cmp"
	"encoding/json"
	"ow-cn-stats-tool/internal/store"
	"slices"
	"strconv"
	"strings"
)

// UseNumber preserves identifiers larger than 2^53. Missing values stay blank.
type object map[string]any

func str(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	}
	return ""
}
func (m object) str(keys ...string) string {
	for _, k := range keys {
		if s := str(m[k]); s != "" {
			return s
		}
	}
	return ""
}
func (m object) obj(k string) object  { v, _ := m[k].(map[string]any); return v }
func (m object) array(k string) []any { v, _ := m[k].([]any); return v }
func (m object) items(k string) []object {
	var out []object
	for _, v := range m.array(k) {
		if o, ok := v.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}
func (m object) player() store.Player {
	return store.Player{ID: m.str("bnetId", "bnetID"), Name: m.str("name", "battleTag", "bnetName")}
}

type Role struct {
	Key     string `json:"key"`
	Current string `json:"current"`
	Peak    string `json:"peak"`
	Games   string `json:"games"`
	Win     string `json:"win"`
	KDA     string `json:"kda"`
}
type Hero struct {
	Name  string `json:"name"`
	Games string `json:"games"`
	Win   string `json:"win"`
}
type Profile struct {
	Player  store.Player `json:"player"`
	Season  string       `json:"season,omitempty"`
	Icon    string       `json:"icon"`
	Title   string       `json:"title"`
	Level   string       `json:"level"`
	Hours   string       `json:"hours"`
	Games   string       `json:"games"`
	Win     string       `json:"win"`
	Roles   []Role       `json:"roles"`
	Heroes  []Hero       `json:"heroes"`
	Warning string       `json:"warning,omitempty"`
}
type Stats struct {
	Hero     string `json:"hero"`
	Rank     string `json:"rank"`
	Kill     string `json:"kill"`
	FinalHit string `json:"finalHit"`
	Assist   string `json:"assist"`
	Death    string `json:"death"`
	Damage   string `json:"damage"`
	Heal     string `json:"heal"`
	Resist   string `json:"resist"`
	Taken    string `json:"taken"`
	Received string `json:"received"`
}
type Match struct {
	Season   string `json:"season,omitempty"`
	RoleType string `json:"roleType,omitempty"`
	ID       string `json:"id"`
	Map      string `json:"map"`
	Result   string `json:"result"`
	Home     string `json:"home"`
	Away     string `json:"away"`
	Begin    string `json:"begin"`
	Duration string `json:"duration"`
	Stats
}
type Participant struct {
	store.Player
	Stats
	IsMe         bool     `json:"isMe,omitempty"`
	PartyWith    []string `json:"partyWith,omitempty"`
	PartyGroup   int      `json:"partyGroup,omitempty"`
	PartyPartial bool     `json:"partyPartial,omitempty"`
}
type Detail struct {
	Match
	Team      []Participant `json:"team"`
	Enemy     []Participant `json:"enemy"`
	Bans      []string      `json:"bans"`
	EnemyBans []string      `json:"enemyBans"`
}

var ranks = map[string]string{"bronze": "青铜", "silver": "白银", "gold": "黄金", "platinum": "白金", "emerald": "翡翠", "diamond": "钻石", "master": "大师", "grandmaster": "宗师", "champion": "英杰", "unranked": "未定级"}

// Use the selected role in the report. Hero names are not a reliable
// substitute in open queue, after a swap, or when the dictionary is stale.
func roleKey(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "tank":
		return "tank"
	case "dps", "damage", "offense":
		return "dps"
	case "healer", "support":
		return "healer"
	}
	return ""
}

func rank(o object) string {
	key := o.str("rankName", "rank_name")
	if strings.EqualFold(key, "none") || strings.EqualFold(key, "null") {
		return ""
	}
	r := ranks[strings.ToLower(key)]
	if r == "" {
		r = key
	}
	if v := o.str("rankSubTier", "rank_sub_tier"); r != "" && r != "未定级" && v != "" && v != "0" {
		r += " " + v
	}
	return r
}
func (c *Catalog) named(o object, key string) string {
	if s := o.str(key + "Name"); s != "" {
		return s
	}
	return c.Name(o.str(key+"Guid", key+"Id"))
}
func (c *Catalog) summary(card, count object) Profile {
	p := Profile{Player: card.player(), Title: card.str("title"), Icon: card.str("icon"), Level: card.str("level"), Hours: card.str("gameTime"), Roles: []Role{}, Heroes: []Hero{}}
	overall := count.obj("presetsSummaryData")
	p.Games = overall.str("matchSum")
	p.Win = overall.str("winRate")
	for _, v := range count.items("guideCountData") {
		p.Roles = append(p.Roles, Role{roleKey(v.str("roleType")), rank(v.obj("lastRankInfo")), rank(v.obj("maxRankInfo")), v.str("matchSum"), v.str("winRate"), v.str("kda")})
	}
	for _, v := range count.items("presetsHeroUseSummaryList") {
		if v.str("matchSum") == "0" {
			continue
		}
		p.Heroes = append(p.Heroes, Hero{c.named(v, "hero"), v.str("matchSum"), v.str("winRate")})
	}
	if len(p.Heroes) == 0 {
		for _, v := range count.array("frequentHeroIds") {
			p.Heroes = append(p.Heroes, Hero{Name: c.Name(str(v))})
		}
	}
	slices.SortStableFunc(p.Heroes, func(a, b Hero) int {
		ai, _ := strconv.Atoi(a.Games)
		bi, _ := strconv.Atoi(b.Games)
		return cmp.Compare(bi, ai)
	})
	p.Heroes = p.Heroes[:min(len(p.Heroes), 5)]
	return p
}
func (c *Catalog) stats(v object) Stats {
	return Stats{
		Hero: c.named(v, "hero"), Rank: rank(v.obj("rankInfo")),
		Kill: v.str("kill"), Assist: v.str("assist"), Death: v.str("death"), FinalHit: v.str("finalHit"),
		Damage: v.str("heroDamage", "damage"), Heal: v.str("cure", "healing"), Resist: v.str("resistDamage"),
		Taken: v.str("damageTaken"), Received: v.str("healingTaken"),
	}
}
func (c *Catalog) match(v object) Match {
	result := map[string]string{"-1": "负", "1": "胜", "0": "平"}[v.str("matchRet")]
	return Match{
		RoleType: roleKey(v.str("roleType")), ID: v.str("matchId"), Map: c.named(v, "map"), Result: result,
		Home: v.str("teamScore"), Away: v.str("opponentScore"), Begin: v.str("beginTs", "startTime"),
		Duration: v.str("gameTimeSec"), Stats: c.stats(v),
	}
}
