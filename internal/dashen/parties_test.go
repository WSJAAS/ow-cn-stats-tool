// SPDX-License-Identifier: GPL-3.0-only

package dashen_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

// Exercise the public report client: no fixture supplies a precomputed group.
func TestDetailPartyGroups(t *testing.T) {
	c := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/queryCard"):
			return response(`{"code":0,"data":{"bnetId":"100","customerToken":"fixture","name":"我#1234"}}`)
		case strings.HasSuffix(r.URL.Path, "/queryCountInfo"):
			return response(`{"code":0,"data":{}}`)
		case strings.HasSuffix(r.URL.Path, "/queryMatchInfo"):
			if r.URL.Query().Get("matchId") == "empty" {
				return response(`{"code":0,"data":{"teammateList":[{"bnetId":"100"},{"bnetId":"101"}]}}`)
			}
			return response(`{"code":0,"data":{"teammateList":[
    {"bnetId":"100","name":"同名","friendBnetIds":[100,102,102,999,201,0]},
    {"bnetId":"101","name":"同名","friendBnetIds":[103]},
    {"bnetId":"102","name":"队友","friendBnetIds":[104]},
    {"bnetId":"103","friendBnetIds":["101"]},
    {"bnetId":"104","friendBnetIds":[100]},
    {"bnetId":"105","friendBnetIds":[0,999,202]}],
    "enemyList":[
    {"bnetId":"201","friendBnetIds":[100,202]},
    {"bnetId":"202","friendBnetIds":[203]},
    {"bnetId":"203"},
    {"bnetId":"204"},
    {"bnetId":"205","friendBnetIds":[204]},
    {"bnetId":"0","friendBnetIds":[201]}]}}`)
		}
		t.Fatal("unexpected endpoint")
		return response("{}")
	}), dashen.NewCatalog())
	ctx := t.Context()
	if _, e := c.Self(ctx, false); e != nil {
		t.Fatal(e)
	}
	d, e := c.Detail(ctx, "100", "groups", false)
	if e != nil {
		t.Fatal(e)
	}
	groups := func(team []dashen.Participant) []int {
		var out []int
		for _, p := range team {
			out = append(out, p.PartyGroup)
		}
		return out
	}
	if !slices.Equal(groups(d.Team), []int{1, 2, 1, 2, 1, 0}) || !slices.Equal(groups(d.Enemy), []int{3, 3, 3, 4, 4, 0}) {
		t.Fatal(groups(d.Team), groups(d.Enemy))
	}
	for _, p := range d.Team {
		if p.PartyPartial {
			t.Errorf("complete groups flagged partial: %s", p.ID)
		}
	}
	for i, p := range d.Enemy {
		if p.PartyPartial != (i < 3) {
			t.Errorf("unexpected partial marker: %s", p.ID)
		}
	}
	if !slices.Equal(d.Enemy[0].PartyWith, []string{"202"}) || !slices.Equal(d.Enemy[2].PartyWith, []string{"202"}) {
		t.Fatal("group coloring invented direct links")
	}
	row, err := c.MatchRow(ctx, "201", "groups", false)
	if err != dashen.ErrPlayer || len(row.PartyNames) != 0 {
		t.Fatal("unexpected cross-player access")
	}
	row, err = c.MatchRow(ctx, "100", "groups", false)
	if err != nil || !slices.Equal(row.PartyNames, []string{"队友"}) {
		t.Fatalf("direct list changed: %+v %v", row, err)
	}
	plain, err := c.Detail(ctx, "100", "empty", false)
	if err != nil || !slices.Equal(groups(plain.Team), []int{0, 0}) {
		t.Fatal("groups leaked across games")
	}
}

func TestPartyGroupsSixDuosAndAmbiguousIDs(t *testing.T) {
	const ambiguous = `{"code":0,"data":{"teammateList":[
		{"bnetId":"100","friendBnetIds":[101,102,104,201,0]},
		{"bnetId":"102","friendBnetIds":[103]},{"bnetId":"102","friendBnetIds":[105]},
		{"bnetId":"101"},{"bnetId":"104","friendBnetIds":[100,102]},
		{"bnetId":"105"},{"bnetId":"103"},{"friendBnetIds":[105]}]}}`
	const sixes = `{"code":0,"data":{"teammateList":[
		{"bnetId":"100","friendBnetIds":[103]},{"bnetId":"101"},{"bnetId":"102"},
		{"bnetId":"103"},{"bnetId":"104","friendBnetIds":[101]},{"bnetId":"105","friendBnetIds":[102]}],
		"enemyList":[
		{"bnetId":"200","friendBnetIds":[203]},{"bnetId":"201"},{"bnetId":"202"},
		{"bnetId":"203"},{"bnetId":"204","friendBnetIds":[201]},{"bnetId":"205","friendBnetIds":[202]}]}}`
	c := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/queryCard"):
			return response(`{"code":0,"data":{"bnetId":"100","customerToken":"fixture","name":"我#1234"}}`)
		case strings.HasSuffix(r.URL.Path, "/queryCountInfo"):
			return response(`{"code":0,"data":{}}`)
		case r.URL.Query().Get("matchId") == "six":
			return response(sixes)
		default:
			return response(ambiguous)
		}
	}), dashen.NewCatalog())
	if _, err := c.Self(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	d, err := c.Detail(t.Context(), "100", "six", false)
	if err != nil {
		t.Fatal(err)
	}
	roster := slices.Concat(d.Team, d.Enemy)
	if len(roster) != 12 {
		t.Fatal("missing rows")
	}
	for i, group := range []int{1, 2, 3, 1, 2, 3, 4, 5, 6, 4, 5, 6} {
		if roster[i].PartyGroup != group || roster[i].PartyPartial {
			t.Fatalf("duo at %d: %+v", i, roster[i])
		}
	}
	d, err = c.Detail(t.Context(), "100", "ambiguous", false)
	if err != nil || len(d.Team) != 8 {
		t.Fatal("no test roster", err)
	}
	for i, group := range []int{1, 0, 0, 1, 1, 0, 0, 0} {
		if d.Team[i].PartyGroup != group || d.Team[i].PartyPartial != (group > 0) {
			t.Fatalf("unexpected group at %d: %+v", i, d.Team[i])
		}
	}
}
