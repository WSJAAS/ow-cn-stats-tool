// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"slices"
	"strconv"
	"strings"

	"ow-cn-stats-tool/internal/dashen"
)

// The first six distinct colors cover both sides in a 6v6 of duos. Keep
// labels even when a custom lobby is larger or players cannot tell colors apart.
var partyColors = [...]struct{ light, dark colorRef }{
	{rgb(0x006756), rgb(0x53e2bf)},
	{rgb(0x6934ba), rgb(0xc7a1ff)},
	{rgb(0x8b5200), rgb(0xffcf61)},
	{rgb(0x2254ae), rgb(0x85b8ff)},
	{rgb(0xa3256c), rgb(0xff94ce)},
	{rgb(0x47670c), rgb(0xb7df70)},
	{rgb(0xaa3c16), rgb(0xff9f78)},
	{rgb(0x00667e), rgb(0x63ddec)},
}

func (c palette) partyColor(group int) colorRef {
	if group < 1 {
		return c.muted
	}
	pair := partyColors[(group-1)%len(partyColors)]
	if c.dark {
		return pair.dark
	}
	return pair.light
}

func partyLabel(p dashen.Participant) string {
	if p.PartyGroup <= 0 {
		return ""
	}
	name := strconv.Itoa(p.PartyGroup)
	if p.PartyGroup <= 26 {
		name = string(rune('A' + p.PartyGroup - 1))
	}
	name += "组"
	if p.PartyPartial {
		name += "*"
	}
	return name
}

func (a scoreAnalysis) partyHint(p dashen.Participant, side scoreSide) string {
	label := partyLabel(p)
	if side.key == a.partySide && slices.Contains(a.party, p.ID) {
		if a.hasMe {
			label += " · 与我开黑"
		} else {
			label += " · 与当前查看的玩家开黑"
		}
	}
	if p.PartyPartial {
		label += " · 关联不完整"
	}
	if names := reportPartyNames(p, side.team); len(names) > 0 {
		label += "\n组排队友 " + strings.Join(names, "、")
	}
	return label
}

func (a scoreAnalysis) hoveredParty(hit string) int {
	prefix, id, ok := strings.Cut(hit, "-")
	if !ok || id == "" || (prefix != "chain" && prefix != "party") {
		return 0
	}
	for _, side := range a.sides {
		for _, p := range side.team {
			if p.ID == id {
				return p.PartyGroup
			}
		}
	}
	return 0
}
