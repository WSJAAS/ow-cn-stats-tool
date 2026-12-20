package desktop

import (
	"strings"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/dashen"
)

func TestMiniMotionRetargetAndSettle(t *testing.T) {
	t0 := time.Unix(10, 0)
	var m miniMotion
	a := miniScene{player: "a", mode: "sport", role: "tank"}
	b := miniScene{player: "a", mode: "leisure", role: "dps"}
	m.frame(t0, a, true)
	start := t0.Add(time.Second)
	first, _ := m.frame(start, b, true)
	half := start.Add(miniTransition / 2)
	mid, running := m.frame(half, b, true)
	if !running || first.slider != 0 || mid.slider <= .5 || mid.slider >= 1 || mid.reveal <= .5 || mid.reveal >= 1 || mid.highlight[1] != mid.slider {
		t.Fatal("missing ease-out", first, mid)
	}
	reverse, _ := m.frame(half, a, true)
	if reverse.slider != mid.slider || reverse.highlight != mid.highlight {
		t.Fatal("interrupted transition jumped")
	}
	end, running := m.frame(half.Add(miniTransition), a, true)
	if running || end.slider != 0 || end.highlight != [3]float64{1, 0, 0} || end.reveal != 1 {
		t.Fatal("animation did not settle", end)
	}
	instant, running := m.frame(half.Add(time.Second), b, false)
	if running || instant.slider != 1 || instant.reveal != 1 || instant.highlight[1] != 1 {
		t.Fatal("reduced motion ignored")
	}
}

func TestMiniDataAppearsImmediately(t *testing.T) {
	var m miniMotion
	t0 := time.Unix(20, 0)
	scene := miniScene{player: "one", mode: "sport"}
	for i := 0; i < 3; i++ {
		scene.matches[i] = "new"
		f, _ := m.frame(t0.Add(time.Duration(i)*time.Second), scene, true)
		if f.reveal != 1 {
			t.Fatal("data arrival faded available text")
		}
	}
}

func TestMiniSummaryModeAndRole(t *testing.T) {
	u := nativeUI{}
	profile := reportProfile("p")
	profile.Player.Name = "北港夜航#12567"
	profile.Roles = []dashen.Role{{Key: "tank", Current: "钻石 2", Peak: "大师 5"}, {Key: "dps", Current: "黄金 3"}}
	u.setPlayer(profile, false)
	rows := []dashen.Match{
		{ID: "a", RoleType: "tank", Map: "甲", Result: "胜", Stats: dashen.Stats{Kill: "0", Assist: "5", Death: "0", Rank: "白金 1"}},
		{ID: "b", RoleType: "healer", Map: "乙", Result: "负"},
		{ID: "c", RoleType: "tank", Map: "丙", Result: "平"},
		{ID: "d", RoleType: "tank", Map: "丁", Result: "胜"},
	}
	u.setMatches("sport", 1, rows)
	all := u.miniSummary()
	if strings.Contains(all, "丁") || !strings.Contains(all, "胜率 33%  KDA 5.00") || !strings.Contains(all, "钻石 2") || !strings.Contains(all, "黄金 3") {
		t.Fatal(all)
	}
	u.miniRole = "tank"
	tank := u.miniSummary()
	if !strings.Contains(tank, "丁") || strings.Contains(tank, "乙") || strings.Contains(tank, "黄金 3") || !strings.Contains(tank, "胜率 67%") {
		t.Fatal(tank)
	}
	u.setMatches("leisure", 1, rows[:1])
	leisure := u.miniSummary()
	card, hint := u.miniRoleText(0)
	view := leisure + card + hint + miniMatchHint(rows[0], "leisure")
	if strings.Contains(view, "钻石") || strings.Contains(view, "白金") || strings.Contains(view, "竞技") || !strings.Contains(leisure, "近1场") || card != "100%" {
		t.Fatal(view)
	}
	u.miniRole = "healer"
	if u.miniSummary() != "" {
		t.Fatal("missing role used unrelated results")
	}
	u.miniRole = ""
	u.beginList(matchTarget{"sport", 1})
	if u.miniSummary() != "" {
		t.Fatal("copied old data while changing mode")
	}
}
