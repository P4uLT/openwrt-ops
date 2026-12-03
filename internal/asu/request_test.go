package asu

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// publicManifest mirrors the committed firmware/argon.json manifest values.
func publicManifest(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	raw := []byte(`{
  "distro": "openwrt",
  "version": "25.12.6",
  "target": "bcm27xx/bcm2711",
  "profile": "rpi-4",
  "rootfs_size_mb": 1024,
  "diff_packages": false,
  "packages": ["luci-ssl", "luci-theme-material", "btop"]
}`)
	data := make(map[string]json.RawMessage)
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func goldenRequest() string {
	return `{
  "distro": "openwrt",
  "version": "25.12.6",
  "target": "bcm27xx/bcm2711",
  "profile": "rpi-4",
  "rootfs_size_mb": 1024,
  "diff_packages": false,
  "packages": [
    "luci-ssl",
    "luci-theme-material",
    "btop"
  ],
  "version_code": "r33311-981c978eff",
  "filesystem": "squashfs"
}
`
}

func TestPrepareRequestGolden(t *testing.T) {
	body, err := PrepareRequest(publicManifest(t), "r33311-981c978eff", "squashfs")
	if err != nil {
		t.Fatalf("PrepareRequest failed: %v", err)
	}
	if string(body) != goldenRequest() {
		t.Fatalf("body does not match the golden request:\n%s", body)
	}
}

func TestPrepareRequestDeterministic(t *testing.T) {
	data := publicManifest(t)
	first, err := PrepareRequest(data, "r33311-981c978eff", "squashfs")
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}
	second, err := PrepareRequest(data, "r33311-981c978eff", "squashfs")
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("two calls produced different bytes")
	}
	firstDigest, secondDigest := Digest(first), Digest(second)
	if firstDigest != secondDigest {
		t.Fatalf("digests differ: %q vs %q", firstDigest, secondDigest)
	}
	if len(firstDigest) != 64 {
		t.Fatalf("digest must be 64 hex chars, got %d", len(firstDigest))
	}
	sum := sha256.Sum256(first)
	if firstDigest != hex.EncodeToString(sum[:]) {
		t.Fatalf("digest is not the SHA-256 of the exact bytes: %q", firstDigest)
	}
}

func TestPrepareRequestValidation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		versionCode  string
		filesystem   string
		wantOK       bool
		wantFieldset string // for OK cases: emitted filesystem value
	}{
		{name: "empty version code", versionCode: "", filesystem: "squashfs"},
		{name: "slash in version code", versionCode: "r123/x", filesystem: "squashfs"},
		{name: "space in version code", versionCode: "code with space", filesystem: "squashfs"},
		{name: "empty filesystem", versionCode: "r33311-981c978eff", filesystem: ""},
		{name: "unknown filesystem", versionCode: "r33311-981c978eff", filesystem: "ntfs"},
		{name: "ext4 passes", versionCode: "r33311-981c978eff", filesystem: "ext4", wantOK: true, wantFieldset: `"filesystem": "ext4"`},
		{name: "jffs2-nand passes", versionCode: "r33311-981c978eff", filesystem: "jffs2-nand", wantOK: true, wantFieldset: `"filesystem": "jffs2-nand"`},
		{name: "targz passes", versionCode: "r33311-981c978eff", filesystem: "targz", wantOK: true, wantFieldset: `"filesystem": "targz"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := PrepareRequest(publicManifest(t), tc.versionCode, tc.filesystem)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("unexpected rejection: %v", err)
				}
				if !strings.Contains(string(body), tc.wantFieldset) {
					t.Fatalf("body must emit %s, got:\n%s", tc.wantFieldset, body)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected ErrRequest rejection, got:\n%s", body)
			}
			if !errors.Is(err, ErrRequest) {
				t.Fatalf("error must wrap ErrRequest, got: %v", err)
			}
		})
	}
}

func TestPrepareRequestCopiesManifest(t *testing.T) {
	body, err := PrepareRequest(publicManifest(t), "r33311-981c978eff", "squashfs")
	if err != nil {
		t.Fatalf("PrepareRequest failed: %v", err)
	}
	var decoded struct {
		RootfsSizeMB int64    `json:"rootfs_size_mb"`
		DiffPackages bool     `json:"diff_packages"`
		Packages     []string `json:"packages"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("invalid request JSON: %v", err)
	}
	if decoded.RootfsSizeMB != 1024 {
		t.Fatalf("rootfs_size_mb must stay 1024, got %d", decoded.RootfsSizeMB)
	}
	if decoded.DiffPackages {
		t.Fatal("diff_packages must stay false")
	}
	wantPackages := []string{"luci-ssl", "luci-theme-material", "btop"}
	if !reflect.DeepEqual(decoded.Packages, wantPackages) {
		t.Fatalf("packages order must be preserved, got %v", decoded.Packages)
	}
}
