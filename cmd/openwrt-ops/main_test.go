package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

const wantUsage = "Usage: openwrt-ops validate <manifest.json>\n       openwrt-ops audit [--json] <backup.tar.gz>\n"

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

func TestRunValidate(t *testing.T) {
	const success = "Valid public manifest (local contract only; package availability not checked).\n"
	const failure = "error: cannot validate firmware manifest\n"
	for _, tc := range []struct {
		name     string
		args     []string
		path     string
		loadErr  error
		code     int
		out, err string
	}{
		{name: "valid", args: []string{"validate", "input.json"}, path: "input.json", out: success},
		{name: "missing file", args: []string{"validate", "missing.json"}, path: "missing.json", loadErr: os.ErrNotExist, code: 1, err: failure},
		{name: "rejected manifest", args: []string{"validate", "input.json"}, path: "input.json", loadErr: errors.New("synthetic private value"), code: 1, err: failure},
		{name: "no command", code: 2, err: wantUsage},
		{name: "unknown command", args: []string{"other"}, code: 2, err: wantUsage},
		{name: "unknown option", args: []string{"validate", "--unknown"}, code: 2, err: wantUsage},
		{name: "missing path", args: []string{"validate"}, code: 2, err: wantUsage},
		{name: "empty path", args: []string{"validate", ""}, code: 2, err: wantUsage},
		{name: "extra argument", args: []string{"validate", "input.json", "extra"}, code: 2, err: wantUsage},
		{name: "global help", args: []string{"--help"}, out: wantUsage},
		{name: "validate help", args: []string{"validate", "--help"}, out: wantUsage},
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
			if code := run(tc.args, &stdout, &stderr, load, noAudit(t)); code != tc.code || stdout.String() != tc.out || stderr.String() != tc.err || calls != wantCalls {
				t.Fatalf("exit=%d stdout=%q stderr=%q calls=%d", code, stdout.String(), stderr.String(), calls)
			}
		})
	}
	t.Run("malformed file with real loader", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "input.json")
		if err := os.WriteFile(path, []byte(`{"profile":"synthetic private value",}`), 0600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		load := manifest.NewLoader(manifest.DefaultValidator()).Load
		if code := run([]string{"validate", path}, &stdout, &stderr, load, noAudit(t)); code != 1 || stdout.Len() != 0 || stderr.String() != "error: cannot validate firmware manifest\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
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
		out, err string
		check    func(t *testing.T, stdout string)
	}{
		{
			name: "human success",
			args: []string{"audit", "backup.tar.gz"}, path: "backup.tar.gz",
			out: header + `Sensitive: "etc/config/wireless"` + "\n" + `Sensitive: "etc/dropbear/dropbear"` + "\n" + `Sensitive: "etc/rc.local"` + "\n" + `Sensitive: "etc/shadow"` + "\n" + `Symlink: "etc/board-link"` + "\n" + `Anomaly: "var/log/foo"` + "\n",
		},
		{
			name: "json success",
			args: []string{"audit", "--json", "backup.tar.gz"}, path: "backup.tar.gz",
			check: assertJSONFindings,
		},
		{
			name: "escaped sensitive path",
			args: []string{"audit", "backup.tar.gz"}, path: "backup.tar.gz",
			findings: &escapedFindings,
			out:      header + `Sensitive: "etc/dropbear/\x1b\nroot"` + "\n",
		},
		{
			name: "escaped symlink path",
			args: []string{"audit", "backup.tar.gz"}, path: "backup.tar.gz",
			findings: &escapedLinkFindings,
			out:      header + `Symlink: "etc/\x1b\nlink"` + "\n",
		},
		{
			name: "escaped archive argument",
			args: []string{"audit", "backup\n\x1b.tar.gz"}, path: "backup\n\x1b.tar.gz",
			findings: &backupaudit.Findings{ConfigFiles: []backupaudit.ConfigFile{}, Sensitive: []string{}, Anomalies: []string{}, Symlinks: []string{}},
			out:      `Audited "backup\n\x1b.tar.gz": 0 regular files, 0 config files, 0 DHCP sections.` + "\n",
		},
		{
			name: "json escaped sensitive path",
			args: []string{"audit", "--json", "backup.tar.gz"}, path: "backup.tar.gz",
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
			name: "human rejection", args: []string{"audit", "backup.tar.gz"}, path: "backup.tar.gz",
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
		{name: "no path", args: []string{"audit"}, code: 2, err: wantUsage},
		{name: "unknown option", args: []string{"audit", "--unknown", "backup.tar.gz"}, code: 2, err: wantUsage},
		{name: "missing path after flag", args: []string{"audit", "--json"}, code: 2, err: wantUsage},
		{name: "extra argument", args: []string{"audit", "backup.tar.gz", "extra"}, code: 2, err: wantUsage},
		{name: "path starts with dash", args: []string{"audit", "-path"}, code: 2, err: wantUsage},
		{name: "empty path", args: []string{"audit", ""}, code: 2, err: wantUsage},
		{name: "audit help", args: []string{"audit", "--help"}, out: wantUsage},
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
			code := run(tc.args, &stdout, &stderr, noLoad(t), audit)
			if code != tc.code || stderr.String() != tc.err || calls != wantCalls {
				t.Fatalf("exit=%d stderr=%q calls=%d", code, stderr.String(), calls)
			}
			if tc.check != nil {
				tc.check(t, stdout.String())
			} else if stdout.String() != tc.out {
				t.Fatalf("stdout=%q want=%q", stdout.String(), tc.out)
			}
			if tc.check == nil && strings.Contains(stdout.String(), "\x1b") {
				t.Fatalf("raw control byte in output: %q", stdout.String())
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
			args := []string{"audit", fixture}
			if mode == "json" {
				args = []string{"audit", "--json", fixture}
			}
			code := run(args, &stdout, &stderr, noLoad(t), backupaudit.Inventory)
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
