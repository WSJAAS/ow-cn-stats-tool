// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import "testing"

func TestLocalChineseLabels(t *testing.T) {
	for original, want := range map[string]string{
		"6v6 Hero Updates": "6v6英雄更新",
		"5v5 HERO UPDATES": "5v5英雄更新",
		"Damage":           "输出", "Stadium Updates": "角斗领域更新",
		"ANRAN": "安燃", "Lúcio": "卢西奥", "Torbjörn": "托比昂",
		"Soldier: 76": "士兵：76", "D.Mon": "D.Mon", "Hudson": "哈德逊",
		"Shion": "死怨", "Mizuki": "瑞稀", "Domina": "金驭",
		"  fusion  cannons ": "聚变机炮", "Carnage": "血斩",
		"Barrier Field": "屏障力场", "Healing Kasa": "疗魂斗笠",
	} {
		if got, ok := LocalChinese(original); !ok || got != want {
			t.Errorf("%q: got %q, %t; want %q", original, got, ok, want)
		}
	}
}

func TestLocalChineseBalanceChanges(t *testing.T) {
	for original, want := range map[string]string{
		"Damage increased from 3.20 to 4.05.":                 "伤害从3.20提高至4.05。",
		"Damage boost reduced from 40% to 22.5%.":             "伤害增幅从40%降低至22.5%。",
		"Cooldown reduced from 7 to 5 seconds.":               "冷却时间从7秒缩短至5秒。",
		"Duration increased from 1 second to 1.5 seconds.":    "持续时间从1秒延长至1.5秒。",
		"Duration decreased from 0.7s to 0.6s":                "持续时间从0.7秒缩短至0.6秒。",
		"Range adjusted from 5 to 6 meters":                   "射程从5米调整为6米。",
		"Healing per bounce changed from 1/2/3/4 to 2/3/4/5.": "每次弹射的治疗量从1/2/3/4调整为2/3/4/5。",
		"Damage reduction reduced from 35%/20% to 30%/15%.":   "伤害减免从35%/20%降低至30%/15%。",
		"Primary Fire damage reduced from 15 to 14.":          "主要攻击模式伤害从15降低至14。",
	} {
		if got, ok := LocalChinese(original); !ok || got != want {
			t.Errorf("%q: got %q, %t; want %q", original, got, ok, want)
		}
	}
}

func TestLocalChinesePreservesUnrecognizedText(t *testing.T) {
	for _, original := range []string{
		"", " 中文原文 ", "D.Va 的伤害", "  Sombra can now jump twice. ",
		"Unknown stat increased from 8 to 9.", "Damage increased from 8 to 9 for tanks only.",
		"Damage reduced from 30% to 5.", "Duration changed from 5 seconds to 2 meters.",
		"Range increased from 1 to 2 unknownunits.", "Healing changed from 1/2 to 3/4/5.",
		"Damage increased from 1 to 3. Cooldown reduced from 2 to 1.",
	} {
		if got, ok := LocalChinese(original); ok || got != original {
			t.Errorf("%q: unexpectedly translated to %q, %t", original, got, ok)
		}
	}
}
