// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"slices"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/patchnotes"
)

func TestAbilityLinksAndLineModes(t *testing.T) {
	h, _ := Find("温斯顿")
	page := patchnotes.Page{Notes: []patchnotes.Note{{
		Date: "2026-09-09", Sections: []patchnotes.Section{{
			Mode: "通用", Title: "温斯顿", Lines: []patchnotes.Line{
				{Kind: "ability", Text: "屏障发射器"},
				{Kind: "bullet", Text: "冷却时间从12秒缩短至10秒。（5v5）"},
				{Kind: "bullet", Text: "（6v6）生命值降低25点。"},
				{Kind: "bullet", Text: "持续时间缩短1秒。"},
				{Kind: "ability", Text: "特斯拉炮——辅助攻击模式"},
				{Kind: "bullet", Text: "伤害降低10点。"},
				{Kind: "ability", Text: "电能快充——次级威能"},
				{Kind: "bullet", Text: "特斯拉炮的移动速度加成降低3%。"},
				{Kind: "bullet", Text: "（5v5）与（6v6）均移除这项加成。"},
			},
		}},
	}}}
	got := Changes(h, page)
	if len(got) != 6 || got[0].Mode != "5v5" || got[1].Mode != "6v6" || got[2].Mode != "通用" || got[5].Mode != "通用" {
		t.Fatalf("inline scope leaked or ignored: %+v", got)
	}
	for i, name := range []string{"屏障发射器", "屏障发射器", "屏障发射器", "特斯拉炮", ""} {
		if gotName := h.ChangedAbility(got[i]); gotName != name {
			t.Errorf("%s linked to %q, want %q", got[i].Text, gotName, name)
		}
	}
}

func TestSkillLinksDoNotInferSharedEffects(t *testing.T) {
	g, _ := Find("源氏")
	for _, c := range []Change{
		{Text: "修复了源氏在阴影中的显示。"},
		{Text: "“闪”和“影”的动画已经修正。"},
		{Text: "主要威能会提升“斩”的伤害。"},
		{Ability: "其他技能", Text: "对“影”的影响发生变化。"},
	} {
		if got := g.ChangedAbility(c); got != "" {
			t.Errorf("unrelated change linked to %s: %+v", got, c)
		}
	}
	if got := g.ChangedAbility(Change{Text: "修复了源氏使用“影”时的碰撞。"}); got != "影" {
		t.Errorf("quoted skill did not resolve: %q", got)
	}
}

func TestChangesFromPatchMarkup(t *testing.T) {
	notes, err := patchnotes.Parse(strings.NewReader(`
	<div class="PatchNotes-patch"><h3>离线测试 2026年12月18日</h3>
	<h4>6v6 英雄更新</h4><h4>重装</h4>
	<div class="PatchNotesHeroUpdate-name">D.Va</div>
	<p>机甲基础生命值从350降低至325。</p>
	<div class="PatchNotesHeroUpdate-dev">设计师观点：希望艾什的胜率提高。</div>
	<div class="PatchNotesAbilityUpdate-name">聚变机炮</div>
	<ul><li>每颗弹丸伤害从2降低至1.8。</li><li>每颗弹丸伤害从2降低至1.8。</li></ul>
	<div class="PatchNotesHeroUpdate-name">金驭</div>
	<ul><li>护盾值从325提高至350。</li></ul>
	<h4>错误修复</h4><p>修复了D.Va在测试地图上的碰撞问题。</p>
	<p>修复了其他问题。</p></div>
	`))
	if err != nil {
		t.Fatal(err)
	}
	page := patchnotes.Page{Notes: notes}
	got := Changes(Hero{Key: "dva"}, page)
	want := []Change{
		{"2026-12-18", "6v6", "", "机甲基础生命值从350降低至325。", 0, 1, 1},
		{"2026-12-18", "6v6", "聚变机炮", "每颗弹丸伤害从2降低至1.8。", 0, 1, 4},
		{"2026-12-18", "通用", "", "修复了D.Va在测试地图上的碰撞问题。", 0, 2, 0},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := Changes(Hero{Key: "ashe"}, page); len(got) != 0 {
		t.Fatal("developer note leaked", got)
	}
}

func TestChangesHeroScope(t *testing.T) {
	page := patchnotes.Page{Notes: []patchnotes.Note{{Date: "2026-12-20", Sections: []patchnotes.Section{
		{Title: "“艾什”", Mode: "5v5", Lines: []patchnotes.Line{
			{Kind: "ability", Text: "延时雷管"},
			{Kind: "bullet", Text: "持续时间由5秒缩短到4秒。"},
			{Kind: "text", Text: "开发者评论：降低了伤害。"},
			{Kind: "ability", Text: "卡西迪"},
			{Kind: "bullet", Text: "修复了对艾什造成双重伤害的问题。"},
			{Kind: "ability", Text: "艾什：短筒猎枪"},
			{Kind: "bullet", Text: "伤害 +12.5%。"},
			{Kind: "ability", Text: "地图"},
			{Kind: "bullet", Text: "修复了出生点的地形问题。"},
		}},
		{Title: "Bug Fixes", Mode: "通用", Lines: []patchnotes.Line{
			{Kind: "bullet", Text: "Fixed an issue with Cassidy interacting with Ashe."},
			{Kind: "bullet", Text: "Fixed an issue with ashes on the ground."},
			{Kind: "bullet", Text: "ASHE’s damage increased from 8 to 9."},
			{Kind: "text", Text: "本次更新包含艾什在内的多位英雄。"},
			{Kind: "text", Text: "新增艾什皮肤。"},
		}},
	}}}}
	got := Changes(Hero{Name: "艾什"}, page)
	if len(got) != 3 || got[0].Ability != "延时雷管" || got[1].Ability != "短筒猎枪" || got[2].Ability != "" || got[2].LineIndex != 2 {
		t.Fatalf("lost ability context or included someone else's update: %+v", got)
	}
	if got := Changes(Hero{English: "Cassidy"}, page); len(got) != 2 || got[0].Ability != "" {
		t.Fatal(got)
	}
}

func TestChangesRosterHeadings(t *testing.T) {
	names := rosterNames()
	for _, h := range Roster() {
		for _, label := range []string{h.Name, h.English} {
			if id, skill := names.heading(label); id != h.Key || skill != "" {
				t.Errorf("%q heading resolved to %q, %q instead of %q", label, id, skill, h.Key)
			}
		}
	}
}

func TestChangesNameBoundaries(t *testing.T) {
	for _, tc := range []struct{ key, yes, no string }{
		{"mei", "修复了美的冰墙碰撞问题。", "修复了美国地图中的问题。"},
		{"mei", "修复了一个导致美使用冰墙失败的问题。", "调整了完美的动画。"},
		{"mei", "“美”现在可以移动。", "完美的表现可获得额外 2 点。"},
		{"mei", "美的生命值增加25点。", "北美的延迟降低了5%。"},
		{"ana", "Ana’s healing increased by 5%.", "Banana healing increased by 5%."},
		{"soldier-76", "Soldier:76 ammo increased by 3.", "Soldier 760 ammo increased by 3."},
		{"soldier-76", "士兵：76的弹药提高至35发。", "士兵的弹药提高至35发。"},
		{"soldier-76", "士兵: 76的弹药提高至35发。", "士兵：760的弹药提高至35发。"},
		{"lucio", "LUCIO's speed bonus increased.", "Lucious's speed bonus increased."},
		{"torbjorn", "Torbjörn’s cooldown reduced by 1s.", "Torbjörnson’s cooldown reduced by 1s."},
		{"dva", "修复了d．Va的自毁问题。", "修复了xD.Va的自毁问题。"},
		{"wrecking-ball", "Wrecking-Ball now has 150 armor.", "Wrecking balloons now have 150 armor."},
	} {
		t.Run(tc.key, func(t *testing.T) {
			lines := []patchnotes.Line{{Kind: "bullet", Text: tc.no}, {Kind: "bullet", Text: tc.yes}}
			page := patchnotes.Page{Notes: []patchnotes.Note{{Date: "2026-12-01", Sections: []patchnotes.Section{{Mode: "通用", Lines: lines}}}}}
			got := Changes(Hero{Key: tc.key}, page)
			if len(got) != 1 || got[0].Text != tc.yes {
				t.Fatalf("expected only %q, got %+v", tc.yes, got)
			}
		})
	}
}

func TestChangesOrderAndTrace(t *testing.T) {
	lines := []patchnotes.Line{
		{Kind: "ability", Text: "Ana"},
		{Kind: "ability", Text: "Sleep Dart"},
		{Kind: "bullet", Text: "Cooldown reduced from 9 to 8 seconds."},
		{Kind: "bullet", Text: "Cooldown reduced  from 9 to 8 seconds."},
		{Kind: "ability", Text: "Biotic Grenade"},
		{Kind: "bullet", Text: "Cooldown reduced from 9 to 8 seconds."},
	}
	n := patchnotes.Note{Date: "2026-12-17", Title: "Test", Sections: []patchnotes.Section{{Mode: "5v5", Lines: lines}, {Mode: "6v6", Lines: lines}, {Mode: "6v6", Lines: lines}}}
	older, live := n, n
	older.Date, live.Title = "2026-11-19", "Live"
	page := patchnotes.Page{Notes: []patchnotes.Note{older, n, live}}
	got := Changes(Hero{Key: "ana"}, page)
	if len(got) != 12 {
		t.Fatalf("merged different announcements, modes, abilities or failed to dedup: %+v", got)
	}
	for i, c := range got {
		ni := []int{1, 2, 0}[i/4]
		if c.NoteIndex != ni || c.Date != page.Notes[ni].Date || c.SectionIndex != i%4/2 || c.LineIndex != []int{2, 5}[i%2] {
			t.Fatal("wrong source", i, c)
		}
		s := page.Notes[ni].Sections[c.SectionIndex]
		if s.Mode != c.Mode || s.Lines[c.LineIndex].Text != c.Text || s.Lines[c.LineIndex-1].Text != c.Ability {
			t.Fatal("different from original", c)
		}
	}
	if got := Changes(Hero{}, page); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
	if got := Changes(Hero{Key: "ana"}, patchnotes.Page{}); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
}
