// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFindAndMatches(t *testing.T) {
	for name, want := range map[string]string{
		"  D·va ": "dva", "D.Va": "dva", "SOLDIER:76": "soldier-76",
		"士兵：76": "soldier-76", "soldier-76": "soldier-76", "美": "mei",
		"lucio": "lucio", "TORBJÖRN": "torbjorn", "Wrecking Ball": "wrecking-ball",
	} {
		h, ok := Find(name)
		if !ok || h.Key != want || !Matches(h, name) {
			t.Errorf("Find(%q): %+v, %v", name, h, ok)
		}
	}
	for _, name := range []string{"", " :·.- ", "美国", "Soldier", "76", "Wreck", "Ana and Ashe", "Unknown#1234"} {
		if h, ok := Find(name); ok || h != (Hero{}) {
			t.Errorf("partial or unknown name resolved to a hero: %q, %+v", name, h)
		}
	}
	h, _ := Find("soldier-76")
	for _, part := range []string{"", "士兵", "Dier", "76", "r: 7"} {
		if !Matches(h, part) {
			t.Errorf("filter rejected %q", part)
		}
	}
	if Matches(h, "Soldier 760") || Matches(h, "艾什") {
		t.Fatal("filter matched an unrelated hero")
	}
}

func TestSkillAndAliasSearchDoesNotChangeHeroIdentity(t *testing.T) {
	for query, want := range map[string]string{
		"猩猩": "winston", "屏障发射器": "winston", "睡针": "ana", "麻醉镖": "ana",
	} {
		var got []string
		for _, h := range Roster() {
			if Matches(h, query) {
				got = append(got, h.Key)
			}
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("search %q returned %v, want only %s", query, got, want)
		}
		if _, ok := Find(query); ok {
			t.Errorf("search term %q resolved as an exact hero identity", query)
		}
	}
}

func TestWorkshopMatch(t *testing.T) {
	h := Hero{English: "Lúcio"}
	age := 0
	w := WorkshopHero{English: "  LUCIO ", Age: &age, Role: "support"}
	rows := []WorkshopHero{{English: "Lucio Two"}, w, {English: "Luc"}}
	if got, ok := WorkshopMatch(h, rows); !ok || got != w {
		t.Fatalf("unique exact normalized match: %+v, %v", got, ok)
	}
	for _, set := range [][]WorkshopHero{nil, rows[:1], append(rows, WorkshopHero{English: "Lúcio", Role: "tank"})} {
		if got, ok := WorkshopMatch(h, set); ok || got != (WorkshopHero{}) {
			t.Errorf("missing or ambiguous workshop hero resolved: %+v, %v", got, ok)
		}
	}
	for _, name := range []string{"", "  ", " .:·- "} {
		if got, ok := WorkshopMatch(Hero{English: name}, []WorkshopHero{{English: "·-", Role: "tank"}}); ok || got != (WorkshopHero{}) {
			t.Errorf("empty identity %q matched %+v", name, got)
		}
	}
}

func TestPresentDebugKeepsDisplayAndSourceTimes(t *testing.T) {
	seed, ok := Find("D.Va")
	if !ok {
		t.Fatal("missing roster fixture")
	}
	age, stadium := 0, false
	base := time.Date(2026, 10, 8, 16, 5, 10, 0, time.UTC)
	in := Inputs{
		Entity:   Hero{QID: seed.QID, English: "dva", Revision: "123456789", Birthday: "01-02"},
		Workshop: WorkshopHero{English: "D.Va", Age: &age, Stadium: &stadium, Role: "support", Subrole: "medic", Release: "2020-02-03", Birthday: "11-12"},
		Stats:    Stats{Role: "damage", Subrole: "specialist", Abilities: []Skill{{Name: "Fusion Cannons", Description: "傷害 1.80 點"}}},
		EntityAt: base, StatsAt: base.Add(36 * time.Hour), WorkshopAt: base.Add(2 * time.Hour),
	}
	simplify := strings.NewReplacer("傷", "伤", "點", "点").Replace
	plain, hidden := Present(seed, in, "fixture-guid", false, simplify)
	debug, trace := Present(seed, in, "fixture-guid", true, simplify)
	if hidden != nil || !reflect.DeepEqual(plain, debug) {
		t.Fatalf("debug changed display or leaked evidence: %+v / %+v, %+v", plain, debug, hidden)
	}
	if plain.Name != seed.Name || plain.English != seed.English || plain.Birthday != "01-02" || plain.Release != "2020-02-03" ||
		plain.Role != "damage" || plain.Subrole != "specialist" || plain.Age == nil || *plain.Age != 0 || plain.Stadium == nil || *plain.Stadium ||
		!slices.Equal(plain.Abilities, []Skill{{Name: "聚变机炮", Description: "伤害 1.80 点"}}) {
		t.Fatalf("source precedence or zero value: %+v", plain)
	}
	// Each provider has an independent observation time. An absent fetch
	// must not inherit another provider's timestamp or the current time.
	for _, tc := range []struct {
		source, link string
		at           time.Time
		values       []string
	}{
		{"飞天小鱿", "", time.Time{}, []string{"fixture-guid", seed.Name}},
		{"Wikidata", EntityURL(seed.QID), in.EntityAt, []string{seed.QID, seed.Revision, in.Entity.Revision, SnapshotDate}},
		{"Workshop.codes", WorkshopURL, in.WorkshopAt, []string{"D.Va", "11-12", "false"}},
		{"OverFast", StatsURL(seed.Key), in.StatsAt, []string{"damage", "specialist"}},
	} {
		values := tc.values
		if !tc.at.IsZero() {
			values = append(values, tc.at.Local().Format("2006-01-02 15:04:05"))
		}
		if !slices.ContainsFunc(trace, func(e Evidence) bool {
			if e.Source != tc.source || e.Link != tc.link || e.Field == "" {
				return false
			}
			for _, value := range values {
				if !strings.Contains(e.Method, value) {
					return false
				}
			}
			return true
		}) {
			t.Errorf("missing %s evidence %v in %+v", tc.source, values, trace)
		}
	}
	_, offline := Present(seed, Inputs{}, "", true, nil)
	for _, source := range []string{"Wikidata", "Workshop.codes", "OverFast"} {
		if !slices.ContainsFunc(offline, func(e Evidence) bool { return e.Source == source && strings.Contains(e.Method, "未取得") }) {
			t.Errorf("no missing timestamp marker for %s: %+v", source, offline)
		}
	}
}

func TestPresentIdentityAndFallback(t *testing.T) {
	seed := Hero{Key: "lucio", English: "Lúcio", Name: "卢西奥", Role: "support", QID: "Q42", Birthday: "01-02"}
	w := WorkshopHero{English: "Lucio", Role: "tank", Subrole: "tank-type", Release: "2020-03-04", Birthday: "03-04"}
	for _, ent := range []Hero{
		{QID: "Q43", English: "Lucio", Revision: "998765432", Birthday: "05-06"},
		{QID: "Q42", English: "Ana", Revision: "998765432", Birthday: "05-06"},
		{QID: "Q42", English: "Lúcio", Birthday: "05-06"},
	} {
		p, trace := Present(seed, Inputs{Entity: ent, Workshop: w}, "", true, nil)
		if p.Birthday != seed.Birthday || p.Role != w.Role || p.Subrole != w.Subrole || p.Release != w.Release {
			t.Errorf("invalid entity or incorrect workshop priority: %+v", p)
		}
		for _, e := range trace {
			if e.Source == "Wikidata" && (strings.Contains(e.Method, "998765432") || strings.Contains(e.Method, ent.Birthday)) {
				t.Fatalf("rejected entity in debug evidence: %+v", e)
			}
		}
	}
	// A successful revision that removed a birthday supersedes the old
	// snapshot. A matching Workshop date can still fill that gap.
	revised := Hero{QID: seed.QID, English: "Lucio", Revision: "42"}
	if p, _ := Present(seed, Inputs{Entity: revised}, "", false, nil); p.Birthday != "" {
		t.Error("removed birthday revived from snapshot", p)
	}
	if p, _ := Present(seed, Inputs{Entity: revised, Workshop: w}, "", false, nil); p.Birthday != w.Birthday {
		t.Error("updated entity prevented workshop fallback", p)
	}
	seed.Birthday = ""
	p, _ := Present(seed, Inputs{Workshop: w}, "", false, nil)
	if p.Birthday != w.Birthday {
		t.Fatal("missing workshop birthday fallback", p)
	}
	w.English = "Lucio Two"
	p, _ = Present(seed, Inputs{Workshop: w}, "", false, nil)
	if p.Birthday != "" || p.Release != "" || p.Subrole != "" || p.Role != seed.Role || p.Stadium != nil || p.Age != nil {
		t.Fatal("partial identity leaked workshop data", p)
	}
}

func TestPresentHealth(t *testing.T) {
	zero, hp, shield, total, wrong := 0, 150, 25, 175, 225
	for _, tc := range []struct {
		label  string
		stats  Stats
		want   *int
		reason string
	}{
		{"missing", Stats{}, nil, "缺失"},
		{"zero", Stats{Health: &zero, Armor: &zero, Shields: &zero}, &zero, "本地相加"},
		{"partial", Stats{Health: &hp, Armor: &zero}, nil, "缺失"},
		{"reported total", Stats{Total: &total, Armor: &zero}, &total, "缺失"},
		{"calculated", Stats{Health: &hp, Armor: &zero, Shields: &shield}, &total, "本地相加"},
		{"verified", Stats{Health: &hp, Armor: &zero, Shields: &shield, Total: &total}, &total, "一致"},
		{"conflict", Stats{Health: &hp, Armor: &zero, Shields: &shield, Total: &wrong}, nil, "冲突"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			p, trace := Present(Hero{Key: "ana"}, Inputs{Stats: tc.stats}, "", true, nil)
			if !reflect.DeepEqual(p.Total, tc.want) || !reflect.DeepEqual(p.Health, tc.stats.Health) ||
				!reflect.DeepEqual(p.Armor, tc.stats.Armor) || !reflect.DeepEqual(p.Shields, tc.stats.Shields) {
				t.Errorf("wrong health projection: %+v", p)
			}
			if !slices.ContainsFunc(trace, func(e Evidence) bool { return e.Source == "OverFast" && strings.Contains(e.Method, tc.reason) }) {
				t.Errorf("missing explanation %q in %+v", tc.reason, trace)
			}
		})
	}
}

func TestPresentSkillDeduplication(t *testing.T) {
	simplify := strings.NewReplacer("機", "机", "傷", "伤").Replace
	distinct := []Skill{{"聚变机炮", "伤害 1.8"}, {"聚变机炮", "伤害 2.0"}}
	raw := []Skill{{"Fusion Cannons", "傷害 1.8"}, {"聚变機炮", "伤害 1.8"}, distinct[1], {"", "缺失名称"}}
	before := slices.Clone(raw)
	no := false
	in := Inputs{Stats: Stats{Abilities: raw, Minor: raw, Major: raw, Powers: raw}, Workshop: WorkshopHero{English: "D.Va", Stadium: &no}}
	p, trace := Present(Hero{Key: "dva", English: "D.Va"}, in, "", true, simplify)
	for _, got := range [][]Skill{p.Abilities, p.Minor, p.Major, p.Powers} {
		if !slices.Equal(got, distinct) {
			t.Fatalf("incorrect simplification, order or deduplication: %+v", got)
		}
	}
	if !slices.Equal(raw, before) || no || p.Stadium == nil || !*p.Stadium {
		t.Fatal("mutated source or failed to reconcile the stadium flag", p)
	}
	if !slices.ContainsFunc(trace, func(e Evidence) bool { return e.Source == "OverFast" && strings.Count(e.Method, "4 → 2") == 4 }) {
		t.Errorf("missing per-group counts in %+v", trace)
	}
}
