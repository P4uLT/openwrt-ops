package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/manifest"
)

func TestRun(t *testing.T) {
	const usage = "Usage: openwrt-ops validate <manifest.json>\n"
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
		{name: "no command", code: 2, err: usage},
		{name: "unknown command", args: []string{"other"}, code: 2, err: usage},
		{name: "unknown option", args: []string{"validate", "--unknown"}, code: 2, err: usage},
		{name: "missing path", args: []string{"validate"}, code: 2, err: usage},
		{name: "empty path", args: []string{"validate", ""}, code: 2, err: usage},
		{name: "extra argument", args: []string{"validate", "input.json", "extra"}, code: 2, err: usage},
		{name: "global help", args: []string{"--help"}, out: usage},
		{name: "validate help", args: []string{"validate", "--help"}, out: usage},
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
			if code := run(tc.args, &stdout, &stderr, load); code != tc.code || stdout.String() != tc.out || stderr.String() != tc.err || calls != wantCalls {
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
		if code := run([]string{"validate", path}, &stdout, &stderr, load); code != 1 || stdout.Len() != 0 || stderr.String() != failure {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
}
