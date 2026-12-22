//go:build windows

// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"slices"

	"ow-cn-stats-tool/internal/aimcp"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/desktop"
)

func main() {
	if slices.Contains(os.Args[1:], "--mcp") {
		if len(os.Args) != 2 {
			os.Exit(2)
		}
		dir, err := config.ReadOnlyDirectory()
		if err != nil || aimcp.Serve(dir, os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--diagnose" {
		os.Exit(desktop.Diagnose())
	}
	desktop.Launch(len(os.Args) == 2 && os.Args[1] == "--check-login", len(os.Args) == 2 && os.Args[1] == "--debug")
}
