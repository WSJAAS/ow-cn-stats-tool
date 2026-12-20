// SPDX-License-Identifier: GPL-3.0-only

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAIExplicitOptIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if Load(path).AllowAI || Default().AllowAI {
		t.Fatal("AI access was enabled by default")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("loading missing settings created a file")
	}
	for _, body := range []string{
		`{"theme":"dark","opacity":90}`, `{"allowAI":false}`, `{"allowAI":"true"}`,
		`{"allowAI":true,"allowAI":null}`, `{"allowAI":true,"opacity":300}`,
		`{"allowAI":true,"disableArchive":null}`, `{"allowAI":true,`,
	} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if Load(path).AllowAI {
			t.Fatalf("unexpected archive permission from %q", body)
		}
		if unchanged, err := os.ReadFile(path); err != nil || string(unchanged) != body {
			t.Fatal("settings were rewritten while checking permission")
		}
	}
	p := Default()
	p.AllowAI = true
	p.DisableArchive = true
	if err := Save(path, p); err != nil || Load(path) != p {
		t.Fatal("AI permission did not survive save", err)
	}
	p.AllowAI = false
	if err := Save(path, p); err != nil || Load(path) != p {
		t.Fatal("AI permission was not revoked", err)
	}
}

func TestReadOnlyDirectoryDoesNotCreate(t *testing.T) {
	base := t.TempDir()
	exe := filepath.Join(base, "OWStats-mcp.exe")
	local := filepath.Join(base, "Local")
	if got := readOnlyDirectory(exe, local); got != filepath.Join(local, Product) {
		t.Fatal("wrong per-user archive directory", got)
	}
	if err := os.WriteFile(filepath.Join(base, "portable.flag"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := readOnlyDirectory(exe, local); got != filepath.Join(base, "data") {
		t.Fatal("wrong portable directory", got)
	}
	if entries, err := os.ReadDir(base); err != nil || len(entries) != 1 {
		t.Fatal("read-only resolution created directories or files")
	}
}
