// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func parseExample(t *testing.T, markup string, want int) []Note {
	t.Helper()
	notes, err := Parse(strings.NewReader(markup))
	if err != nil || len(notes) != want {
		t.Fatalf("got %d notes, want %d: %v", len(notes), want, err)
	}
	return notes
}

func TestParseHeroBlocks(t *testing.T) {
	notes := parseExample(t, `
		<nav>菜单</nav>
		<div class="PatchNotes-patch PatchNotes-live">
		  <h3 class="PatchNotes-patchTitle">示例测试——2026年 2 月 4日</h3>
		  <div class="PatchNotes-section"><h4 class="PatchNotes-sectionTitle">5v5 英雄更新</h4></div>
		  <div class="PatchNotes-section">
		    <h4 class="PatchNotes-sectionTitle">支援</h4>
		    <div class="PatchNotesHeroUpdate">
		      <div class="PatchNotesHeroUpdate-header">
		        <img alt="图片"><div class="PatchNotesHeroUpdate-name">雨<span>羽</span></div>
		      </div>
		      <div class="PatchNotes-dev PatchNotesHeroUpdate-dev"><p>说明一</p><p>说明二</p></div>
		      <div class="PatchNotesAbilityUpdate-name">云 &amp; 海</div>
		      <ul><li>距离调整为 <b>8</b> 米。<ul><li>新增标记</li></ul>仅限首发</li>
		      <li><p>效果 <strong>&lt;</strong> 10。</p></li></ul>
		      <div class="PatchNotesHeroUpdate-generalUpdates"><p>特性甲</p><ul><li>额外 3 点</li></ul></div>
		      <p><strong>说明</strong></p><p>另见<a href="/x">示例</a>。<br>甲&nbsp;乙</p>
		      <script>bad()</script><style>.hidden {}</style><nav>上页</nav>
		      <div class="PatchNotesMapUpdate-beforeAfterText">对比</div>
		    </div>
		  </div>
		  <div class="PatchNotesTop">返回顶部</div>
		</div>`, 1)
	n := notes[0]
	if n.Date != "2026-02-04" || len(n.Sections) != 2 || n.Sections[0].Title != "5v5 英雄更新" || n.Sections[1].Mode != "5v5" {
		t.Fatal(n)
	}
	want := []Line{
		{"hero", "雨羽"}, {"dev", "说明一"}, {"dev", "说明二"}, {"ability", "云 & 海"},
		{"bullet", "距离调整为 8 米。"}, {"bullet", "新增标记"}, {"bullet", "仅限首发"},
		{"bullet", "效果 < 10。"}, {"ability", "特性甲"}, {"bullet", "额外 3 点"},
		{"ability", "说明"}, {"text", "另见示例。"}, {"text", "甲 乙"},
	}
	if got := n.Sections[1].Lines; !slices.Equal(got, want) {
		t.Fatalf("unexpected lines: %+v", got)
	}
}

func TestSectionModes(t *testing.T) {
	var markup strings.Builder
	markup.WriteString(`<div class="PatchNotes-patch"><h3>示例 2026年12月9日</h3>`)
	steps := []struct{ mode, titles string }{
		{"竞技", "竞技比赛更新"}, {"通用", "重装"},
		{"5v5", "5v5英雄更新,重装,输出,支援"},
		{"6v6", "6V6 英雄更新,重装,输出,支援"},
		{"通用", "主要英雄错误修复,核心游戏模式更新,地图更新"},
		{"角斗领域", "角斗领域更新,英雄重做,重装,输出,支援,综合物品改动,军械库"},
		{"通用", "错误修复,重装"}, {"街机", "街机先锋更新,重装英雄面具"},
		{"活动", "节日活动"}, {"通用", "综合更新"},
		{"6v6", "6v6 Hero Updates,Tank,Damage,Support"}, {"通用", "Major Hero Bug Fixes"},
		{"角斗领域", "Stadium Updates,Tank,Armory"}, {"通用", "Bug Fixes"},
	}
	var modes []string
	for _, step := range steps {
		for _, title := range strings.Split(step.titles, ",") {
			markup.WriteString("<h4>" + title + "</h4><p>测试</p>")
			modes = append(modes, step.mode)
		}
	}
	markup.WriteString("</div>")
	sections := parseExample(t, markup.String(), 1)[0].Sections
	if len(sections) != len(modes) {
		t.Fatalf("got %d sections, expected %d", len(sections), len(modes))
	}
	for i, s := range sections {
		if s.Mode != modes[i] {
			t.Errorf("section %q: %s, want %s", s.Title, s.Mode, modes[i])
		}
	}
}

func TestParseSameDateAndLegacy(t *testing.T) {
	notes := parseExample(t, `
	  <div class="PatchNotes-patch"><div id="patch-2026-01-08"></div>
	    <h3>Test branch</h3><h4>Technical Test</h4><p>First</p></div>
	  <div class="PatchNotes-patch"><div id="patch-2026-01-08"></div>
	    <div class="PatchNotes-labels">Today</div><h3>Live branch</h3>
	    <h4>Hotfix</h4><h5 class="PatchNotesHeroUpdate-name">Example</h5><p>Second</p></div>
	  <div class="PatchNotes-patch PatchNotes-patch--legacy"><div class="anchor" id="patch-2016-05-27"></div>
	    <div><h1>Test Patch - May 26, 2016</h1><p>Intro</p>
	    <h2>General</h2><ul><li>Fixed</li></ul></div></div>`, 3)
	if notes[0].Date != "2026-01-08" || notes[0].Title != "Test branch" || notes[0].Sections[0].Mode != "技术测试" ||
		notes[1].Date != notes[0].Date || notes[1].Title != "Live branch" || notes[1].Sections[0].Lines[0].Kind != "hero" ||
		notes[2].Date != "2016-05-27" || len(notes[2].Sections) != 2 || notes[2].Sections[1].Title != "General" {
		t.Fatal(notes)
	}
}

func TestParseHistoricalLayouts(t *testing.T) {
	notes := parseExample(t, `<div class="PatchNotes-body">
	  <div contentstack-unique-entry-key="title">示例 2026年2月11日</div>
	  <div contentstack-unique-entry-key="sections[0].generic_update.title">练习</div>
	  <div contentstack-unique-entry-key="sections[0].generic_update.updates[0].update.title">靶场</div>
	  <div contentstack-unique-entry-key="sections[0].generic_update.updates[0].update.description"><p>增加场地</p></div>
	  <div contentstack-unique-entry-key="sections[1].hero_update.title">重装</div>
	  <div contentstack-unique-entry-key="sections[1].hero_update.heroes[0].hero.hero_name">岩石</div>
	  <div contentstack-unique-entry-key="sections[1].hero_update.heroes[0].hero.change_description"><ul><li>距离改变</li></ul></div>
	  <div contentstack-unique-entry-key="sections[1].hero_update.heroes[0].hero.dev_comment"><p>测试原因</p></div>
	  <div contentstack-unique-entry-key="sections[1].hero_update.heroes[0].hero.metadata.asset_guid">0xBAD</div>
	  <div contentstack-unique-entry-key="title">示例 2025年7月25日</div>
	  <div class="PatchNotes-patch"><h4>在线修正</h4><p>改动</p></div>
	  <div class="PatchNotes-patch"><h3>示例 2025年3月26日</h3>
	    <h4>更新</h4><p>新版</p>
	    <div class="PatchNotes-patch"><h3>英雄试玩 2025年3月22日</h3><h4>预告</h4><p>早期版本</p></div>
	  </div>
	</div>`, 4)
	if notes[0].Date != "2026-02-11" || len(notes[0].Sections) != 2 ||
		!slices.Equal(notes[0].Sections[0].Lines, []Line{{"ability", "靶场"}, {"text", "增加场地"}}) ||
		!slices.Equal(notes[0].Sections[1].Lines, []Line{{"hero", "岩石"}, {"bullet", "距离改变"}, {"dev", "测试原因"}}) ||
		notes[1].Date != "2025-07-25" || notes[2].Date != "2025-03-26" || len(notes[2].Sections) != 1 || notes[3].Date != "2025-03-22" {
		t.Fatal(notes)
	}
}

func TestParseInvalidNotes(t *testing.T) {
	for _, page := range []string{
		`<h3>2026年2月11日</h3><h4>导航</h4>`,
		`<nav><div class="PatchNotes-patch"><h3>2026年2月11日</h3><h4>导航</h4><p>上月</p></div></nav>`,
		`<div class="PatchNotes-patch"><h3>2026年2月31日</h3><h4>无效日期</h4></div>`,
		`<div class="PatchNotes-patch"><div id="patch-2026-12-10"></div><h3>Missing body</h3></div>`,
	} {
		if _, err := Parse(strings.NewReader(page)); !errors.Is(err, ErrNoNotes) {
			t.Fatalf("expected ErrNoNotes, got %v", err)
		}
	}
	want := errors.New("read error")
	if _, err := Parse(iotest.ErrReader(want)); !errors.Is(err, want) {
		t.Fatal(err)
	}
}
