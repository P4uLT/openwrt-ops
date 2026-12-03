package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

// version is the version reported by --version. The static build stamps
// it with git describe output via -ldflags -X main.version.
var version = "dev"

func main() {
	// Cancellation reaches the network commands as SIGINT/SIGTERM: an
	// in-flight ASU request must stop, never continue or retry.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root := newRootCmd(manifest.NewLoader().Load, backupaudit.Inventory)
	root.SetContext(ctx)
	os.Exit(execute(root, os.Args[1:]))
}
