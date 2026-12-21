// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"strings"

	"ow-cn-stats-tool/internal/api"
	"ow-cn-stats-tool/internal/dashen"
)

func (u *nativeUI) selectSeason(season string) {
	if u.profile == nil || u.previewing || !dashen.ValidSeason(season) {
		return
	}
	if u.panel == "season" {
		u.closePanels()
	}
	if season == u.targetSeason() {
		return
	}
	p := u.profile.Player
	u.requestPlayer(playerQuery{
		input:  api.Input{ID: p.ID, Name: p.Name, Season: season},
		reload: matchTarget{mode: u.targetMode(), page: 1},
	})
}

func (u *nativeUI) openSeasons() {
	if u.profile == nil || u.previewing {
		return
	}
	if !u.a.mini {
		u.openPanel("season")
		return
	}
	// Keep the small window in place for the common choices.
	seasons := dashen.Seasons()
	items := make([]string, 0, len(seasons)+1)
	for _, season := range seasons {
		label := dashen.SeasonLabel(season)
		if season == u.targetSeason() {
			label += "  ✓"
		}
		items = append(items, label)
	}
	u.popup(append(items, "输入赛季编号…"), func(i int) {
		if i == len(seasons) {
			u.openPanel("season")
			u.focus("seasonID")
			return
		}
		u.selectSeason(seasons[i])
	})
}

func parseSeason(text string) (string, bool) {
	s := strings.TrimSpace(strings.ToUpper(text))
	s = strings.TrimSpace(strings.TrimPrefix(s, "S"))
	return s, s != "" && dashen.ValidSeason(s)
}

func (u *nativeUI) submitSeason() {
	season, ok := parseSeason(u.value("seasonID"))
	if !ok {
		u.panelFeedback("请输入 15 到 999 之间的赛季编号，例如 S25。", true)
		u.focus("seasonID")
		return
	}
	u.selectSeason(season)
}

func (u *nativeUI) drawSeasons(x, y, w, h int) {
	active := u.targetSeason()
	u.text(x, y, w-172, 34, -15, u.c.ink, "正在查看  ·  "+dashen.SeasonLabel(active)+"  /  "+modeLabel(u.targetMode()))
	style := "active"
	if active == "" {
		style = "primary"
	}
	u.button("season-current", "本赛季（自动）", x+w-154, y, 154, 34, style, func() { u.selectSeason("") })
	u.text(x, y+44, w, 26, 13, u.c.sub, "选定赛季后，从该赛季的第 1 页开始查看。")
	// The CN season counter continues across years. S21 is 2026's first season.
	const gap = 7
	cell := (w - 64 - 5*gap) / 6
	for i, season := range dashen.Seasons()[1:] {
		yy := y + 80 + (i/6)*46
		if i%6 == 0 {
			u.monoText(x, yy, 60, 36, -14, u.c.muted, []string{"2026", "2025"}[i/6])
		}
		style := "soft"
		if active == season {
			style = "primary"
		}
		u.button("season-"+season, dashen.SeasonLabel(season), x+64+(cell+gap)*(i%6), yy, cell, 36, style, func() { u.selectSeason(season) })
	}
	u.hairline(x, y+180, w, 1, u.c.divider)
	u.text(x, y+193, w, 24, -13, u.c.ink, "按赛季编号查询")
	u.edit("seasonID", "", "例如 25 或 S25", x, y+224, w-112, 34, false)
	u.button("seasonSubmit", "查询", x+w-102, y+224, 102, 34, "active", u.submitSeason)
	if u.panelIssue {
		u.text(x, y+h-32, w, 30, 13, u.c.bad, u.panelMessage)
	} else {
		u.text(x, y+h-32, w, 30, 12, u.c.muted, "S21 对应 2026 年第 1 赛季。可查记录以网易实际返回为准。")
	}
}
