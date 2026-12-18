package desktop

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/store"
	"path/filepath"
	"runtime"
	"strings"
)

// Diagnose never opens an account, navigates a website or prints user data.
// All probes use the same executable, current user and data volume as the GUI.
func Diagnose() int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path, err := config.Directory()
	if err != nil {
		fmt.Fprintln(os.Stderr, "data-directory", err)
		return 1
	}
	root, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	fmt.Fprintf(os.Stderr, "data: %q, windows-local: %q, matches-known-folder: %v\n", path, root, strings.EqualFold(path, filepath.Join(root, config.Product)))
	probe, err := os.CreateTemp(path, ".probe-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot create probe", err)
		return 2
	}
	name := probe.Name()
	defer os.Remove(name)
	_, err = probe.WriteString("ok")
	probe.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot write probe", err)
		return 3
	}
	index := name + ".db"
	defer os.Remove(index)
	db, err := store.Open(index)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sqlite", err)
		return 4
	}
	db.Close()
	fmt.Fprintln(os.Stderr, "write and sqlite: ok")
	return 0
}
