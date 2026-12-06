package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/asu"
	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

// noAudit and noLoad fail the test if invoked: each command must run only
// its own dependency.
func noAudit(t *testing.T) func(string) (backupaudit.Findings, error) {
	t.Helper()
	return func(string) (backupaudit.Findings, error) {
		t.Fatal("audit must not run")
		return backupaudit.Findings{}, nil
	}
}

func noLoad(t *testing.T) func(string) (map[string]json.RawMessage, error) {
	t.Helper()
	return func(string) (map[string]json.RawMessage, error) {
		t.Fatal("load must not run")
		return nil, nil
	}
}

// runCLI drives the cobra surface exactly the way main does, with the
// writers the tests capture.
func runCLI(stdout, stderr io.Writer, load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error), args []string) int {
	if args == nil {
		args = []string{}
	}
	root := newRootCmd(load, audit)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return execute(root, args)
}

// assertUsage checks the streams; TestCLIHelpAndMisuse pins exact hints.
func assertUsage(t *testing.T, stdout, stderr string) {
	t.Helper()
	if stdout != "" {
		t.Fatalf("usage error must not write stdout, got %q", stdout)
	}
	if stderr == "" {
		t.Fatal("expected usage on stderr, got none")
	}
	if !strings.HasPrefix(stderr, "error: ") || !strings.Contains(stderr, "\nRun 'openwrt-ops") || !strings.HasSuffix(stderr, " --help' for usage.\n") {
		t.Fatalf("expected a fixed diagnostic and help hint, got %q", stderr)
	}
}

// assertHelp pins generated help: non-empty, on stdout, naming the given
// command words. Wording may differ; names and placement may not.
func assertHelp(t *testing.T, stdout, stderr string, names ...string) {
	t.Helper()
	if stderr != "" {
		t.Fatalf("help must not write stderr, got %q", stderr)
	}
	if stdout == "" {
		t.Fatal("expected help on stdout, got none")
	}
	for _, name := range names {
		if !strings.Contains(stdout, name) {
			t.Fatalf("help on stdout must name %q, got %q", name, stdout)
		}
	}
}

func TestRunValidate(t *testing.T) {
	const success = "Valid public manifest (local contract only; package availability not checked).\n"
	const failure = "error: cannot validate firmware manifest\n"
	for _, tc := range []struct {
		name    string
		args    []string
		path    string
		loadErr error
		code    int
		out     string   // exact stdout
		err     string   // exact stderr
		usage   bool     // usage error: assertUsage
		help    []string // help output: assertHelp with these names
	}{
		{name: "valid", args: []string{"firmware", "validate", "input.json"}, path: "input.json", out: success},
		{name: "missing file", args: []string{"firmware", "validate", "missing.json"}, path: "missing.json", loadErr: os.ErrNotExist, code: 1, err: failure},
		{name: "rejected manifest", args: []string{"firmware", "validate", "input.json"}, path: "input.json", loadErr: errors.New("synthetic private value"), code: 1, err: failure},
		{name: "no command", code: 2, usage: true},
		{name: "unknown command", args: []string{"other"}, code: 2, usage: true},
		{name: "unknown option", args: []string{"firmware", "validate", "--unknown"}, code: 2, usage: true},
		{name: "missing path", args: []string{"firmware", "validate"}, code: 2, usage: true},
		{name: "empty path", args: []string{"firmware", "validate", ""}, code: 2, usage: true},
		{name: "extra argument", args: []string{"firmware", "validate", "input.json", "extra"}, code: 2, usage: true},
		{name: "global help", args: []string{"--help"}, help: []string{"firmware", "backup"}},
		{name: "validate help", args: []string{"firmware", "validate", "--help"}, help: []string{"validate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			calls := 0
			load := func(path string) (map[string]json.RawMessage, error) {
				calls++
				if tc.path == "" || path != tc.path {
					t.Fatalf("unexpected loader path %q", path)
				}
				return nil, tc.loadErr
			}
			wantCalls := 0
			if tc.path != "" {
				wantCalls = 1
			}
			code := runCLI(&stdout, &stderr, load, noAudit(t), tc.args)
			if code != tc.code || calls != wantCalls {
				t.Fatalf("exit=%d calls=%d", code, calls)
			}
			switch {
			case tc.usage:
				assertUsage(t, stdout.String(), stderr.String())
			case tc.help != nil:
				assertHelp(t, stdout.String(), stderr.String(), tc.help...)
			default:
				if stdout.String() != tc.out || stderr.String() != tc.err {
					t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
				}
			}
		})
	}
	t.Run("malformed file with real loader", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "input.json")
		if err := os.WriteFile(path, []byte(`{"profile":"synthetic private value",}`), 0600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		load := manifest.NewLoader().Load
		if code := runCLI(&stdout, &stderr, load, noAudit(t), []string{"firmware", "validate", path}); code != 1 || stdout.Len() != 0 || stderr.String() != "error: cannot validate firmware manifest\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
}

// TestRunVersion pins the root's version surface: --version exits 0 and
// prints a non-empty line naming the command and the in-code default.
func TestRunVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "long flag", args: []string{"--version"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), tc.args)
			if code != 0 {
				t.Fatalf("exit=%d stderr=%q", code, stderr.String())
			}
			out := stdout.String()
			if out == "" {
				t.Fatal("expected version output on stdout, got none")
			}
			for _, want := range []string{"openwrt-ops", "version", "dev"} {
				if !strings.Contains(out, want) {
					t.Fatalf("version output must contain %q, got %q", want, out)
				}
			}
		})
	}
}

func testFindings() backupaudit.Findings {
	return backupaudit.Findings{
		RegularFiles: 10,
		ConfigFiles: []backupaudit.ConfigFile{
			{Name: "etc/config/dhcp", Size: 56, Sections: 3},
			{Name: "etc/config/firewall", Size: 28, Sections: 2},
			{Name: "etc/config/network", Size: 60, Sections: 3},
			{Name: "etc/config/system", Size: 14, Sections: 1},
			{Name: "etc/config/wireless", Size: 37, Sections: 2},
		},
		DhcpSections: 3,
		Sensitive: []string{
			"etc/config/wireless",
			"etc/dropbear/dropbear",
			"etc/rc.local",
			"etc/shadow",
		},
		Anomalies: []string{"var/log/foo"},
		Symlinks:  []string{"etc/board-link"},
	}
}

func assertJSONFindings(t *testing.T, stdout string) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(stdout), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	wantKeys := map[string]bool{"regular_files": true, "config_files": true, "dhcp_sections": true, "sensitive": true, "anomalies": true, "symlinks": true}
	if len(m) != len(wantKeys) {
		t.Fatalf("want exactly %d keys, got %v", len(wantKeys), m)
	}
	for k := range wantKeys {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing key %q in %v", k, m)
		}
	}
	if m["regular_files"] != float64(10) || m["dhcp_sections"] != float64(3) {
		t.Fatalf("wrong counts: %v", m)
	}
	wantConfigs := []any{
		map[string]any{"name": "etc/config/dhcp", "size": float64(56), "sections": float64(3)},
		map[string]any{"name": "etc/config/firewall", "size": float64(28), "sections": float64(2)},
		map[string]any{"name": "etc/config/network", "size": float64(60), "sections": float64(3)},
		map[string]any{"name": "etc/config/system", "size": float64(14), "sections": float64(1)},
		map[string]any{"name": "etc/config/wireless", "size": float64(37), "sections": float64(2)},
	}
	if !reflect.DeepEqual(m["config_files"], wantConfigs) {
		t.Fatalf("wrong config files: %v", m["config_files"])
	}
	if !reflectDeepEqualStrings(m["sensitive"], []string{"etc/config/wireless", "etc/dropbear/dropbear", "etc/rc.local", "etc/shadow"}) {
		t.Fatalf("wrong sensitive list: %v", m["sensitive"])
	}
	if !reflectDeepEqualStrings(m["anomalies"], []string{"var/log/foo"}) {
		t.Fatalf("wrong anomalies list: %v", m["anomalies"])
	}
	if !reflectDeepEqualStrings(m["symlinks"], []string{"etc/board-link"}) {
		t.Fatalf("wrong symlink list: %v", m["symlinks"])
	}
}

func reflectDeepEqualStrings(got any, want []string) bool {
	list, ok := got.([]any)
	if !ok || len(list) != len(want) {
		return false
	}
	for i, w := range want {
		if list[i] != any(w) {
			return false
		}
	}
	return true
}

func TestRunAudit(t *testing.T) {
	const header = "Audited \"backup.tar.gz\": 10 regular files, 5 config files, 3 DHCP sections.\n"
	const failure = "error: cannot audit backup archive\n"

	escapedFindings := testFindings()
	escapedFindings.Sensitive = []string{"etc/dropbear/\x1b\nroot"}
	escapedFindings.Anomalies = []string{}
	escapedFindings.Symlinks = []string{}
	escapedLinkFindings := testFindings()
	escapedLinkFindings.Sensitive = []string{}
	escapedLinkFindings.Anomalies = []string{}
	escapedLinkFindings.Symlinks = []string{"etc/\x1b\nlink"}

	for _, tc := range []struct {
		name     string
		args     []string
		path     string
		reject   bool
		findings *backupaudit.Findings
		code     int
		out      string   // exact stdout
		err      string   // exact stderr
		usage    bool     // usage error: assertUsage
		help     []string // help output: assertHelp with these names
		check    func(t *testing.T, stdout string)
	}{
		{
			name: "human success",
			args: []string{"backup", "audit", "backup.tar.gz"}, path: "backup.tar.gz",
			out: header + `Sensitive: "etc/config/wireless"` + "\n" + `Sensitive: "etc/dropbear/dropbear"` + "\n" + `Sensitive: "etc/rc.local"` + "\n" + `Sensitive: "etc/shadow"` + "\n" + `Symlink: "etc/board-link"` + "\n" + `Anomaly: "var/log/foo"` + "\n",
		},
		{
			name: "json success",
			args: []string{"audit", "--json", "backup.tar.gz"}, path: "backup.tar.gz",
			check: assertJSONFindings,
		},
		{
			name: "escaped sensitive path",
			args: []string{"backup", "audit", "backup.tar.gz"}, path: "backup.tar.gz",
			findings: &escapedFindings,
			out:      header + `Sensitive: "etc/dropbear/\x1b\nroot"` + "\n",
		},
		{
			name: "escaped symlink path",
			args: []string{"backup", "audit", "backup.tar.gz"}, path: "backup.tar.gz",
			findings: &escapedLinkFindings,
			out:      header + `Symlink: "etc/\x1b\nlink"` + "\n",
		},
		{
			name: "escaped archive argument",
			args: []string{"backup", "audit", "backup\n\x1b.tar.gz"}, path: "backup\n\x1b.tar.gz",
			findings: &backupaudit.Findings{ConfigFiles: []backupaudit.ConfigFile{}, Sensitive: []string{}, Anomalies: []string{}, Symlinks: []string{}},
			out:      `Audited "backup\n\x1b.tar.gz": 0 regular files, 0 config files, 0 DHCP sections.` + "\n",
		},
		{
			name: "json escaped sensitive path",
			args: []string{"backup", "audit", "--format", "json", "backup.tar.gz"}, path: "backup.tar.gz",
			findings: &escapedFindings,
			check: func(t *testing.T, stdout string) {
				t.Helper()
				if strings.Contains(stdout, "\x1b") {
					t.Fatalf("raw control byte in JSON output")
				}
				var m map[string]any
				if err := json.Unmarshal([]byte(stdout), &m); err != nil {
					t.Fatalf("invalid JSON: %v", err)
				}
				sens, ok := m["sensitive"].([]any)
				if !ok || len(sens) != 1 || sens[0] != "etc/dropbear/\x1b\nroot" {
					t.Fatalf("wrong sensitive list: %v", m["sensitive"])
				}
			},
		},
		{
			name: "human rejection", args: []string{"backup", "audit", "backup.tar.gz"}, path: "backup.tar.gz",
			reject: true, code: 1, err: failure,
		},
		{
			name: "json rejection",
			args: []string{"audit", "--json", "backup.tar.gz"}, path: "backup.tar.gz",
			reject: true, code: 1,
			check: func(t *testing.T, stdout string) {
				t.Helper()
				var m map[string]any
				if err := json.Unmarshal([]byte(stdout), &m); err != nil {
					t.Fatalf("invalid JSON: %v", err)
				}
				if len(m) != 1 || m["error"] != "cannot audit backup archive" {
					t.Fatalf("want only the stable error field, got %v", m)
				}
			},
		},
		{name: "no path", args: []string{"backup", "audit"}, code: 2, usage: true},
		{name: "unknown option", args: []string{"backup", "audit", "--unknown", "backup.tar.gz"}, code: 2, usage: true},
		{name: "unknown flag", args: []string{"backup", "audit", "--bogus", "x.tar.gz"}, code: 2, usage: true},
		{name: "missing path after flag", args: []string{"backup", "audit", "--format", "json"}, code: 2, usage: true},
		{name: "extra argument", args: []string{"backup", "audit", "backup.tar.gz", "extra"}, code: 2, usage: true},
		{name: "path starts with dash", args: []string{"backup", "audit", "-path"}, code: 2, usage: true},
		{name: "flag-like path", args: []string{"backup", "audit", "-weird.json"}, code: 2, usage: true},
		{
			name: "dash path after separator",
			args: []string{"backup", "audit", "--", "-weird.json"}, path: "-weird.json",
			findings: &backupaudit.Findings{ConfigFiles: []backupaudit.ConfigFile{}, Sensitive: []string{}, Anomalies: []string{}, Symlinks: []string{}},
			out:      `Audited "-weird.json": 0 regular files, 0 config files, 0 DHCP sections.` + "\n",
		},
		{
			name: "flag after argument",
			args: []string{"backup", "audit", "backup.tar.gz", "--format", "json"}, path: "backup.tar.gz",
			check: assertJSONFindings,
		},
		{name: "empty path", args: []string{"backup", "audit", ""}, code: 2, usage: true},
		{name: "audit help", args: []string{"backup", "audit", "--help"}, help: []string{"audit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			calls := 0
			audit := func(path string) (backupaudit.Findings, error) {
				calls++
				if tc.path == "" || path != tc.path {
					t.Fatalf("unexpected audit path %q", path)
				}
				if tc.reject {
					return backupaudit.Findings{}, fmt.Errorf("%w: synthetic rejection", backupaudit.ErrAudit)
				}
				if tc.findings != nil {
					return *tc.findings, nil
				}
				return testFindings(), nil
			}
			wantCalls := 0
			if tc.path != "" {
				wantCalls = 1
			}
			code := runCLI(&stdout, &stderr, noLoad(t), audit, tc.args)
			if code != tc.code || calls != wantCalls {
				t.Fatalf("exit=%d stderr=%q calls=%d", code, stderr.String(), calls)
			}
			switch {
			case tc.usage:
				assertUsage(t, stdout.String(), stderr.String())
			case tc.help != nil:
				assertHelp(t, stdout.String(), stderr.String(), tc.help...)
			default:
				if stderr.String() != tc.err {
					t.Fatalf("stderr=%q want=%q", stderr.String(), tc.err)
				}
				if tc.check != nil {
					tc.check(t, stdout.String())
				} else if stdout.String() != tc.out {
					t.Fatalf("stdout=%q want=%q", stdout.String(), tc.out)
				}
				if tc.check == nil && strings.Contains(stdout.String(), "\x1b") {
					t.Fatalf("raw control byte in output: %q", stdout.String())
				}
			}
		})
	}
}

func TestRunAuditRealFixture(t *testing.T) {
	fixture := filepath.Join("..", "..", "internal", "backupaudit", "testdata", "synthetic-backup.tar.gz")
	// Same literal as internal/backupaudit/fixture_test.go: unique synthetic
	// content that must never appear in command output.
	const sentinel = "SYNTHETIC-FIXTURE-7q4-not-a-real-device"
	for _, mode := range []string{"human", "json"} {
		t.Run(mode, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := []string{"backup", "audit", fixture}
			if mode == "json" {
				args = []string{"backup", "audit", "--format", "json", fixture}
			}
			code := runCLI(&stdout, &stderr, noLoad(t), backupaudit.Inventory, args)
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("exit=%d stderr=%q", code, stderr.String())
			}
			out := stdout.String()
			if strings.Contains(out, sentinel) {
				t.Fatalf("fixture sentinel leaked into output")
			}
			if mode == "human" {
				if !strings.HasPrefix(out, "Audited ") || !strings.Contains(out, "10 regular files, 5 config files, 3 DHCP sections.") || !strings.Contains(out, `Symlink: "etc/board-link"`) {
					t.Fatalf("missing findings in summary: %q", out)
				}
			} else {
				assertJSONFindings(t, out)
			}
		})
	}
}

// asuManifest mirrors the public manifest fields the injected loader
// returns after validation.
func asuManifest() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"distro":         json.RawMessage(`"openwrt"`),
		"version":        json.RawMessage(`"25.12.6"`),
		"target":         json.RawMessage(`"bcm27xx/bcm2711"`),
		"profile":        json.RawMessage(`"rpi-4"`),
		"rootfs_size_mb": json.RawMessage(`1024`),
		"diff_packages":  json.RawMessage(`false`),
		"packages":       json.RawMessage(`["luci-ssl","luci-theme-material","btop"]`),
	}
}

func TestRunASUPrepare(t *testing.T) {
	const failure = "error: cannot prepare ASU request\n"
	body, err := asu.PrepareRequest(asuManifest(), "r33311-981c978eff", "squashfs")
	if err != nil {
		t.Fatalf("fixture request failed: %v", err)
	}
	success := "Endpoint: POST " + asu.BuildEndpoint + "\n" +
		"Request SHA-256: " + asu.Digest(body) + "\n" +
		"Nothing was sent.\n"

	for _, tc := range []struct {
		name        string
		args        []string
		path        string
		loadErr     error
		code        int
		out         string   // exact stdout
		errOut      string   // exact stderr
		usage       bool     // usage error: assertUsage
		help        []string // help output: assertHelp with these names
		tempOut     bool     // append -o <fresh tmp path>; expect Wrote + file
		existingOut bool     // append -o <already existing tmp path>
	}{
		{
			name: "success",
			args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", "input.json"},
			path: "input.json", out: success,
		},
		{
			name: "success with output file",
			args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", "input.json"},
			path: "input.json", tempOut: true,
		},
		{
			name: "output file exists",
			args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", "input.json"},
			path: "input.json", existingOut: true, code: 1, errOut: failure,
		},
		{
			name: "loader error",
			args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", "input.json"},
			path: "input.json", loadErr: errors.New("synthetic loader failure"), code: 1, errOut: failure,
		},
		{
			name: "malformed version code does not load manifest",
			args: []string{"asu", "prepare", "--version-code", "bad/code", "input.json"},
			code: 2, usage: true,
		},
		{name: "missing path", args: []string{"asu", "prepare"}, code: 2, usage: true},
		{name: "missing version code", args: []string{"asu", "prepare", "input.json"}, code: 2, usage: true},
		{name: "empty version code", args: []string{"asu", "prepare", "--version-code", "", "input.json"}, code: 2, usage: true},
		{name: "extra argument", args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", "input.json", "extra"}, code: 2, usage: true},
		{name: "empty path", args: []string{"asu", "prepare", "--version-code", "r33311-981c978eff", ""}, code: 2, usage: true},
		{name: "asu without subcommand", args: []string{"asu"}, code: 2, usage: true},
		{name: "asu help", args: []string{"asu", "--help"}, help: []string{"prepare"}},
		{name: "prepare help", args: []string{"asu", "prepare", "--help"}, help: []string{"prepare"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			calls := 0
			load := func(path string) (map[string]json.RawMessage, error) {
				calls++
				if tc.path == "" || path != tc.path {
					t.Fatalf("unexpected loader path %q", path)
				}
				if tc.loadErr != nil {
					return nil, tc.loadErr
				}
				return asuManifest(), nil
			}
			wantCalls := 0
			if tc.path != "" {
				wantCalls = 1
			}
			args := tc.args
			outPath := ""
			wantOut := tc.out
			switch {
			case tc.tempOut:
				outPath = filepath.Join(t.TempDir(), "request.json")
				args = append(append([]string{}, args...), "-o", outPath)
				wantOut = success + "Wrote " + strconv.Quote(outPath) + ".\n"
			case tc.existingOut:
				outPath = filepath.Join(t.TempDir(), "request.json")
				if werr := os.WriteFile(outPath, []byte("stale"), 0600); werr != nil {
					t.Fatal(werr)
				}
				args = append(append([]string{}, args...), "-o", outPath)
			}
			code := runCLI(&stdout, &stderr, load, noAudit(t), args)
			if code != tc.code || calls != wantCalls {
				t.Fatalf("exit=%d calls=%d stderr=%q", code, calls, stderr.String())
			}
			switch {
			case tc.usage:
				assertUsage(t, stdout.String(), stderr.String())
			case tc.help != nil:
				assertHelp(t, stdout.String(), stderr.String(), tc.help...)
			default:
				if stderr.String() != tc.errOut {
					t.Fatalf("stderr=%q want=%q", stderr.String(), tc.errOut)
				}
				if stdout.String() != wantOut {
					t.Fatalf("stdout=%q want=%q", stdout.String(), wantOut)
				}
			}
			if tc.tempOut {
				written, rerr := os.ReadFile(outPath)
				if rerr != nil {
					t.Fatal(rerr)
				}
				if !bytes.Equal(written, body) {
					t.Fatal("output file bytes differ from the request body")
				}
				info, serr := os.Stat(outPath)
				if serr != nil {
					t.Fatal(serr)
				}
				if info.Mode().Perm() != 0600 {
					t.Fatalf("output file mode is %o, want 0600", info.Mode().Perm())
				}
			}
			if tc.existingOut {
				written, rerr := os.ReadFile(outPath)
				if rerr != nil {
					t.Fatal(rerr)
				}
				if string(written) != "stale" {
					t.Fatal("existing output file must be left untouched")
				}
			}
		})
	}
}

// buildSyntheticImage gzips a synthetic MBR + SquashFS image with the
// geometry the command output pins: boot 64 MiB type 0x0C at sector 8192,
// rootfs 1 MiB type 0x83 at sector 147456, superblock declaring 4096 bytes,
// stored file padded short of the declared rootfs end.
func buildSyntheticImage(t *testing.T) (raw, gz []byte) {
	t.Helper()
	const rootfsOffset = 147456 * 512
	raw = make([]byte, rootfsOffset+4096)
	putEntry := func(slot int, start, size uint32, typ byte) {
		entry := raw[446+16*slot : 446+16*slot+16]
		entry[4] = typ
		binary.LittleEndian.PutUint32(entry[8:12], start)
		binary.LittleEndian.PutUint32(entry[12:16], size)
	}
	putEntry(0, 8192, 131072, 0x0C)
	putEntry(1, 147456, 2048, 0x83)
	raw[510], raw[511] = 0x55, 0xAA
	sb := raw[rootfsOffset : rootfsOffset+96]
	binary.LittleEndian.PutUint32(sb[0:4], 0x73717368) // "hsqs"
	binary.LittleEndian.PutUint16(sb[28:30], 4)        // major version
	binary.LittleEndian.PutUint64(sb[40:48], 4096)     // bytes used
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return raw, buf.Bytes()
}

func TestRunImageVerify(t *testing.T) {
	const failure = "error: cannot verify image\n"
	raw, gz := buildSyntheticImage(t)
	fileSum := sha256.Sum256(gz)
	fileDigest := hex.EncodeToString(fileSum[:])
	wrongDigest := strings.Repeat("0", 64)

	expected := func(path string) string {
		return "Verified " + strconv.Quote(path) + ": gzip " + strconv.Itoa(len(gz)) + " bytes, expanded " + strconv.Itoa(len(raw)) + " bytes.\n" +
			"Rootfs: 1 MiB (partition 1, type 0x83).\n" +
			"SquashFS: v4, 4096 bytes used.\n" +
			"Minimum target size: 76546048 bytes.\n" +
			"Note: partition end exceeds stored image; padded rootfs is not corruption.\n" +
			"Nothing was mounted or written.\n"
	}

	for _, tc := range []struct {
		name    string
		fixture func(t *testing.T) string // returns the image path to use
		args    func(path string) []string
		code    int
		errOut  string                   // exact stderr
		usage   bool                     // usage error: assertUsage
		help    []string                 // help output: assertHelp with these names
		wantOut func(path string) string // exact stdout when set
	}{
		{
			name:    "success",
			fixture: func(t *testing.T) string { return writeImageFile(t, gz, "image.img.gz") },
			args:    func(path string) []string { return []string{"image", "verify", path} },
			wantOut: expected,
		},
		{
			name:    "sha256 of the stored file matches",
			fixture: func(t *testing.T) string { return writeImageFile(t, gz, "image.img.gz") },
			args:    func(path string) []string { return []string{"image", "verify", "--sha256", fileDigest, path} },
			wantOut: expected,
		},
		{
			name:    "sha256 mismatch",
			fixture: func(t *testing.T) string { return writeImageFile(t, gz, "image.img.gz") },
			args:    func(path string) []string { return []string{"image", "verify", "--sha256", wrongDigest, path} },
			code:    1,
			errOut:  failure,
		},
		{
			name: "corrupt file",
			fixture: func(t *testing.T) string {
				return writeImageFile(t, []byte("plain synthetic text, not a gzip image"), "image.img.gz")
			},
			args:   func(path string) []string { return []string{"image", "verify", path} },
			code:   1,
			errOut: failure,
		},
		{
			name:    "dash path after separator",
			fixture: func(t *testing.T) string { return writeImageFile(t, gz, "-weird.img.gz") },
			args:    func(path string) []string { return []string{"image", "verify", "--", path} },
			wantOut: expected,
		},
		{
			name:  "no path",
			args:  func(string) []string { return []string{"image", "verify"} },
			code:  2,
			usage: true,
		},
		{
			name:  "extra argument",
			args:  func(string) []string { return []string{"image", "verify", "a.img.gz", "b.img.gz"} },
			code:  2,
			usage: true,
		},
		{
			name:  "flag-like path",
			args:  func(string) []string { return []string{"image", "verify", "-weird.img.gz"} },
			code:  2,
			usage: true,
		},
		{
			name:  "image without subcommand",
			args:  func(string) []string { return []string{"image"} },
			code:  2,
			usage: true,
		},
		{
			name:  "zero max expand",
			args:  func(string) []string { return []string{"image", "verify", "--max-expand-mib", "0", "a.img.gz"} },
			code:  2,
			usage: true,
		},
		{
			name:  "negative max expand",
			args:  func(string) []string { return []string{"image", "verify", "--max-expand-mib", "-5", "a.img.gz"} },
			code:  2,
			usage: true,
		},
		{
			name: "max expand above int64 shift range",
			args: func(string) []string {
				return []string{"image", "verify", "--max-expand-mib", "9223372036854775807", "a.img.gz"}
			},
			code:  2,
			usage: true,
		},
		{
			name: "max expand above the upper bound",
			args: func(string) []string {
				return []string{"image", "verify", "--max-expand-mib", "8796093022208", "a.img.gz"}
			},
			code:  2,
			usage: true,
		},
		{
			name:    "max expand at the upper bound",
			fixture: func(t *testing.T) string { return writeImageFile(t, gz, "image.img.gz") },
			args: func(path string) []string {
				return []string{"image", "verify", "--max-expand-mib", "8796093022207", path}
			},
			wantOut: expected,
		},
		{
			name: "image help",
			args: func(string) []string { return []string{"image", "--help"} },
			help: []string{"verify"},
		},
		{
			name: "verify help",
			args: func(string) []string { return []string{"image", "verify", "--help"} },
			help: []string{"verify"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			path := ""
			if tc.fixture != nil {
				path = tc.fixture(t)
			}
			code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), tc.args(path))
			if code != tc.code {
				t.Fatalf("exit=%d stderr=%q", code, stderr.String())
			}
			switch {
			case tc.usage:
				assertUsage(t, stdout.String(), stderr.String())
			case tc.help != nil:
				assertHelp(t, stdout.String(), stderr.String(), tc.help...)
			default:
				if stderr.String() != tc.errOut {
					t.Fatalf("stderr=%q want=%q", stderr.String(), tc.errOut)
				}
				if tc.wantOut != nil && stdout.String() != tc.wantOut(path) {
					t.Fatalf("stdout=%q want=%q", stdout.String(), tc.wantOut(path))
				}
				if tc.wantOut == nil && stdout.Len() != 0 {
					t.Fatalf("unexpected stdout=%q", stdout.String())
				}
			}
		})
	}
}

func writeImageFile(t *testing.T, content []byte, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
