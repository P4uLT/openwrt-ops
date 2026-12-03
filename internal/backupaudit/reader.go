// Package backupaudit inspects native OpenWrt configuration backups
// without extracting them.
package backupaudit

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

// ErrAudit wraps every rejection the audit raises.
var ErrAudit = errors.New("backup audit")

// Safety and size caps, package-level so tests can tighten them.
var (
	maxMembers         = int64(4096)
	maxMemberBytes     = int64(8 << 20)
	maxTotalBytes      = int64(64 << 20)
	maxCompressedBytes = int64(128 << 20)
	maxExpandedBytes   = int64(128 << 20)
)

// Member describes a regular file or a symlink path in a backup archive.
// Content is set only for regular files; symlink targets are never exposed.
type Member struct {
	Name    string
	Size    int64
	Content []byte
	Symlink bool
}

func reject(reason string) error {
	return fmt.Errorf("%w: %s", ErrAudit, reason)
}

// Walk streams the native backup at path and calls visit for each regular
// file and symlink path, in order. It holds one regular member's content at
// a time and never follows or extracts symlinks. It rejects input that is not
// one well-formed gzip tar of safe relative paths within the caps. Every
// rejection wraps ErrAudit; an error returned by visit is returned unchanged.
func Walk(p string, visit func(Member) error) error {
	info, err := os.Stat(p)
	if err != nil {
		return reject("cannot inspect archive")
	}
	if !info.Mode().IsRegular() {
		return reject("archive input is not a regular file")
	}
	if info.Size() > maxCompressedBytes {
		return reject("compressed input over limit")
	}

	f, err := os.Open(p)
	if err != nil {
		return reject("cannot open archive")
	}
	defer f.Close()

	info, err = f.Stat()
	if err != nil {
		return reject("cannot inspect archive")
	}
	if !info.Mode().IsRegular() {
		return reject("archive input is not a regular file")
	}
	if info.Size() > maxCompressedBytes {
		return reject("compressed input over limit")
	}

	compressed := &countingReader{
		r: &io.LimitedReader{R: f, N: maxCompressedBytes + 1},
	}
	zr, err := gzip.NewReader(compressed)
	if err != nil {
		return reject("not a gzip stream")
	}
	if compressed.n > maxCompressedBytes {
		return reject("compressed input over limit")
	}
	decompressed := &countingReader{
		r: &io.LimitedReader{R: zr, N: maxExpandedBytes + 1},
	}
	tr := tar.NewReader(decompressed)

	seen := make(map[string]bool)
	var members, total, expectedEnd int64
	for {
		hdr, err := tr.Next()
		if compressed.n > maxCompressedBytes {
			return reject("compressed input over limit")
		}
		if decompressed.n > maxExpandedBytes {
			return reject("expanded archive over limit")
		}
		if errors.Is(err, io.EOF) {
			if decompressed.n != expectedEnd+2*512 {
				return reject("missing tar terminator")
			}
			break
		}
		if err != nil {
			return reject("malformed tar stream")
		}
		members++
		if members > maxMembers {
			return reject("member count over limit")
		}
		if path.IsAbs(hdr.Name) || hasDotDot(hdr.Name) {
			return reject("unsafe member name: " + hdr.Name)
		}
		name := path.Clean(hdr.Name)
		if name == "." {
			return reject("empty member name")
		}
		if seen[name] {
			return reject("duplicate member name: " + name)
		}
		seen[name] = true

		switch hdr.Typeflag {
		case tar.TypeDir:
			if hdr.Size != 0 {
				return reject("directory with size: " + name)
			}
			expectedEnd = decompressed.n
			continue
		case tar.TypeSymlink:
			if hdr.Size != 0 {
				return reject("symlink with size: " + name)
			}
			expectedEnd = decompressed.n
			if err := visit(Member{Name: hdr.Name, Symlink: true}); err != nil {
				return err
			}
			continue
		case tar.TypeReg:
		default:
			return reject("non-regular member: " + name)
		}

		if hdr.Size < 0 || hdr.Size > maxMemberBytes {
			return reject("member over size cap: " + name)
		}
		if hdr.Size > maxTotalBytes-total {
			return reject("archive over total cap")
		}
		total += hdr.Size
		expectedEnd = decompressed.n + blockPaddedSize(hdr.Size)

		// The per-member cap is enforced before allocation, so this buffer
		// cannot exceed maxMemberBytes.
		content := make([]byte, int(hdr.Size))
		if _, err := io.ReadFull(tr, content); err != nil {
			return reject("truncated member data: " + name)
		}
		if compressed.n > maxCompressedBytes {
			return reject("compressed input over limit")
		}
		if err := visit(Member{Name: hdr.Name, Size: hdr.Size, Content: content}); err != nil {
			return err
		}
	}

	// Drain the complete decompressed stream. This forces gzip to validate
	// its trailer and bounds hidden metadata and padding as well as members.
	buf := make([]byte, 32*1024)
	for {
		n, err := decompressed.Read(buf)
		if compressed.n > maxCompressedBytes {
			return reject("compressed input over limit")
		}
		if decompressed.n > maxExpandedBytes {
			return reject("expanded archive over limit")
		}
		for _, b := range buf[:n] {
			if b != 0 {
				return reject("non-zero data after tar terminator")
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return reject("corrupt gzip trailer")
			}
			break
		}
	}
	return nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.n += int64(n)
	return n, err
}

func blockPaddedSize(size int64) int64 {
	return (size + 511) &^ 511
}

func hasDotDot(name string) bool {
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}
