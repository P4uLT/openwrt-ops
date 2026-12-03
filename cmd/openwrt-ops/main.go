package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

const usage = "Usage: openwrt-ops validate <manifest.json>\n       openwrt-ops audit [--json] <backup.tar.gz>\n"

const (
	validateSuccess = "Valid public manifest (local contract only; package availability not checked).\n"
	validateFailure = "error: cannot validate firmware manifest\n"
	auditFailure    = "error: cannot audit backup archive\n"
)

func run(args []string, stdout, stderr io.Writer, load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error)) int {
	switch {
	case len(args) == 1 && args[0] == "--help":
		io.WriteString(stdout, usage)
		return 0
	case len(args) > 0 && args[0] == "validate":
		return runValidate(args[1:], stdout, stderr, load)
	case len(args) > 0 && args[0] == "audit":
		return runAudit(args[1:], stdout, stderr, audit)
	default:
		io.WriteString(stderr, usage)
		return 2
	}
}

func runValidate(rest []string, stdout, stderr io.Writer, load func(string) (map[string]json.RawMessage, error)) int {
	if len(rest) == 1 && rest[0] == "--help" {
		io.WriteString(stdout, usage)
		return 0
	}
	if len(rest) != 1 || rest[0] == "" || strings.HasPrefix(rest[0], "-") {
		io.WriteString(stderr, usage)
		return 2
	}
	if _, err := load(rest[0]); err != nil {
		io.WriteString(stderr, validateFailure)
		return 1
	}
	io.WriteString(stdout, validateSuccess)
	return 0
}

func runAudit(rest []string, stdout, stderr io.Writer, audit func(string) (backupaudit.Findings, error)) int {
	if len(rest) == 1 && rest[0] == "--help" {
		io.WriteString(stdout, usage)
		return 0
	}
	jsonOut := false
	var path string
	switch {
	case len(rest) == 1:
		path = rest[0]
	case len(rest) == 2 && rest[0] == "--json":
		jsonOut, path = true, rest[1]
	default:
		io.WriteString(stderr, usage)
		return 2
	}
	if path == "" || strings.HasPrefix(path, "-") {
		io.WriteString(stderr, usage)
		return 2
	}

	findings, err := audit(path)
	if err != nil {
		if jsonOut {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if encErr := enc.Encode(struct {
				Error string `json:"error"`
			}{auditError}); encErr != nil {
				io.WriteString(stderr, auditFailure)
			}
			return 1
		}
		io.WriteString(stderr, auditFailure)
		return 1
	}

	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(findings); err != nil {
			io.WriteString(stderr, auditFailure)
			return 1
		}
		return 0
	}
	renderAudit(stdout, path, findings)
	return 0
}

const auditError = "cannot audit backup archive"

func renderAudit(stdout io.Writer, path string, f backupaudit.Findings) {
	fmt.Fprintf(stdout, "Audited %s: %d regular files, %d config files, %d DHCP sections.\n", strconv.Quote(path), f.RegularFiles, len(f.ConfigFiles), f.DhcpSections)
	for _, s := range f.Sensitive {
		fmt.Fprintf(stdout, "Sensitive: %s\n", strconv.Quote(s))
	}
	for _, link := range f.Symlinks {
		fmt.Fprintf(stdout, "Symlink: %s\n", strconv.Quote(link))
	}
	for _, a := range f.Anomalies {
		fmt.Fprintf(stdout, "Anomaly: %s\n", strconv.Quote(a))
	}
}

func main() {
	load := manifest.NewLoader(manifest.DefaultValidator()).Load
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, load, backupaudit.Inventory))
}
