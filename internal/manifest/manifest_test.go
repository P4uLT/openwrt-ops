package manifest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validJSON = `{"distro":"openwrt","version":"25.12.6","target":"bcm27xx/bcm2711","profile":"rpi-4","rootfs_size_mb":1024,"diff_packages":false,"packages":["luci","kmod-usb-net-rtl8152"]}`

func TestLoader(t *testing.T) {
	loader := NewLoader(DefaultValidator())
	t.Run("candidate", func(t *testing.T) {
		if data, err := loader.Load("../../firmware/argon.json"); err != nil || len(data) != 7 {
			t.Fatalf("expected seven validated fields, got %d: %v", len(data), err)
		}
	})
	for _, tc := range []struct{ name, input string }{
		{"malformed", `{"profile":}`},
		{"empty", ""},
		{"array root", `[]`},
		{"null root", `null`},
		{"duplicate key", `{"profile":"other",` + validJSON[1:]},
		{"escaped duplicate key", `{"\u0070rofile":"other",` + validJSON[1:]},
		{"second value", validJSON + ` {}`},
		{"trailing junk", validJSON + ` junk`},
		{"invalid UTF-8", strings.Replace(validJSON, "luci", "luci\xff", 1)},
		{"oversized", validJSON + strings.Repeat(" ", 1<<20)},
		{"invalid contract", strings.Replace(validJSON, "rpi-4", "other", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "input.json")
			if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			if data, err := loader.Load(path); data != nil || !errors.Is(err, ErrManifest) {
				t.Fatalf("expected no data and ErrManifest, got %v", err)
			}
		})
	}
	t.Run("file errors", func(t *testing.T) {
		dir := t.TempDir()
		for _, path := range []string{dir, filepath.Join(dir, "missing.json")} {
			if data, err := loader.Load(path); data != nil || !errors.Is(err, ErrManifest) {
				t.Fatalf("expected no data and ErrManifest, got %v", err)
			}
		}
	})
	t.Run("trailing whitespace", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "input.json")
		if err := os.WriteFile(path, []byte(validJSON+"\n\t "), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loader.Load(path); err != nil {
			t.Fatalf("expected trailing whitespace to be accepted: %v", err)
		}
	})
}

func TestDefaultValidator(t *testing.T) {
	validator := DefaultValidator()
	for _, tc := range []struct{ name, field, value string }{
		{"valid", "", ""},
		{"missing field", "target", ""},
		{"extra field", "defaults", `"synthetic"`},
		{"wrong case", "profile", ""},
		{"distro", "distro", `"other"`},
		{"target", "target", `"x86/64"`},
		{"profile", "profile", `"other"`},
		{"non-string identity", "distro", `1`},
		{"release candidate", "version", `"25.12.6-rc1"`},
		{"version prefix", "version", `"v25.12.6"`},
		{"null version", "version", `null`},
		{"decimal size", "rootfs_size_mb", `1024.0`},
		{"exponent size", "rootfs_size_mb", `1.024e3`},
		{"quoted size", "rootfs_size_mb", `"1024"`},
		{"null size", "rootfs_size_mb", `null`},
		{"wrong size", "rootfs_size_mb", `104`},
		{"remove defaults", "diff_packages", `true`},
		{"null defaults", "diff_packages", `null`},
		{"quoted defaults", "diff_packages", `"false"`},
		{"empty list", "packages", `[]`},
		{"null list", "packages", `null`},
		{"integer package", "packages", `[1]`},
		{"object package", "packages", `[{}]`},
		{"null package", "packages", `[null]`},
		{"empty name", "packages", `[""]`},
		{"package path", "packages", `["foo/bar"]`},
		{"duplicate package", "packages", `["luci","luci"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data map[string]json.RawMessage
			if err := json.Unmarshal([]byte(validJSON), &data); err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.name == "wrong case":
				data["Profile"] = data["profile"]
				delete(data, "profile")
			case tc.value != "":
				data[tc.field] = json.RawMessage(tc.value)
			case tc.field != "":
				delete(data, tc.field)
			}
			err := validator.Validate(data)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("valid fixture: %v", err)
				}
			} else if !errors.Is(err, ErrManifest) {
				t.Fatalf("expected ErrManifest, got %v", err)
			}
		})
	}
}
