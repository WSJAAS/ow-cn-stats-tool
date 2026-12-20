// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/store"
)

// The production PE uses the Windows GUI subsystem. Exercise its redirected
// pipes in an isolated portable directory, including a live permission change.
func TestMCPPipes(t *testing.T) {
	if os.Getenv("OW_TEST_MCP") != "1" {
		t.Skip("set OW_TEST_MCP=1 to build and test a temporary Windows GUI binary")
	}
	root := t.TempDir()
	exe := filepath.Join(root, "OWStats.exe")
	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags=-H=windowsgui", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", out, err)
	}
	if err := os.WriteFile(filepath.Join(root, "portable.flag"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := archive.Open(filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveProfile(dashen.Profile{Player: store.Player{ID: "1234", Name: "临时档案#54321"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--mcp")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+root)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if cmd.ProcessState == nil {
			cancel()
			cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(out)
	check := func(req, want string) {
		t.Helper()
		if _, err := fmt.Fprintln(in, req); err != nil {
			t.Fatal(err)
		}
		if !lines.Scan() || !json.Valid(lines.Bytes()) || !strings.Contains(lines.Text(), want) {
			t.Fatalf("expected %q, got %q (pipe %v, context %v)", want, lines.Text(), lines.Err(), ctx.Err())
		}
	}
	check(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`, "2025-11-25")
	if _, err := fmt.Fprintln(in, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); err != nil {
		t.Fatal(err)
	}
	check(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "read_matches")
	for i, allow := range []bool{false, true, false} {
		if i > 0 {
			p := config.Default()
			p.AllowAI = allow
			if err := config.Save(filepath.Join(dir, "settings.json"), p); err != nil {
				t.Fatal(err)
			}
		}
		want := "未授权"
		if allow {
			want = "临时档案#54321"
		}
		check(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"read_matches","arguments":{"playerId":"1234"}}}`, 3+i), want)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if lines.Scan() || lines.Err() != nil {
		t.Fatal("unexpected stdout or pipe failure", lines.Text(), lines.Err())
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal("unexpected data files", entries, err)
	}
}
