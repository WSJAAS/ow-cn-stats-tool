// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"ow-cn-stats-tool/internal/patchnotes"
)

// Change points into the original page. Text is never translated, rounded
// or reconstructed from a number, so the original units and qualifiers survive.
type Change struct {
	Date, Mode, Ability, Text          string
	NoteIndex, SectionIndex, LineIndex int
}

// Some CN bulletins put the ruleset on a single bullet instead of a
// section. Do not apply it to siblings or to Stadium-specific changes.
func lineMode(section, text string) string {
	if section != "通用" && section != "" {
		return section
	}
	s := strings.ToLower(strings.Join(strings.Fields(text), ""))
	if strings.Contains(s, "5v5") == strings.Contains(s, "6v6") {
		return section
	}
	for _, m := range []string{"5v5", "6v6"} {
		if strings.Contains(s, "（"+m+"）") || strings.Contains(s, "("+m+")") ||
			strings.HasPrefix(s, m) || strings.HasPrefix(s, "在"+m) {
			return m
		}
	}
	return section
}

// ChangedAbility links only to a skill in this hero's base kit. A perk
// mentioning a skill must stay under its own heading. For unheaded fixes,
// require an unambiguous name, quoting single characters such as 影 and 铃.
func (h Hero) ChangedAbility(c Change) string {
	title := strings.TrimSpace(c.Ability)
	if title != "" {
		if cn, ok := patchnotes.LocalChinese(title); ok {
			title = cn
		}
		for _, suffix := range []string{
			"——辅助攻击模式", "——主要攻击模式", "——被动技能", "——被动",
			"（被动）", "（被动技能）", "（智械形态）", "（天罚形态）",
		} {
			title = strings.TrimSuffix(title, suffix)
		}
		title = strings.Trim(title, " “”\"")
		if h.Key == "symmetra" && title == "辅助攻击模式" {
			return "光子发射器"
		}
		for _, a := range kits[h.Key].skills {
			if canonical(a.Name) == canonical(title) {
				return a.Name
			}
		}
		return ""
	}
	if strings.Contains(c.Text, "威能") || strings.Contains(c.Text, "异能") {
		return ""
	}
	found := ""
	for _, a := range kits[h.Key].skills {
		if !strings.Contains(c.Text, a.Name) {
			continue
		}
		if utf8.RuneCountInString(a.Name) == 1 && !strings.Contains(c.Text, "“"+a.Name+"”") &&
			!strings.Contains(c.Text, "["+a.Name+"]") {
			continue
		}
		if found != "" {
			return ""
		}
		found = a.Name
	}
	return found
}

// Build a single matcher for the whole roster. Recognizing the *other*
// heroes is necessary when the site marks hero headings as ability names.
type patchNames struct {
	labels map[string]string
	re     *regexp.Regexp
}

var rosterNames = sync.OnceValue(func() patchNames {
	n := patchNames{labels: make(map[string]string)}
	accents := strings.NewReplacer("ú", "[uú]", "ö", "[oö]")
	var labels []string
	for _, h := range Roster() {
		for _, label := range []string{h.Name, h.English} {
			if label == "" {
				continue
			}
			n.labels[canonical(label)] = h.Key
			words := strings.FieldsFunc(label, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
			pattern := accents.Replace(strings.Join(words, `[ .·．:：-]*`))
			// An ASCII word boundary also works beside a Chinese character.
			if label[0] < utf8.RuneSelf {
				pattern = `\b` + pattern
			}
			if label[len(label)-1] < utf8.RuneSelf {
				pattern += `\b`
			}
			labels = append(labels, pattern)
		}
	}
	n.re = regexp.MustCompile("(?i)" + strings.Join(labels, "|"))
	return n
})

// Single-character 美 also appears in 美国, 北美, 完美 etc. In running text
// only accept clear name boundaries or a recognizable patch phrase.
func meiBoundary(before, after string) bool {
	left, _ := utf8.DecodeLastRuneInString(before)
	right, _ := utf8.DecodeRuneInString(after)
	if unicode.Is(unicode.Han, left) {
		known := false
		for _, s := range []string{"修复了", "修正了", "导致", "英雄", "调整了", "当"} {
			if strings.HasSuffix(before, s) {
				known = true
				break
			}
		}
		if !known {
			return false
		}
	}
	if !unicode.Is(unicode.Han, right) {
		return true
	}
	for _, s := range []string{"的", "现在", "不再", "使用", "无法", "可以", "在", "会", "获得", "更新", "调整"} {
		if strings.HasPrefix(after, s) {
			return true
		}
	}
	return false
}

// The first named hero is the best available subject in unstructured fixes.
// Mentions never change ownership of following lines.
func (n patchNames) first(text string) (key, before, after string) {
	for _, pos := range n.re.FindAllStringIndex(text, -1) {
		label := text[pos[0]:pos[1]]
		before, after = text[:pos[0]], text[pos[1]:]
		if label == "美" && !meiBoundary(before, after) {
			continue
		}
		return n.labels[canonical(strings.ReplaceAll(label, "．", "."))], before, after
	}
	return "", "", ""
}

func (n patchNames) heading(text string) (key, ability string) {
	id, before, after := n.first(text)
	if id == "" {
		return "", ""
	}
	const sep = " \t—–-:：·()（）【】[]“”‘’\""
	switch strings.ToLower(strings.Trim(before, sep)) {
	case "", "英雄", "英雄更新", "英雄调整", "重装", "输出", "支援", "5v5", "6v6", "hero updates", "tank", "damage", "support":
	default:
		return "", ""
	}
	rest := strings.Trim(after, sep)
	switch strings.ToLower(rest) {
	case "", "更新", "调整", "重做", "英雄更新", "改动", "平衡性调整", "updates", "update", "changes", "rework":
		return id, ""
	}
	// Keep possessive ability names (e.g. Widowmaker's Kiss) intact.
	if rest == after || strings.HasPrefix(after, "’s") {
		return "", ""
	}
	return id, strings.TrimLeft(after, " \t—–-:：·”’】]\"")
}

var patchAction = regexp.MustCompile(`(?i)修复|修正|纠正|调整|改为|变为|改动|改进|从.+(?:到|至)|上调|下调|提高|提升|降低|减少|增加|缩短|延长|移除|新增|重做|现在|不再|取消|禁用|启用|恢复|生效|[→↑↓]|->|` +
	`\b(?:increased|reduced|decreased|lowered|raised|changed|adjusted|improved|fixed|added|removed|enabled|disabled|now|no longer|reworked|updated|replaced|reverted|restored|rebalanced)\b`)
var patchAmount = regexp.MustCompile(`(?i)[+−-]\d|\d+(?:[.]\d+)?\s*(?:%|点|秒|米|层|发|次|倍|s\b|m\b|seconds?\b|meters?\b|damage\b|health\b)|` +
	`(?:伤害|治疗|冷却|生命值|护甲|弹药|damage|health|cooldown|ammo)\s*[:：]?\s*\d`)
var patchIntro = regexp.MustCompile(`(?i)^(?:设计师|开发者|开发团队|开发人员|本次更新|本次补丁|developer comment|this (?:update|patch)|we['’ ]|welcome )|皮肤|外观|商店|商城|\b(?:skins?|cosmetics?|shop)\b`)

// Changes keeps the first source position of duplicate changes in each
// announcement. A different date, mode, skill or patch has its own scope.
func Changes(h Hero, page patchnotes.Page) []Change {
	out := []Change{}
	names := rosterNames()
	id := names.labels[canonical(h.Key)]
	if id == "" {
		id = names.labels[canonical(h.Name)]
	}
	if id == "" {
		id = names.labels[canonical(h.English)]
	}
	if id == "" {
		return out
	}
	type signature struct {
		note                int
		mode, ability, text string
	}
	seen := make(map[signature]bool)
	for ni, note := range page.Notes {
		for si, section := range note.Sections {
			owner, ability := names.heading(section.Title)
			for li, line := range section.Lines {
				text := strings.TrimSpace(line.Text)
				switch line.Kind {
				case "hero":
					owner, ability = names.heading(text)
					if owner == "" {
						owner = "unknown"
					}
					continue
				case "ability":
					// Legacy bug-fix sections mix group headings and hero
					// names at the same level.
					switch strings.ToLower(text) {
					case "综合", "通用", "英雄", "地图", "游戏模式", "general", "heroes", "maps", "game modes":
						owner, ability = "", ""
						continue
					}
					if hero, skill := names.heading(text); hero != "" {
						owner, ability = hero, skill
					} else {
						ability = text
					}
					continue
				case "bullet", "text", "":
				default:
					continue
				}
				if owner != "" && owner != id || text == "" || patchIntro.MatchString(text) {
					continue
				}
				if owner == "" {
					if hero, _, _ := names.first(text); hero != id {
						continue
					}
				}
				if !patchAction.MatchString(text) && !patchAmount.MatchString(text) {
					continue
				}
				mode := lineMode(section.Mode, text)
				key := signature{ni, mode, strings.ToLower(ability), strings.Join(strings.Fields(text), " ")}
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, Change{
					Date: note.Date, Mode: mode, Ability: ability, Text: line.Text,
					NoteIndex: ni, SectionIndex: si, LineIndex: li,
				})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Change) int { return strings.Compare(b.Date, a.Date) })
	return out
}
