// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/patchnotes"
)

func TestSkillHistoryKeepsDatesModesAndUnits(t *testing.T) {
	h, _ := Find("温斯顿")
	got := h.AbilityChanges("屏障发射器")
	want := []Adjustment{
		{"2026-12-09", "5v5", "冷却时间", "10", "11", "秒"},
		{"2026-12-09", "5v5", "屏障生命值", "650", "625", "点"},
	}
	if len(got) < 2 || !slices.Equal(got[:2], want) || got[0].Delta() != "+1秒" || got[1].Delta() != "−25点" {
		t.Fatalf("wrong barrier values: %+v", got)
	}
	if len(h.AbilityChanges("屏障")) != 0 || len(h.AbilityChanges("屏障阵列")) != 0 {
		t.Fatal("partial or unrelated name matched a dated stat")
	}
	for _, tc := range []struct{ before, after, unit, delta string }{
		{"40", "30", "%", "−10个百分点"}, {"0.5", "0.65", "秒", "+0.15秒"},
		{"90/70/50/30", "80/60/40/20", "点", ""}, {"有", "移除", "", ""},
	} {
		a := Adjustment{Before: tc.before, After: tc.after, Unit: tc.unit}
		if got := a.Delta(); got != tc.delta {
			t.Errorf("delta of %+v = %q", a, got)
		}
	}
}

func TestSkillEffectsAndSupplementalPassives(t *testing.T) {
	for _, tc := range []struct{ hero, term, name string }{
		{"飞天猫", "喷气背包", "喷气背包"}, {"雾子", "攀", "攀"},
		{"探奇", "临时护盾", "探险家的决心"}, {"探奇", "猛钻", "猛钻"},
		{"斩仇", "越战越勇", "越战越勇"}, {"堡垒", "抗击装甲", "抗击装甲"},
		{"安娜", "禁疗", "生物手雷"}, {"天使", "快速治疗", "快速治疗"},
		{"源氏", "龙刃", "斩"}, {"温斯顿", "Barrier Projector", "屏障发射器"},
		{"温斯顿", "Winston Barrier Projector", "屏障发射器"},
		{"安娜", "安娜 睡针", "麻醉镖"}, {"路霸", "路霸 击退", "废品压缩器"},
		{"士兵：76", "士兵76 螺旋飞弹", "螺旋飞弹"},
	} {
		h, _ := Find(tc.hero)
		s, ok := h.MatchAbility(tc.term)
		if !ok || s.Name != tc.name || !Matches(h, tc.term) {
			t.Errorf("%s + %s did not resolve to %s", tc.hero, tc.term, tc.name)
		}
	}
	if h, _ := Find("渣客女王"); Matches(h, "安娜 禁疗") {
		t.Error("a hero-qualified effect matched a different hero")
	}
}

func TestOfflineAbilityCoverage(t *testing.T) {
	total := 0
	for _, h := range Roster() {
		skills := h.Abilities()
		if len(skills) < 3 {
			t.Errorf("%s: missing base kit", h.Name)
			continue
		}
		seen := map[string]bool{}
		for _, s := range skills {
			if s.Name == "" || seen[s.Name] || s.Description == "" || s.Effects == "" ||
				!slices.Contains([]string{"武器", "主动", "被动", "终极"}, s.Kind) ||
				strings.ContainsAny(s.Description, "<>\r\n") {
				t.Errorf("%s: invalid ability %+v", h.Name, s)
			}
			seen[s.Name] = true
			if match, ok := h.MatchAbility(s.Name); !ok || match.Name != s.Name {
				t.Errorf("%s: cannot look up %s", h.Name, s.Name)
			}
		}
		if !slices.ContainsFunc(skills, func(s Ability) bool { return s.Kind == "终极" }) {
			t.Errorf("%s: no ultimate", h.Name)
		}
		total += len(skills)
		skills[0].Name = ""
		if h.Abilities()[0].Name == "" {
			t.Fatalf("%s: reader modified the shared catalog", h.Name)
		}
	}
	t.Logf("%d heroes, %d abilities", len(Roster()), total)
	if total != AbilityCount() || total != 300 {
		t.Errorf("unreachable or missing skill: reader %d, catalog %d", total, AbilityCount())
	}
}

func TestAdjustmentCoverage(t *testing.T) {
	heroes, skills, records := 0, 0, 0
	for key, book := range abilityHistory {
		h, ok := Find(key)
		if !ok || h.Key != key {
			t.Errorf("unknown hero %s", key)
			continue
		}
		heroes++
		for name, facts := range book {
			if !slices.ContainsFunc(h.Abilities(), func(s Ability) bool { return s.Name == name }) {
				t.Errorf("unknown %s skill %q", key, name)
			}
			skills++
			seen := map[[3]string]bool{}
			for i, a := range facts {
				id := [3]string{a.Date, a.Mode, a.Field}
				_, err := time.Parse(time.DateOnly, a.Date)
				if err != nil || a.Date > AbilityReviewDate || (i > 0 && a.Date > facts[i-1].Date) ||
					!slices.Contains([]string{"5v5", "6v6", "通用"}, a.Mode) || a.Field == "" || seen[id] ||
					a.Before == "" || a.After == "" || a.Before == a.After {
					t.Errorf("%s / %s: unexpected adjustment %+v", key, name, a)
				}
				seen[id] = true
				records++
			}
		}
	}
	t.Logf("%d heroes, %d skills with %d dated adjustments", heroes, skills, records)
	if heroes != 55 || skills != 165 || records != 341 {
		t.Fatal("dated data missing")
	}
}

// Optional comparison against the original national patch pages. Check
// identifiers and number pairs; editors must still check meaning and units.
func TestAbilityNumbersLive(t *testing.T) {
	if os.Getenv("OW_TEST_ABILITY_LIVE") != "1" {
		t.Skip("explicit online verification only")
	}
	number := regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?(?:/[0-9]+(?:\.[0-9]+)?)*`)
	pages := map[string]patchnotes.Page{}
	checked := 0
	for _, h := range Roster() {
		byMonth := map[string][]Change{}
		for _, skill := range h.Abilities() {
			for _, a := range h.AbilityChanges(skill.Name) {
				month := a.Date[:7]
				if _, ok := pages[month]; !ok {
					p, err := patchnotes.Fetch(t.Context(), patchnotes.CN, month, nil)
					if err != nil {
						t.Fatalf("%s: %v", month, err)
					}
					pages[month] = p
				}
				if _, ok := byMonth[month]; !ok {
					byMonth[month] = Changes(h, pages[month])
				}
				found := false
				for _, c := range byMonth[month] {
					if c.Mode != a.Mode || c.Date != a.Date || h.ChangedAbility(c) != skill.Name {
						continue
					}
					if !number.MatchString(a.Before) {
						found = true // the non-numeric wording is reviewed by hand
						break
					}
					vals := number.FindAllString(c.Text, -1)
					for j := 1; j < len(vals); j++ {
						if vals[j-1] == a.Before && vals[j] == a.After {
							found = true
							break
						}
					}
					if found {
						break
					}
				}
				if !found {
					t.Errorf("review %s / %s: %+v", h.Name, skill.Name, a)
				} else {
					checked++
				}
			}
		}
	}
	t.Logf("%d entries matched across %d monthly pages", checked, len(pages))
}
