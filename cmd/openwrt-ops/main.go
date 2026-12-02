package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

const usage = "Usage: openwrt-ops validate <manifest.json>\n"

func run(args []string, stdout, stderr io.Writer, load func(string) (map[string]json.RawMessage, error)) int {
	if (len(args) == 1 && args[0] == "--help") ||
		(len(args) == 2 && args[0] == "validate" && args[1] == "--help") {
		io.WriteString(stdout, usage)
		return 0
	}
	if len(args) != 2 || args[0] != "validate" || args[1] == "" || strings.HasPrefix(args[1], "-") {
		io.WriteString(stderr, usage)
		return 2
	}
	if _, err := load(args[1]); err != nil {
		io.WriteString(stderr, "error: cannot validate firmware manifest\n")
		return 1
	}
	io.WriteString(stdout, "Valid public manifest (local contract only; package availability not checked).\n")
	return 0
}

func main() {
	loader := manifest.NewLoader(manifest.DefaultValidator())
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, loader.Load))
}
