// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"regexp"
	"strings"
)

// Use whole labels, never substring replacements in prose. "Damage", for
// example, is a role heading here and a statistic in a balance change.
var patchTerms = map[string]string{
	"general": "综合", "general updates": "综合更新", "gameplay updates": "游戏性更新",
	"hero updates": "英雄更新", "hero balance updates": "英雄平衡性更新", "heroes": "英雄",
	"hero reworks": "英雄重做", "tank updates": "重装更新", "damage updates": "输出更新", "support updates": "支援更新",
	"5v5 hero updates": "5v5英雄更新", "6v6 hero updates": "6v6英雄更新",
	"5v5 balance patch": "5v5平衡性更新", "6v6 balance patch": "6v6平衡性更新",
	"upcoming 6v6 balance patch": "即将推出的6v6平衡性更新",
	"tank":                       "重装", "damage": "输出", "support": "支援",
	"maps": "地图", "map updates": "地图更新", "map voting": "地图投票",
	"point a": "A点", "point b": "B点", "point c": "C点", "push": "机动推进",
	"competitive play": "竞技比赛", "competitive play updates": "竞技比赛更新",
	"quick play": "快速比赛", "arcade": "街机先锋", "custom games": "自定游戏",
	"workshop": "地图工坊", "workshop updates": "地图工坊更新", "overwatch classic": "守望先锋经典版",
	"winter wonderland": "雪国谜境", "happy holidays": "节日快乐", "summer games": "夏季运动会",
	"halloween terror": "万圣夜惊魂", "limited time modes": "限时模式", "events": "活动",
	"custom game updates": "自定游戏更新", "core game mode updates": "核心游戏模式更新",
	"role queue": "预设职责", "open queue": "开放职责", "roster updates": "英雄阵容更新",
	"stadium": "角斗领域", "stadium updates": "角斗领域更新", "stadium hero updates": "角斗领域英雄更新",
	"bug fixes": "错误修复", "bug fix update": "错误修复更新", "major hero bug fixes": "主要英雄错误修复",
	"hotfix": "在线修复", "hotfix update": "在线修正更新", "hotfixes": "在线修正",
	"technical test notes": "技术测试说明", "about this technical test": "关于本次技术测试",
	"perks": "威能", "minor perks": "次级威能", "major perks": "主要威能",
	"primary fire": "主要攻击模式", "secondary fire": "辅助攻击模式",

	// Names follow the CN hero roster and the terminology on ow.blizzard.cn.
	"d.va": "D.Va", "d.mon": "D.Mon", "domina": "金驭", "doomfist": "末日铁拳",
	"hazard": "骇灾", "junker queen": "渣客女王", "mauga": "毛加", "orisa": "奥丽莎",
	"ramattra": "拉玛刹", "reinhardt": "莱因哈特", "roadhog": "路霸", "sigma": "西格玛",
	"winston": "温斯顿", "wrecking ball": "破坏球", "zarya": "查莉娅",
	"anran": "安燃", "ashe": "艾什", "bastion": "堡垒", "cassidy": "卡西迪",
	"echo": "回声", "emre": "埃姆雷", "freja": "弗蕾娅", "genji": "源氏",
	"hanzo": "半藏", "hudson": "哈德逊", "junkrat": "狂鼠", "mei": "美",
	"pharah": "法老之鹰", "reaper": "死神", "shion": "死怨", "sierra": "西拉",
	"sojourn": "索杰恩", "soldier: 76": "士兵：76", "soldier:76": "士兵：76", "sombra": "黑影",
	"symmetra": "秩序之光", "torbjörn": "托比昂", "torbjorn": "托比昂", "tracer": "猎空",
	"vendetta": "斩仇", "venture": "探奇", "widowmaker": "黑百合",
	"ana": "安娜", "baptiste": "巴蒂斯特", "brigitte": "布丽吉塔", "doctrine": "血律",
	"illari": "伊拉锐", "jetpack cat": "飞天猫", "juno": "朱诺", "kiriko": "雾子",
	"lifeweaver": "生命之梭", "lúcio": "卢西奥", "lucio": "卢西奥", "mercy": "天使",
	"mizuki": "瑞稀", "moira": "莫伊拉", "wuyang": "无漾", "zenyatta": "禅雅塔",

	// Abilities and weapons.
	"fusion cannons": "聚变机炮", "defense matrix": "防御矩阵", "micro missiles": "微型飞弹",
	"plasma saber": "等离子剑", "surging strike": "突进刺击", "limit break": "无极斩",
	"portable fusion repeater": "手提聚变连发枪", "barrier array": "屏障阵列",
	"reconstruction - passive": "护盾重构——被动技能", "the best defense - passive": "最佳防守……——被动技能",
	"berserker - passive": "狂战士——被动技能", "tesla cannon - secondary fire": "特斯拉炮——辅助攻击模式",
	"crystal charge": "爆能水晶", "photon magnum": "光子马格南", "hand cannon": "手炮",
	"rocket punch": "火箭重拳", "seismic slam": "裂地重拳", "power block": "悍猛格挡",
	"bonespur": "骨刺", "jagged wall": "尖刺墙", "spike guard": "尖刺护体", "violent leap": "狂跃",
	"scattergun": "散弹枪", "carnage": "血斩", "commanding shout": "命令怒吼", "rampage": "轰翻天",
	"incendiary chaingun": "燃火链式机枪", "cardiac overdrive": "心脏过载", "overrun": "蛮力冲撞",
	"augmented fusion driver": "强化聚变驱动器", "energy javelin": "能量标枪", "fortify": "强固防御",
	"terra surge": "撼地猛刺", "pummel": "猛拳", "nemesis form": "天罚形态", "void barrier": "虚空屏障",
	"ravenous vortex": "吞噬漩涡", "annihilation": "诛", "barrier field": "屏障力场",
	"rocket hammer": "火箭重锤", "fire strike": "烈焰打击", "earthshatter": "裂地猛击",
	"take a breather": "呼吸器", "trash compactor": "废品压缩器", "scrap gun": "爆裂枪", "chain hook": "链钩",
	"hyperspheres": "超能之球", "accretion": "质量吸附", "experimental barrier": "实验屏障",
	"tesla cannon": "特斯拉炮", "jump pack": "喷射背包", "primal rage": "原始暴怒",
	"barrier projector": "屏障发射器", "piledriver": "重力坠击", "particle barrier": "粒子屏障",
	"projected barrier": "投射屏障", "graviton surge": "重力喷涌",

	"fan the flames": "煽火风", "dancing blaze": "熠闪舞", "vermillion ascent": "朱羽焚",
	"coach gun": "短筒猎枪", "dynamite": "延时雷管", "b.o.b.": "召唤鲍勃",
	"configuration: assault": "强攻模式", "configuration: artillery": "火炮模式",
	"a-36 tactical grenade": "A-36战术榴弹", "deadeye": "神射手", "combat roll": "战术翻滚",
	"focusing beam": "聚焦光线", "override protocol": "覆盖协议", "cyber frag": "赛博手雷",
	"take aim": "瞄准射击", "bola shot": "流星索", "swift strike": "影", "dragonblade": "斩",
	"storm arrows": "岚", "dragonstrike": "竜", "frag launcher": "榴弹发射器", "concussion mine": "震荡地雷",
	"endothermic blaster": "冰霜冲击枪", "ice wall": "冰墙", "rocket launcher": "火箭发射器",
	"dire triggers": "恐怖扳机", "death blossom": "死亡绽放", "wraith form": "幽灵形态",
	"joyride": "纵情狂飙", "kira pistols": "牙罗双枪", "execution": "交叉枪决", "satsuriku spree": "杀戮狂宴",
	"helix rifle": "螺旋步枪", "tremor charge": "震地手雷", "trailblazer": "开路先锋",
	"railgun": "电磁炮", "disruptor shot": "干扰弹", "power slide": "机动滑铲",
	"helix rockets": "螺旋飞弹", "tactical visor": "战术目镜", "sentry turret": "哨戒炮",
	"rivet gun": "铆钉枪", "deploy turret": "部署炮台", "overload": "热力过载", "molten core": "熔火核心",
	"pulse pistols": "脉冲双枪", "pulse bomb": "脉冲炸弹", "blink": "闪现", "recall": "闪回",
	"palatine fang": "帕拉蒂尼之牙", "whirlwind dash": "旋风疾步", "smart excavator": "智能挖掘钻",
	"burrow": "钻地", "drill dash": "钻头突刺", "tectonic shock": "地壳震击",
	"venom mine": "剧毒诡雷", "widowmaker's kiss": "黑百合之吻",

	"biotic rifle": "生物步枪", "biotic grenade": "生物手雷", "sleep dart": "麻醉镖", "nano boost": "纳米激素",
	"biotic launcher": "生化榴弹枪", "regenerative burst": "愈合冲击", "immortality field": "维生力场",
	"repair pack": "恢复包", "rocket flail": "火箭连枷", "inspire": "鼓舞士气", "barrier shield": "屏障护盾",
	"shrouded momentum": "迅影疾行", "eternal scepter": "永生权杖", "deliverance": "救赎恩典",
	"invigorating drones": "焕生无人机", "solar rifle": "阳焰步枪", "captive sun": "桎梏灼日",
	"biotic pawjectiles": "生物猫爪弹", "purr": "呼噜噜", "mediblaster": "医疗冲击枪",
	"orbital ray": "轨道射线", "pulsar torpedoes": "脉冲星飞雷", "kunai": "锥", "protection suzu": "铃",
	"healing blossom": "愈疗灵花", "thorn volley": "棘刺箭雨", "tree of life": "生命之树",
	"sonic amplifier": "音速扩音器", "crossfade": "切歌", "sound barrier": "音障",
	"caduceus staff": "天使之杖", "flash heal": "快速治疗", "guardian angel": "守护天使",
	"spirit glaive": "御魂镰刃", "healing kasa": "疗魂斗笠", "remedy aura": "安魂灵气",
	"biotic orb": "生化之球", "biotic grasp": "生化之触", "fade": "消散",
	"machine pistol": "自动手枪", "cyberspace": "赛博空间", "emp": "电磁脉冲",
	"xuanwu staff": "玄武杖", "guardian wave": "翻江浪", "orb of destruction": "灭", "transcendence": "圣",
}

var patchStats = map[string]string{
	"health": "生命值", "base health": "基础生命值", "total health": "总生命值",
	"mech base health": "机甲基础生命值", "pilot base health": "驾驶员基础生命值", "pilot health": "驾驶员生命值",
	"armor": "护甲", "armor health": "护甲值", "base armor": "基础护甲", "mech armor": "机甲护甲",
	"mech base armor": "机甲基础护甲", "bonus armor": "额外护甲", "shield health": "护盾值",
	"base shield health": "基础护盾值", "barrier health": "屏障生命值", "barrier health per segment": "每段屏障的生命值",
	"overhealth": "临时生命值", "maximum overhealth": "临时生命值上限",
	"damage": "伤害", "base damage": "基础伤害", "total damage": "总伤害",
	"damage boost": "伤害增幅", "damage reduction": "伤害减免", "damage over time": "持续伤害",
	"base damage per second": "基础每秒伤害", "base impact damage": "基础命中伤害",
	"additional impact damage": "额外命中伤害", "maximum impact damage": "最大命中伤害",
	"beam damage": "光束伤害", "swing damage": "挥击伤害", "wound damage": "创伤伤害",
	"maximum explosion damage": "最大爆炸伤害", "damage per explosion": "每次爆炸的伤害",
	"lifesteal": "生命汲取", "ability lifesteal": "技能生命汲取", "allied lifesteal": "盟友生命汲取",
	"damage per pellet": "每颗弹丸的伤害", "damage per projectile": "每枚飞行物的伤害",
	"damage per shot": "每次射击的伤害", "damage per second": "每秒伤害", "total damage per shot": "每次射击的总伤害",
	"maximum damage": "最大伤害", "minimum damage": "最低伤害", "impact damage": "命中伤害",
	"explosion damage": "爆炸伤害", "splash damage": "溅射伤害", "direct hit damage": "直接命中伤害",
	"primary fire damage": "主要攻击模式伤害", "secondary fire damage": "辅助攻击模式伤害",
	"healing": "治疗量", "total healing": "总治疗量", "healing per second": "每秒治疗量",
	"maximum heal": "最大治疗量", "maximum healing": "最大治疗量", "ally healing": "对盟友的治疗量",
	"secondary fire healing per second": "辅助攻击模式每秒治疗量", "additional healing per hit": "每次命中的额外治疗量",
	"damage and healing": "伤害和治疗量", "in-combat healing reduction": "战斗中受到的治疗减免",
	"healing per hit": "每次命中的治疗量", "healing per subsequent hit": "后续每次命中的治疗量",
	"healing per bounce": "每次弹射的治疗量", "healing per pulse": "每次脉冲的治疗量",
	"instant healing": "即时治疗量", "instant heal": "即时治疗量", "healing over time": "持续治疗量",
	"healing rate": "治疗速率", "regeneration rate": "恢复速度", "resource drain rate": "资源消耗速度",
	"duration": "持续时间", "maximum duration": "最长持续时间", "cooldown": "冷却时间",
	"cooldown reduction": "冷却时间缩减", "reload time": "装填时间", "ammo reload time": "弹药装填时间",
	"cast time": "施放时间", "recovery time": "恢复时间", "charge time": "蓄力时间",
	"range": "射程", "maximum range": "最大射程", "radius": "半径", "explosion radius": "爆炸半径",
	"bonus range": "额外射程", "bonus distance": "额外距离", "extended distance": "延长的距离",
	"maximum spread": "最大散布角度", "minimum lock on time": "最短锁定时间",
	"enemy knockback": "对敌人的击退效果", "time required to hit maximum speed": "达到最高速度所需时间",
	"movement speed": "移动速度", "movement speed bonus": "移动速度加成", "projectile speed": "飞行物速度",
	"horizontal knockback": "水平击退效果", "vertical knockback": "垂直击退效果",
	"explosion horizontal knockback": "爆炸的水平击退效果", "explosion vertical knockback": "爆炸的垂直击退效果",
	"ultimate cost": "终极技能消耗", "ammo": "弹药量", "maximum ammo": "弹药上限", "magazine size": "弹匣容量",
}

const patchValue = `[0-9]+(?:\.[0-9]+)?%?`
const patchAmount = `(` + patchValue + `(?:/` + patchValue + `)*)(?: ?([a-z]+(?: per second)?))?`

var balanceChange = regexp.MustCompile(`^([a-z]+(?: [a-z]+)*) (increased|reduced|decreased|lowered|changed|adjusted) from ` + patchAmount + ` to ` + patchAmount + `\.?$`)

var patchUnits = map[string]string{
	"": "", "second": "秒", "seconds": "秒", "s": "秒",
	"meter": "米", "meters": "米", "m": "米", "meters per second": "米/秒",
	"degree": "度", "degrees": "度", "degrees per second": "度/秒",
}

// LocalChinese handles only known names and complete, unambiguous changes.
// Keep values as text: parsing a decimal as a float could change its precision.
func LocalChinese(text string) (string, bool) {
	key := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if term, ok := patchTerms[key]; ok {
		return term, true
	}
	m := balanceChange.FindStringSubmatch(key)
	if m == nil {
		return text, false
	}
	stat, ok := patchStats[m[1]]
	before, after := m[3], m[5]
	left, lok := patchUnits[m[4]]
	right, rok := patchUnits[m[6]]
	if !ok || !lok || !rok || left != "" && left != right || strings.Count(before, "/") != strings.Count(after, "/") {
		return text, false
	}
	if n := strings.Count(before, "%"); n != strings.Count(after, "%") || n > 0 && (right != "" || n != 1+strings.Count(before, "/")) {
		return text, false
	}
	verb := "调整为"
	switch m[2] {
	case "increased":
		verb = "提高至"
		if right == "秒" {
			verb = "延长至"
		}
	case "reduced", "decreased", "lowered":
		verb = "降低至"
		if right == "秒" {
			verb = "缩短至"
		}
	}
	return stat + "从" + before + right + verb + after + right + "。", true
}
