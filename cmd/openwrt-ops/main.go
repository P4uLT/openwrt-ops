package main

import (
	"os"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

func main() {
	root := newRootCmd(manifest.NewLoader().Load, backupaudit.Inventory)
	os.Exit(execute(root, os.Args[1:]))
}
