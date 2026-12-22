// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/dashen"
)

func TestScorePartyStyles(t *testing.T) {
	luminance := func(c colorRef) float64 {
		linear := func(v colorRef) float64 {
			f := float64(v&255) / 255
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c) + 0.7152*linear(c>>8) + 0.0722*linear(c>>16)
	}
	for _, colors := range []palette{lightColors, darkColors} {
		seen := map[colorRef]bool{}
		for group := 1; group <= len(partyColors); group++ {
			ink := colors.partyColor(group)
			if seen[ink] {
				t.Fatal("reused party color", group)
			}
			seen[ink] = true
			for _, bg := range []colorRef{mixMiniColor(colors.surface, ink, 0.12), colors.surface} {
				a, b := luminance(ink), luminance(bg)
				if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < 4.5 {
					t.Errorf("group %d dark=%v contrast %.2f", group, colors.dark, ratio)
				}
			}
		}
	}
	if partyLabel(dashen.Participant{}) != "" || partyLabel(dashen.Participant{PartyGroup: 6}) != "F组" || partyLabel(dashen.Participant{PartyGroup: 1, PartyPartial: true}) != "A组*" {
		t.Fatal("unexpected group labels")
	}
}

func TestWin32PartyColors(t *testing.T) {
	nativeRun(t, nil, mockReports{}, func(a *App) error {
		// Read through the real participant decoder with a synthetic 5v5 match.
		api := dashen.New(auth.Credential{Role: "12345", Token: "fixture"}, mockReports{}, dashen.NewCatalog())
		profile, err := api.Self(t.Context(), false)
		if err != nil {
			return err
		}
		info, err := api.Detail(t.Context(), profile.Player.ID, "10", false)
		if err != nil {
			return err
		}
		info.Team[0].IsMe = true
		u := a.main.(*nativeUI)
		if err := nativeWait(a, "home", func(ui *nativeUI) bool { return ui.edits["query"] != nil }); err != nil {
			return err
		}
		return onUI(a, func() error {
			u.setPlayer(&profile, false)
			u.setDetail(-1, info)
			u.mode = "sport"
			u.notice = "" // Don't cover the scoreboard footer on a test desktop without a tray.
			paint := func() { u.redraw(); user.NewProc("UpdateWindow").Call(a.hwnd) }
			find := func(id string) target {
				for _, h := range u.hits {
					if h.id == id {
						return h
					}
				}
				return target{}
			}
			groups := map[string]string{"12345": "A组*", "45678": "A组*", "40002": "A组*", "40003": "B组", "40004": "B组", "40005": "C组", "40008": "C组", "40006": "D组", "40009": "D组"}
			verify := func() error {
				paint()
				for id, label := range groups {
					h := find("party-" + id)
					if h.w <= 0 || !strings.HasPrefix(h.hint, label) || u.at(h.x+h.w/2, h.y+h.h/2).id != h.id {
						return fmt.Errorf("missing or obscured badge %s for %s", label, id)
					}
				}
				if find("party-40007").w != 0 {
					return errors.New("unlinked participant assigned a group")
				}
				if strings.Contains(find("party-12345").hint, "蓝色信号") || !strings.Contains(find("party-45678").hint, "与我开黑") {
					return errors.New("indirect party was presented as a direct link")
				}
				return nil
			}
			// Keep all ten rows visible when verifying the group mapping.
			r := bounds(a.hwnd)
			resize := func(w, h int32) {
				r.Right = r.Left + scale(w, dpiOf(a.hwnd))
				r.Bottom = r.Top + scale(h, dpiOf(a.hwnd))
				relocate(a.hwnd, r, 0)
			}
			resize(1024, 710)
			for _, theme := range []string{"dark", "light"} {
				a.prefs.Theme = theme
				u.applyTheme()
				if err := verify(); err != nil {
					return err
				}
				if err := nativeShot(u, "parties-"+theme); err != nil {
					return err
				}
			}
			if err := nativeClick(u, "sort-team-finalHit"); err != nil {
				return err
			}
			if err := verify(); err != nil {
				return err
			}
			if find("party-12345").y < find("party-45678").y {
				return errors.New("rows did not sort")
			}
			mark := find("party-40008")
			sendMessage.Call(a.hwnd, 0x200, 0, uintptr(u.px(mark.x+mark.w/2))|uintptr(u.px(mark.y+mark.h/2))<<16)
			paint()
			analysis := analyzeScore(u.detail, u.profile.Player.ID)
			if analysis.hoveredParty(u.hover) != 3 || analysis.hoveredParty("chain-40005") != 3 || analysis.hoveredParty("chain-40007") != 0 {
				return errors.New("wrong hover group")
			}
			if err := nativeShot(u, "parties-focus"); err != nil {
				return err
			}
			u.hover = ""
			u.sortKey = ""
			u.profile.Player.ID = "45678"
			a.prefs.Theme = "dark"
			u.applyTheme()
			resize(720, 520)
			paint()
			for _, id := range []string{"12345", "45678", "40003"} {
				name, badge := find("chain-"+id), find("party-"+id)
				if badge.w == 0 || name.w == 0 || badge.x+badge.w > find("hero-"+id).x || u.at(name.x+4, name.y+4).id != name.id {
					return fmt.Errorf("compact player controls overlap for %s", id)
				}
			}
			return nativeShot(u, "parties-compact")
		})
	})
}
