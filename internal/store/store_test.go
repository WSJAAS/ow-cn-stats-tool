package store_test

import (
	"os"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/store"
	"path/filepath"
	"testing"
)

func TestRememberAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "战绩.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Remember([]store.Player{{ID: "9007199254740993", Name: "星河#1200"}, {ID: "999", Name: "星河#1201"}}, false); err != nil {
		t.Fatal(err)
	}
	if err = db.Remember([]store.Player{{ID: "9007199254740993", Name: "星河#1200"}}, true); err != nil {
		t.Fatal(err)
	}
	if err = db.Annotate("9007199254740993", "蓝队_主坦%", true); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for q, n := range map[string]int{"星河": 2, "9007199254740993": 1, "主坦": 1, "%": 1, "_": 1, "敌方": 0} {
		rows, e := db.Find(q)
		if e != nil || len(rows) != n || n > 0 && !rows[0].Favorite {
			t.Errorf("%s: %+v %v", q, rows, e)
		}
	}
	if err = db.ClearHistory(""); err != nil {
		t.Fatal(err)
	}
	list, e := db.Library()
	if e != nil || len(list.History) != 0 || len(list.Favorites) != 1 || list.Favorites[0].Note != "蓝队_主坦%" {
		t.Fatalf("%+v %v", list, e)
	}
	if err = db.ClearAll(); err != nil {
		t.Fatal(err)
	}
	if rows, e := db.Find("星河"); e != nil || len(rows) != 0 {
		t.Fatal("未清空本地索引")
	}
}

func TestDesktopIndex(t *testing.T) {
	if os.Getenv("OW_TEST_PATH") != "1" {
		t.Skip("仅当前本机发布验收")
	}
	dir, e := config.Directory()
	if e != nil {
		t.Fatal(e)
	}
	db, e := store.Open(filepath.Join(dir, "stats.db"))
	if e != nil {
		t.Fatalf("数据库初始打开失败 %T %v", e, e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
}

func TestBrokenIndexLeavesOriginalUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stats.db")
	const initial = "unrecognized existing database"
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	db, issue, err := store.OpenDesktop(dir)
	if err != nil || db == nil || issue == "" {
		t.Fatal("损坏索引应明确提示临时模式", issue, err)
	}
	defer db.Close()
	if err = db.Remember([]store.Player{{ID: "22", Name: "雨点#5555"}}, true); err != nil {
		t.Fatal(err)
	}
	if result, e := db.Find("雨点"); e != nil || len(result) != 1 {
		t.Fatal("临时会话无法搜索", e)
	}
	raw, e := os.ReadFile(path)
	if e != nil || string(raw) != initial {
		t.Fatal("原文件被覆盖", e)
	}
}

func TestSharedMatchesAreScopedByOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "players.db")
	s, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	players := []store.Player{{ID: "1", Name: "本人#1111"}, {ID: "2", Name: "PEER#2222"}}
	if s.Remember(players, false) != nil || s.RememberMatch("1", "match-a", players) != nil {
		t.Fatal("写入失败")
	}
	s.Close()
	s, e = store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.ExactID("peer#2222") != "2" || s.SharedMatch("1", "2") != "match-a" || s.SharedMatch("3", "2") != "" || s.SharedMatch("1", "1") != "" {
		t.Error("跨账号复用或索引丢失")
	}
	if s.ClearAll() != nil || s.SharedMatch("1", "2") != "" {
		t.Error("清除时保留了对局编号")
	}
}
