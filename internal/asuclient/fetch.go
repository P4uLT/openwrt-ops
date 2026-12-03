package asuclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

// ErrFetch marks a failed image fetch: unusable metadata, a bad
// transfer, a rejected layout, or an unpublishable destination.
var ErrFetch = errors.New("ASU image fetch failed")

const (
	// supportedTarget and supportedProfile are the only build identity
	// this client downloads for; anything else is refused, not guessed.
	supportedTarget  = "bcm27xx/bcm2711"
	supportedProfile = "rpi-4"

	// maxArtifactBytes bounds one image download (256 MiB).
	maxArtifactBytes int64 = 256 << 20
	// fetchMaxExpandBytes bounds gzip expansion while verifying a
	// downloaded artifact (1536 MiB).
	fetchMaxExpandBytes int64 = 1536 << 20
	// expectedRootfsBytes is the rootfs layout contract for the
	// supported profile.
	expectedRootfsBytes int64 = 1024 << 20
)

// segmentPattern is a single ASCII filename segment: no separators, no
// traversal, no dotfiles, no encoding tricks. Store paths are built from
// these segments; response URLs are never used.
var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// hex64Pattern is a lowercase 64-digit hex SHA-256.
var hex64Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// testHookPrePublish is nil in production. Tests use it to observe the
// instant after verification and before publication.
var testHookPrePublish func(context.Context)

func fetchFailure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFetch, fmt.Sprintf(format, args...))
}

// Fetch checks one build, downloads its single SquashFS factory image,
// verifies it, and publishes it atomically at destination. It performs
// exactly one status GET and one artifact GET and never retries. The
// destination is never replaced: publication is a hard link from a
// verified temporary file in the destination directory, so an existing
// path — including one created after the preflight — survives untouched.
// The returned Result reports the verified layout; the service digest
// proves transfer integrity, not authenticity.
func (c *Client) Fetch(ctx context.Context, id, destination string) (imageverify.Result, error) {
	if !ValidBuildID(id) {
		return imageverify.Result{}, fetchFailure("invalid build identifier")
	}
	if destination == "" {
		return imageverify.Result{}, fetchFailure("destination path is required")
	}

	// Preflight before any request leaves the machine: refuse existing
	// destinations including dangling symlinks, so nothing is ever
	// replaced and no transfer is wasted.
	if _, err := os.Lstat(destination); err == nil {
		return imageverify.Result{}, fetchFailure("destination already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return imageverify.Result{}, fetchFailure("cannot inspect the destination")
	}

	// Fetch makes its own status lookup; a standalone status call is
	// optional for the operator, not for this command.
	status, err := c.Status(ctx, id)
	if err != nil {
		return imageverify.Result{}, err
	}
	switch status.State {
	case StateDone:
	case StatePending:
		return imageverify.Result{}, fetchFailure("build is not complete; look again later")
	case StateFailed:
		return imageverify.Result{}, fetchFailure("build failed on the service")
	case StateNotFound:
		return imageverify.Result{}, fetchFailure("build not found (possibly expired)")
	default:
		return imageverify.Result{}, fetchFailure("unknown build state")
	}

	if status.Target != supportedTarget || status.RequestTarget != supportedTarget || status.Profile != supportedProfile {
		return imageverify.Result{}, fetchFailure("build identity does not match the supported target and profile")
	}

	// Select exactly one SquashFS factory entry; ext4 and sysupgrade
	// entries never win, and duplicates are refused as ambiguous.
	var selected *Image
	matches := 0
	for i := range status.Images {
		if status.Images[i].Filesystem == "squashfs" && status.Images[i].Type == "factory" {
			matches++
			selected = &status.Images[i]
		}
	}
	if matches == 0 {
		return imageverify.Result{}, fetchFailure("no SquashFS factory image in the completed build")
	}
	if matches > 1 {
		return imageverify.Result{}, fetchFailure("ambiguous build: multiple SquashFS factory images")
	}

	if !segmentPattern.MatchString(status.BinDir) || !segmentPattern.MatchString(selected.Name) {
		return imageverify.Result{}, fetchFailure("artifact metadata is not a safe store path")
	}
	if !strings.HasSuffix(selected.Name, ".img.gz") {
		return imageverify.Result{}, fetchFailure("artifact name must end in .img.gz")
	}
	if selected.Size <= 0 || selected.Size > maxArtifactBytes {
		return imageverify.Result{}, fetchFailure("artifact size is outside the supported range")
	}
	if !hex64Pattern.MatchString(selected.SHA256) {
		return imageverify.Result{}, fetchFailure("artifact digest is not a lowercase 64-digit hex SHA-256")
	}

	// The transfer budget covers download and verification: the deadline
	// stays active until publication.
	transfer, cancel := context.WithTimeout(ctx, c.transfer)
	defer cancel()

	response, err := c.doGet(transfer, "/store/"+status.BinDir+"/"+selected.Name)
	if err != nil {
		return imageverify.Result{}, err
	}
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		response.Body.Close()
		return imageverify.Result{}, fetchFailure("redirects are refused")
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return imageverify.Result{}, fetchFailure("unexpected HTTP status %d", response.StatusCode)
	}

	temp, err := os.CreateTemp(filepath.Dir(destination), ".openwrt-ops-fetch-*")
	if err != nil {
		response.Body.Close()
		return imageverify.Result{}, fetchFailure("cannot create a temporary file in the destination directory")
	}
	// The temporary file is removed on every path, success included:
	// only the published link may remain.
	defer os.Remove(temp.Name())

	// Stream through a limit of the declared size plus one byte: the
	// plus-one proves surplus without trusting the declared size, and a
	// short read proves truncation.
	written, err := io.Copy(temp, io.LimitReader(response.Body, selected.Size+1))
	response.Body.Close()
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		if ctxErr := transfer.Err(); ctxErr != nil {
			return imageverify.Result{}, ctxErr
		}
		return imageverify.Result{}, fetchFailure("cannot download the artifact")
	}
	if written != selected.Size {
		return imageverify.Result{}, fetchFailure("artifact size differs from the declared size")
	}

	result, err := imageverify.VerifyContext(transfer, temp.Name(), imageverify.Options{
		ExpectedSHA256: selected.SHA256,
		MaxExpandBytes: fetchMaxExpandBytes,
	})
	if err != nil {
		if ctxErr := transfer.Err(); ctxErr != nil {
			return imageverify.Result{}, ctxErr
		}
		return imageverify.Result{}, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	if result.RootfsBytes != expectedRootfsBytes {
		return imageverify.Result{}, fetchFailure("rootfs partition is not the expected 1024 MiB")
	}

	// Publication gate: cancellation between verification and
	// publication must never publish.
	if testHookPrePublish != nil {
		testHookPrePublish(transfer)
	}
	if err := transfer.Err(); err != nil {
		return imageverify.Result{}, err
	}
	// Atomic create-if-absent: a hard link never replaces an existing
	// path, and a filesystem that cannot link fails explicitly instead of
	// falling back to replacement.
	if err := os.Link(temp.Name(), destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return imageverify.Result{}, fetchFailure("destination already exists")
		}
		return imageverify.Result{}, fetchFailure("cannot publish atomically")
	}
	return *result, nil
}
