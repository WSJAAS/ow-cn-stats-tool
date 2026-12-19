//go:build windows

// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"ow-cn-stats-tool/internal/desktop"
	"ow-cn-stats-tool/web"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--diagnose" {
		os.Exit(desktop.Diagnose())
	}
	desktop.Launch(web.Files, len(os.Args) == 2 && os.Args[1] == "--check-login")
}
