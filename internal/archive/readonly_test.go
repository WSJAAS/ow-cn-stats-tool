// SPDX-License-Identifier: GPL-3.0-only

package archive

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

func TestReadOnlyArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文 #100%20 + 档案.db")
	writer := openTest(t, path)
	card := fixture("100")
	card.Player.Name = "Test#1234"
	check(t, writer.SaveSnapshot(card, "sport", []dashen.Match{{ID: "m", Map: "花村"}}, nil))
	reader, err := OpenReadOnly(path)
	check(t, err)
	defer reader.Close()
	list, err := reader.List("Tes")
	check(t, err)
	page, err := reader.Read("100", "sport", "", "花村", 1)
	check(t, err)
	if len(list) != 1 || page.Total != 1 || page.Matches[0].ID != "m" {
		t.Fatal("read-only queries lost the saved report")
	}
	var queryOnly int
	check(t, reader.conn.QueryRow("PRAGMA query_only").Scan(&queryOnly))
	if queryOnly != 1 || reader.Clear() == nil || reader.Delete("100") == nil || reader.SaveProfile(fixture("other")) == nil {
		t.Fatal("reader permitted writes")
	}
	// Even a connection with query_only turned off has no file write access.
	_, err = reader.conn.Exec("PRAGMA query_only=OFF")
	check(t, err)
	if _, err = reader.conn.Exec("UPDATE profiles SET name='changed'"); err == nil {
		t.Fatal("SQLite file was not opened in mode=ro")
	}
	for i := 0; i < 6; i++ {
		card.Player.ID = fmt.Sprint(i)
		check(t, writer.SaveProfile(card))
	}
	for q, n := range map[string]int{"test#1234": 5, "100": 1, "10": 0, "Test#1": 0, "%": 0, "": 0, "' OR 1=1 --": 0} {
		rows, err := reader.FindExact(q)
		check(t, err)
		if len(rows) != n {
			t.Fatalf("%q returned %d matches instead of %d", q, len(rows), n)
		}
	}
}

func TestReadOnlyDoesNotCreateOrInitialize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.db")
	if db, err := OpenReadOnly(path); err == nil {
		db.Close()
		t.Fatal("missing file accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("read-only operation created a file")
	}
	for _, data := range [][]byte{nil, []byte("unrelated file")} {
		check(t, os.WriteFile(path, data, 0600))
		if db, err := OpenReadOnly(path); err == nil {
			db.Close()
			t.Fatal("invalid archive accepted")
		}
		after, err := os.ReadFile(path)
		check(t, err)
		if !bytes.Equal(data, after) {
			t.Fatal("read-only operation changed a file")
		}
	}
	entries, err := os.ReadDir(dir)
	check(t, err)
	if len(entries) != 1 {
		t.Fatal("read-only operation left extra files")
	}
}
