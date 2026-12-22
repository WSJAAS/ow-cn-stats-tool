// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
)

func (u *nativeUI) openAI() { u.openSettingsPage("ai") }

var aiTableEscapes = strings.NewReplacer("\x00", "", "|", "｜")

// Keep external names in one table cell, even if they contain line breaks.
func aiCell(s string) string {
	return dash(strings.Join(strings.Fields(aiTableEscapes.Replace(s)), " "))
}

func (u *nativeUI) aiSelection() (string, []int) {
	if u.profileBusy || u.listBusy || u.previewValid() {
		return "战绩更新中，完成后可复制。", nil
	}
	if u.profile == nil {
		return "请先在主窗查询一位玩家。", nil
	}
	indices := matchIndices(u.rows, u.result, u.hero)
	scope := ""
	if u.hero != "" || u.result != "" {
		scope = "筛选后 "
	}
	return fmt.Sprintf("%s  ·  %s  ·  第 %d 页  ·  %s%d 场",
		aiCell(u.profile.Player.Name), dashen.SeasonLabel(u.season())+" "+modeLabel(u.mode), u.page, scope, len(indices)), indices
}

// Only copy the visible player's own statistics. Never serialize a profile,
// detailed scoreboard, cached pages, party names, notes or session metadata.
func (u *nativeUI) aiReport() string {
	title, indices := u.aiSelection()
	if len(indices) == 0 {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "守望先锋国服  ·  %s\r\n", title)
	if u.mode == "sport" {
		fmt.Fprintf(&out, "%s竞技  %s 场  胜率 %s\r\n", dashen.SeasonLabel(u.season()), fmtInt(u.profile.Games), fmtPct(u.profile.Win))
		for i, role := range rolesOf(u.profile) {
			if role.Key != "" {
				fmt.Fprintf(&out, "%s  %s  %s 场  胜率 %s  KDA %s\r\n",
					roleNames[i], aiCell(role.Current), fmtInt(role.Games), fmtPct(role.Win), aiCell(role.KDA))
			}
		}
	}
	out.WriteString("时间 | 地图 | 职责 | 英雄 | 赛果 | 比分 | 时长 | 击杀 / 助攻 / 死亡 | 最后一击 | 伤害 | 治疗 | 抵挡")
	for _, i := range indices {
		m := u.rows[i].Match
		role := "—"
		if idx := slices.Index(roleKeys[:], m.RoleType); idx >= 0 {
			role = roleNames[idx]
		}
		fmt.Fprintf(&out, "\r\n%s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s",
			matchDate(m.Begin), aiCell(m.Map), role, aiCell(m.Hero), aiCell(m.Result),
			aiCell(matchScore(m)), dash(matchDuration(m.Duration)), aiCell(kdaText(m.Stats)),
			fmtInt(m.FinalHit), fmtInt(m.Damage), fmtInt(m.Heal), fmtInt(m.Resist))
	}
	return out.String()
}

func aiClientConfig() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"owstats": map[string]any{"command": path, "args": []string{"--mcp"}},
		},
	}, "", "  ")
	return string(data), err
}

func (u *nativeUI) copyAIReport() {
	if text := u.aiReport(); text == "" {
		u.panelFeedback("当前没有可复制的对局。", true)
	} else if !u.copyText(text) {
		u.panelFeedback("无法写入剪贴板，请稍后重试。", true)
	} else {
		u.panelFeedback("已复制当前战绩，可粘贴到 AI 对话中。", false)
	}
}

func (u *nativeUI) copyAIConfig() {
	if text, err := aiClientConfig(); err != nil {
		u.panelFeedback("无法获取程序路径，请重新启动后再试。", true)
	} else if !u.copyText(text) {
		u.panelFeedback("无法写入剪贴板，请稍后重试。", true)
	} else {
		u.panelFeedback("已复制 MCP 配置，查询权限保持不变。", false)
	}
}

func (u *nativeUI) toggleAI() {
	if u.panelBusy || u.saving {
		return
	}
	id, allow := u.panelID, !u.a.prefs.AllowAI
	u.panelBusy = true
	u.panelFeedback("正在保存权限…", false)
	u.savePrefs(func(p *config.Settings) { p.AllowAI = allow }, func(err error) {
		if id != u.panelID {
			if err != nil {
				u.toast("AI 查询权限未保存，请重试。")
			}
			return
		}
		u.panelBusy = false
		switch {
		case err != nil:
			u.panelFeedback("权限未保存，请重试。"+err.Error(), true)
		case allow:
			u.panelFeedback("已允许通过 MCP 只读查询本机档案。", false)
		default:
			u.panelFeedback("已关闭 MCP 查询，原有档案保留。", false)
		}
	})
}

func (u *nativeUI) drawAI(x, y, w, h int) {
	gap := max(0, (h-325)/4)
	title, indices := u.aiSelection()
	var copyReport func()
	if len(indices) > 0 {
		copyReport = u.copyAIReport
	}
	u.borderBox(x, y, w, 87, 9, u.c.soft, u.c.edge)
	u.text(x+14, y+7, w-164, 25, -15, u.c.ink, "本页战绩")
	u.text(x+14, y+33, w-164, 22, 13, u.c.sub, title)
	u.button("aiCopyReport", "复制当前战绩", x+w-144, y+12, 130, 36, "primary", copyReport)
	u.text(x+14, y+56, w-28, 23, 12, u.c.muted, "仅复制到剪贴板，包含战网昵称和编号，不含登录凭据、备注或队友名单。")

	state, label, style := "已关闭", "开启查询", "soft"
	if u.a.prefs.AllowAI {
		state, label, style = "已开启", "关闭查询", "active"
	}
	toggle := u.toggleAI
	if u.panelBusy || u.saving {
		toggle = nil
	}
	yy := y + 99 + gap
	u.text(x, yy, w-148, 34, -15, u.c.ink, "允许 AI 只读查询本机档案   ·   "+state)
	u.button("aiToggle", label, x+w-130, yy, 130, 34, style, toggle)
	u.text(x, yy+38, w, 22, 13, u.c.ink, "默认关闭。开启后，能调用 --mcp 命令的本机程序均可读取所有已保存的玩家档案。")
	u.text(x, yy+61, w, 22, 13, u.c.muted, "本工具不上传数据。AI 客户端可能将查询结果发送给模型服务。")
	u.text(x, yy+84, w, 22, 13, u.c.muted, "可随时关闭以阻止后续查询，已被读取的数据无法收回。")

	yy += 115 + gap
	u.box(x, yy, w, 1, 0, u.c.edge)
	yy += 8 + gap
	u.text(x, yy, w-148, 34, -15, u.c.ink, "接入支持 MCP 的 AI 客户端")
	u.button("aiCopyConfig", "复制接入配置", x+w-130, yy, 130, 34, "active", u.copyAIConfig)
	u.text(x, yy+35, w, 22, 13, u.c.muted, "配置含本机程序路径。请粘贴到可信客户端的 MCP 设置中，移动程序后需重新复制。")
	u.text(x, yy+57, w, 22, 13, u.c.muted, "接入后可用完整战网名或玩家 ID 查找档案，按模式、职责查询对局。")
	ink := u.c.good
	if u.panelIssue {
		ink = u.c.bad
	}
	u.text(x, y+h-23, w, 23, 13, ink, u.panelMessage)
}
