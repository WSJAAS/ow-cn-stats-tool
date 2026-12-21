// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import "strings"

// Mode headings and role headings are siblings on both sites. Inherit only
// across recognized subheadings, not every later hero or bug-fix section.
func sectionMode(title, previous string) string {
	key := strings.ToLower(strings.Join(strings.Fields(title), ""))
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(key, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("角斗领域", "stadium"):
		return "角斗领域"
	case has("5v5", "5vs5", "5对5"):
		return "5v5"
	case has("6v6", "6vs6", "6对6"):
		return "6v6"
	case has("街机", "arcade", "社区创造", "communitycrafted", "完全正常先锋", "守望后卫", "overwatchclassic", "守望先锋经典版"):
		return "街机"
	case has("竞技", "competitive"):
		return "竞技"
	case has("技术测试", "technicaltest"):
		return "技术测试"
	case has("自定游戏", "customgame", "地图工坊", "workshop"):
		return "自定游戏"
	case has("活动", "限时模式", "节日快乐", "雪国", "万圣夜", "周年", "夏季运动会", "补给狩猎", "挖宝", "争霸之战", "征服之路",
		"event", "limitedtime", "happyholidays", "winterwonderland", "halloweenterror", "anniversary", "summergames", "loothunt"):
		return "活动"
	}
	switch previous {
	case "5v5", "6v6", "角斗领域", "街机", "活动":
		switch key {
		case "重装", "输出", "支援", "重装更新", "输出更新", "支援更新", "重装英雄", "输出英雄", "支援英雄",
			"重装英雄更新", "输出英雄更新", "支援英雄更新", "tank", "damage", "support", "tanks",
			"tankupdates", "damageupdates", "supportupdates", "tankheroes", "damageheroes", "supportheroes",
			"英雄重做", "heroreworks":
			return previous
		}
	}
	if previous == "角斗领域" && has("物品", "军械库", "加入新英雄", "装置", "items", "itemchanges", "armory", "gadgets", "newhero") {
		return previous
	}
	if previous == "街机" && has("英雄面具", "heromasks") {
		return previous
	}
	return "通用"
}
