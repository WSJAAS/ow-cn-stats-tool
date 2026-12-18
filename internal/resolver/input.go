// Package resolver separates complete BattleTags from strictly local searches.
package resolver

import (
	"errors"
	"regexp"
	"strings"
)

type Query struct {
	Tags  []string
	Local string
}

var tag = regexp.MustCompile(`([\pL\pM\pN_·-]{1,32})[\s　]*#[\s　]*([0-9]+)`)

func Parse(input string) (Query, error) {
	var q Query
	bad := errors.New("请检查战网昵称和 # 后的 3 至 8 位编号")
	if len(input) > 4096 {
		return q, errors.New("输入过长，请只粘贴战网名称")
	}
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '＃':
			return '#'
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r >= 0x200b && r <= 0x200f || r == 0xfeff || r == 0x2060:
			return -1
		}
		return r
	}, input))
	if !strings.Contains(s, "#") {
		q.Local = s
		return q, nil
	}
	seen := map[string]bool{}
	for _, m := range tag.FindAllStringSubmatch(s, -1) {
		if len(m[2]) < 3 || len(m[2]) > 8 {
			continue
		}
		name := m[1] + "#" + m[2]
		if key := strings.ToLower(name); !seen[key] {
			q.Tags = append(q.Tags, name)
			seen[key] = true
		}
	}
	if len(q.Tags) == 0 {
		return q, bad
	}
	return q, nil
}
