// Package asu prepares Attended Sysupgrade build requests offline. It
// never sends anything; the caller owns any network transport.
package asu

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"crypto/sha256"
	"encoding/hex"
)

// ErrRequest marks a rejected ASU build request.
var ErrRequest = errors.New("invalid ASU request")

// BuildEndpoint is the ASU build submission endpoint this request targets.
const BuildEndpoint = "https://sysupgrade.openwrt.org/api/v1/build"

// buildRequest pins the field order of the emitted request body.
type buildRequest struct {
	Distro       string   `json:"distro"`
	Version      string   `json:"version"`
	Target       string   `json:"target"`
	Profile      string   `json:"profile"`
	RootfsSizeMB int64    `json:"rootfs_size_mb"`
	DiffPackages bool     `json:"diff_packages"`
	Packages     []string `json:"packages"`
	VersionCode  string   `json:"version_code"`
	Filesystem   string   `json:"filesystem"`
}

var versionCodePattern = regexp.MustCompile(`^[\w.,-]+$`)

// filesystems is the enum observed in the ASU OpenAPI document.
var filesystems = map[string]bool{
	"squashfs": true, "ext4": true, "ubifs": true, "erofs": true,
	"jffs2": true, "jffs2-nand": true, "targz": true, "cpiogz": true,
}

func violation(message string) error { return fmt.Errorf("%w: %s", ErrRequest, message) }

// ValidVersionCode reports whether versionCode is a non-empty revision
// guard matching the pattern PrepareRequest enforces.
func ValidVersionCode(versionCode string) bool {
	return versionCode != "" && versionCodePattern.FindString(versionCode) == versionCode
}

// ValidFilesystem reports whether filesystem is one of the selectors
// PrepareRequest accepts.
func ValidFilesystem(filesystem string) bool {
	return filesystems[filesystem]
}

// PrepareRequest renders the ASU build request body from an already
// validated public manifest map. versionCode is the required revision
// guard; filesystem is the required filesystem selector. The output bytes
// are deterministic, so Digest is stable across runs.
func PrepareRequest(data map[string]json.RawMessage, versionCode, filesystem string) ([]byte, error) {
	if versionCodePattern.FindString(versionCode) == "" {
		return nil, violation("version_code must match [\\w.,-]+ and must not be empty")
	}
	if !filesystems[filesystem] {
		return nil, violation("filesystem must be one of the supported selectors")
	}

	var request buildRequest
	for _, field := range [...]struct {
		name  string
		value any
	}{
		{"distro", &request.Distro},
		{"version", &request.Version},
		{"target", &request.Target},
		{"profile", &request.Profile},
		{"rootfs_size_mb", &request.RootfsSizeMB},
		{"diff_packages", &request.DiffPackages},
		{"packages", &request.Packages},
	} {
		if err := json.Unmarshal(data[field.name], field.value); err != nil {
			return nil, violation("field " + field.name + " is not valid JSON for the request")
		}
	}
	request.VersionCode = versionCode
	request.Filesystem = filesystem

	body, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return nil, violation("cannot encode the request body")
	}
	return append(body, '\n'), nil
}

// Digest returns the hex SHA-256 of the exact request bytes.
func Digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
