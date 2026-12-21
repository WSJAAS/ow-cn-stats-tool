// SPDX-License-Identifier: GPL-3.0-only

package dashen

import "strconv"

const (
	firstSeason      = 15
	lastListedSeason = 26
)

// The empty value follows the server's current season. Explicit season numbers
// remain pinned, even when the corresponding season leaves the current slot.
func ValidSeason(s string) bool {
	if s == "" {
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= firstSeason && n <= 999 && strconv.Itoa(n) == s
}

func SeasonLabel(s string) string {
	if s == "" {
		return "本赛季"
	}
	return "S" + s
}

// Seasons lists known choices. Future seasons can be entered by number without
// guessing their launch dates or requiring an application update.
func Seasons() []string {
	choices := []string{""}
	for n := lastListedSeason; n >= firstSeason; n-- {
		choices = append(choices, strconv.Itoa(n))
	}
	return choices
}
