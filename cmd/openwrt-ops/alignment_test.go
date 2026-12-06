package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

func TestGroupedCommands(t *testing.T) {
	for _, tc := range []struct {
		domain, leaf, operand, report string
	}{
		{"firmware", "validate", "-fixture.json", "Valid public manifest"},
		{"backup", "audit", "-fixture.tar.gz", "12 regular files"},
	} {
		t.Run(tc.domain, func(t *testing.T) {
			var want string
			for _, route := range [][]string{{tc.domain, tc.leaf}, {tc.leaf}} {
				var out, stderr bytes.Buffer
				loads, audits := 0, 0
				load := func(path string) (map[string]json.RawMessage, error) {
					loads++
					if tc.domain != "firmware" || path != tc.operand {
						t.Fatalf("unexpected load of %q", path)
					}
					return nil, nil
				}
				audit := func(path string) (backupaudit.Findings, error) {
					audits++
					if tc.domain != "backup" || path != tc.operand {
						t.Fatalf("unexpected audit of %q", path)
					}
					return backupaudit.Findings{RegularFiles: 12}, nil
				}
				if code := runCLI(&out, &stderr, load, audit, append(route, "--", tc.operand)); code != 0 || stderr.Len() != 0 || loads+audits != 1 || !strings.Contains(out.String(), tc.report) {
					t.Fatalf("route=%v exit=%d loads=%d audits=%d stdout=%q stderr=%q", route, code, loads, audits, &out, &stderr)
				}
				if len(route) == 2 {
					want = out.String()
				} else if out.String() != want {
					t.Fatalf("legacy stdout=%q, want %q", &out, want)
				}
			}
		})
	}
}

func TestCLIMalformedFlagValues(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "examples", "rpi4", "manifest.json")
	_, gz := buildSyntheticImage(t)
	imagePath := writeImageFile(t, gz, "fixture.img.gz")
	for _, tc := range []struct {
		name, topic, reason string
		args                []string
	}{
		{"filesystem", "asu prepare", "--filesystem must be a supported selector",
			[]string{"asu", "prepare", "--version-code", "r12345-example", "--filesystem", "fixture-private-selector", manifestPath}},
		{"version code", "asu prepare", "--version-code must be a revision token",
			[]string{"asu", "prepare", "--version-code", "fixture/private-revision", manifestPath}},
		{"image digest", "image verify", "--sha256 must be a 64-digit hexadecimal SHA-256",
			[]string{"image", "verify", "--sha256", "fixture-private-digest", imagePath}},
		{"empty image digest", "image verify", "--sha256 must be a 64-digit hexadecimal SHA-256",
			[]string{"image", "verify", "--sha256=", imagePath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			want := "error: " + tc.reason + "\nRun 'openwrt-ops " + tc.topic + " --help' for usage.\n"
			args := append(tc.args, "--format", "json")
			code := runCLI(&out, &stderr, manifest.NewLoader().Load, noAudit(t), args)
			if code != 2 || out.Len() != 0 || stderr.String() != want {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit 2, empty stdout, stderr=%q", code, &out, &stderr, want)
			}
		})
	}
}

func TestCLIHelpInventory(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := runNetworkCLI(&out, &stderr, &fakeASUNetwork{}, []string{"--help"}); code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, &stderr)
	}
	assertHelp(t, out.String(), stderr.String(), "asu", "backup", "firmware", "image", "migration")
	for _, hidden := range []string{"audit", "validate", "completion"} {
		if strings.Contains(out.String(), "\n  "+hidden+" ") {
			t.Fatalf("root inventory advertises %s", hidden)
		}
	}
	out.Reset()
	if code := runNetworkCLI(&out, &stderr, &fakeASUNetwork{}, []string{"completion", "bash"}); code != 0 || stderr.Len() != 0 || !strings.HasPrefix(out.String(), "# bash completion") {
		t.Fatalf("existing completion: exit=%d bytes=%d stderr=%q", code, out.Len(), &stderr)
	}
}

func TestCLIHelpAndMisuse(t *testing.T) {
	for _, tc := range []struct {
		path, required, effect string
	}{
		{"firmware validate", "MANIFEST", "offline"},
		{"backup audit", "BACKUP", "offline"},
		{"asu prepare", "--version-code CODE", "offline"},
		{"asu submit", "--sha256 APPROVED_SHA256", "single POST"},
		{"asu status", "BUILD_ID", "one GET"},
		{"asu fetch", "--output NEW_FILE", "one artifact download"},
		{"image verify", "IMAGE", "offline"},
		{"migration template", "--backup BACKUP --output NEW_FILE", "offline"},
		{"migration import", "--backup BACKUP --selection FILE --output NEW_FILE", "offline"},
		{"migration plan", "--desired FILE --baseline FILE", "offline"},
		{"validate", "MANIFEST", "offline"},
		{"audit", "BACKUP", "offline"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			for _, args := range [][]string{
				append(strings.Fields(tc.path), "-h"),
				append(strings.Fields(tc.path), "--help"),
				append([]string{"help"}, strings.Fields(tc.path)...),
			} {
				var out, stderr bytes.Buffer
				code := runNetworkCLI(&out, &stderr, &fakeASUNetwork{}, args)
				assertHelp(t, out.String(), stderr.String(), "openwrt-ops "+tc.path+" ", tc.required, tc.effect, "Examples:")
				if code != 0 || strings.Count(out.String(), "  openwrt-ops "+tc.path+" ") != 2 {
					t.Fatalf("exit=%d, want one synopsis and one example; stdout=%q", code, &out)
				}
			}
		})
	}
	id := strings.Repeat("a", 64)
	for _, tc := range []struct {
		args          []string
		reason, topic string
	}{
		{[]string{}, "a subcommand is required", ""},
		{[]string{"fixture-private"}, "unknown command", ""},
		{[]string{"backup", "fixture-private"}, "unknown subcommand", "backup"},
		{[]string{"help", "backup", "fixture-private"}, "unknown help topic", "backup"},
		{[]string{"help", "fixture-private"}, "unknown help topic", ""},
		{[]string{"image", "verify", "--max-expand-mib", "fixture-private"}, "invalid or unknown flag", "image verify"},
		{[]string{"firmware", "validate", "--fixture-private"}, "invalid or unknown flag", "firmware validate"},
		{[]string{"migration", "plan", "--fixture-private"}, "invalid or unknown flag", "migration plan"},
		{[]string{"asu", "prepare", "fixture.json"}, "--version-code is required", "asu prepare"},
		{[]string{"asu", "fetch", id}, "--output is required", "asu fetch"},
		{[]string{"asu", "prepare", "--version-code", "r12345-example", "-o", "-", "fixture.json"}, "--output must name a new file, not -", "asu prepare"},
		{[]string{"asu", "fetch", id, "--output=-"}, "--output must name a new file, not -", "asu fetch"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := runNetworkCLI(&out, &stderr, &fakeASUNetwork{}, tc.args)
			topic := strings.TrimSpace("openwrt-ops " + tc.topic)
			want := "error: " + tc.reason + "\nRun '" + topic + " --help' for usage.\n"
			if code != 2 || out.Len() != 0 || stderr.String() != want {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit 2, empty stdout, stderr=%q", code, &out, &stderr, want)
			}
		})
	}
}
