// SPDX-License-Identifier: GPL-3.0-only

// Package knowledge reconciles public game facts. Its inputs do not include
// a player profile, game session, user-entered search text or account tokens.
package knowledge

type Hero struct {
	Key, Name, English, Role, QID, Birthday, Revision string
}

type Stats struct {
	Role, Subrole                   string
	Health, Armor, Shields, Total   *int
	Abilities, Minor, Major, Powers []Skill
}

type Skill struct {
	Name, Description string
}

type WorkshopHero struct {
	English, Role, Subrole, Birthday, Release string
	Age                                       *int
	Stadium                                   *bool
}
