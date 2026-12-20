// SPDX-License-Identifier: GPL-3.0-only

package aimcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

func TestFraming(t *testing.T) {
	messages := []string{
		`{`, `[]`, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"tools","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"delete"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"unknown"}`,
		`{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}`,
		strings.Repeat("x", 64<<10),
	}
	var out bytes.Buffer
	dir := t.TempDir()
	if err := Serve(dir, strings.NewReader(strings.Join(messages, "\n")), &out); err != nil {
		t.Fatal(err)
	}
	want := []string{`"code":-32700`, `"code":-32600`, `"code":-32002`, `"protocolVersion":"2025-06-18"`, `"id":"tools"`, `"code":-32602`, `"code":-32601`, `"id":9007199254740993`, `"code":-32600`}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != len(want) {
		t.Fatalf("unexpected replies %v", lines)
	}
	for i, line := range lines {
		if !json.Valid([]byte(line)) || !strings.Contains(line, want[i]) {
			t.Errorf("reply %d: %s", i, line)
		}
	}
	if strings.Count(lines[4], `"readOnlyHint":true`) != 2 || !strings.Contains(lines[4], "search_players") || !strings.Contains(lines[4], "read_matches") {
		t.Fatal(lines[4])
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Errorf("side effects %v, %v", files, err)
	}
}

func TestDiscovery(t *testing.T) {
	s := session{dir: t.TempDir()}
	for _, m := range []string{"server/discover", "tools/list", "ping"} {
		req := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`, m)
		result, _ := s.handle([]byte(req))["result"].(object)
		if result["resultType"] != "complete" {
			t.Fatal(m, result)
		}
	}
	reply := s.handle([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"unsupported"}}}`))
	if reply["error"].(object)["code"] != -32022 {
		t.Fatal(reply)
	}
}

func TestArchiveTools(t *testing.T) {
	dir := t.TempDir()
	s := session{dir: dir, initialized: true}
	settings := filepath.Join(dir, "settings.json")
	path := filepath.Join(dir, "profiles.db")
	call := func(name, params string, fail bool) string {
		t.Helper()
		req := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, params)
		result := s.handle([]byte(req))["result"].(object)
		text := result["content"].([]object)[0]["text"].(string)
		if result["isError"] != fail || strings.Contains(text, dir) || strings.Contains(text, "PRIVATE") || !fail && !json.Valid([]byte(text)) {
			t.Fatalf("%s %s: %v", name, params, result)
		}
		return text
	}
	const find = `{"query":"航线#12345"}`
	call("search_players", find, true)
	prefs := config.Default()
	prefs.AllowAI = true
	if err := config.Save(settings, prefs); err != nil {
		t.Fatal(err)
	}
	call("search_players", find, true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("missing archive was created")
	}
	db, err := archive.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := dashen.Profile{Player: store.Player{ID: "12345", Name: "航线#12345", Note: "PRIVATE"}, Icon: "PRIVATE"}
	var matches []dashen.Match
	for i := 1; i <= 21; i++ {
		matches = append(matches, dashen.Match{ID: fmt.Sprintf("sport-%d", i), Begin: fmt.Sprint(i), Map: "漓江塔", RoleType: "tank", Stats: dashen.Stats{Kill: "0", Hero: "莱因哈特"}})
	}
	if err := db.SaveSnapshot(p, "sport", matches, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveMatches(p.Player.ID, "leisure", []dashen.Match{{ID: "rec", RoleType: "healer"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveRow(p.Player.ID, "rec", dashen.RowStats{PartyNames: []string{"PRIVATE"}}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, params := range []string{find, `{"query":"12345"}`} {
		if text := call("search_players", params, false); !strings.Contains(text, `"matchCount":22`) {
			t.Fatal(text)
		}
	}
	if text := call("search_players", `{"query":"航线"}`, false); text != `{"players":[]}` {
		t.Fatal(text)
	}
	page := call("read_matches", `{"playerId":"12345","mode":"sport","role":"tank","query":"漓江","page":2}`, false)
	if !strings.Contains(page, `"total":21`) || !strings.Contains(page, `"kill":"0"`) || strings.Count(page, `"id":"sport-`) != 1 || !strings.Contains(page, `"id":"sport-1"`) {
		t.Fatal(page)
	}
	page = call("read_matches", `{"playerId":"12345","mode":"leisure","role":"healer"}`, false)
	if strings.Contains(page, "sport-") || !strings.Contains(page, `"partyCount":1`) {
		t.Fatal(page)
	}
	for _, params := range []string{`{}`, `{"query":" "}`, `{"query":"x","sql":"SELECT *"}`, `{"query":"x","path":"elsewhere"}`} {
		call("search_players", params, true)
	}
	for _, params := range []string{`{}`, `{"playerId":"9"}`, `{"playerId":"../"}`, `{"playerId":"12345","page":0}`, `{"playerId":"12345","page":1.5}`, `{"playerId":"12345","role":"all"}`, `{"playerId":"12345","mode":"*"}`} {
		call("read_matches", params, true)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("archive changed", err)
	}
	prefs.AllowAI = false
	if err := config.Save(settings, prefs); err != nil {
		t.Fatal(err)
	}
	call("read_matches", `{"playerId":"12345"}`, true)
	if err := os.WriteFile(settings, []byte(`{"allowAI":true,`), 0600); err != nil {
		t.Fatal(err)
	}
	call("search_players", find, true)
}
