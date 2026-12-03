package main

import (
	"os"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

// version is the version reported by --version. The static build stamps
// it with git describe output via -ldflags -X main.version.
var version = "dev"

func main() {
	root := newRootCmd(manifest.NewLoader().Load, backupaudit.Inventory)
	os.Exit(execute(root, os.Args[1:]))
}
