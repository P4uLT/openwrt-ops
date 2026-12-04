// Package imageverify inspects a gzipped disk image offline: bounded gzip
// expansion, DOS/MBR partition-table parsing, and a SquashFS superblock
// check at the rootfs partition offset. It reads regular local files only;
// it never mounts anything or writes to devices.
package imageverify

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

// ErrImage marks a rejected image.
var ErrImage = errors.New("invalid image")

// DefaultMaxExpandBytes bounds gzip expansion when Options does not set
// one: 1536 MiB.
const DefaultMaxExpandBytes int64 = 1536 << 20

// maxInputBytes bounds the compressed file itself.
const maxInputBytes int64 = 1 << 30

type Options struct {
	ExpectedSHA256 string // hex SHA-256 of the gzip FILE bytes, when known
	MaxExpandBytes int64  // expanded-size bound enforced while streaming
}

// Partition is one DOS/MBR entry; Start and Size count 512-byte sectors.
type Partition struct {
	Start, Size uint64
	Type        byte
}

type Result struct {
	GzipBytes, ExpandedBytes int64
	ExpandedSHA256           string
	Partitions               []Partition
	RootfsIndex              int
	RootfsBytes              int64
	MinTargetBytes           int64
	PartitionEndBeyondImage  bool
	SquashfsMajor            int
	SquashfsBytesUsed        int64
}

func violation(message string) error { return fmt.Errorf("%w: %s", ErrImage, message) }

// Verify runs the offline pipeline with a background context. It keeps
// its exact checks and semantics; VerifyContext is the context-aware
// entry point.
func Verify(path string, opts Options) (*Result, error) {
	return VerifyContext(context.Background(), path, opts)
}

// VerifyContext runs the offline pipeline on a regular local file under
// a context: optional SHA-256 comparison of the stored file bytes,
// bounded gzip expansion with CRC verification, MBR parsing, and the
// SquashFS superblock check at the rootfs partition. A partition end
// beyond the stored image is reported with PartitionEndBeyondImage, not
// rejected: padded rootfs tables are the native layout, not corruption.
// A done context fails the read stages with the context error instead of
// an image violation.
func VerifyContext(ctx context.Context, path string, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.MaxExpandBytes <= 0 {
		opts.MaxExpandBytes = DefaultMaxExpandBytes
	}

	// The offline contract covers regular local files only. Preflight
	// before opening: opening a FIFO blocks until a writer appears, and a
	// device node would be consumed.
	info, err := os.Stat(path)
	if err != nil {
		return nil, violation("cannot open image")
	}
	if !info.Mode().IsRegular() {
		return nil, violation("image is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, violation("cannot open image")
	}
	defer file.Close()
	// Recheck on the descriptor: the path may have been swapped between
	// the preflight and the open.
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, violation("image is not a regular file")
	}
	body, err := io.ReadAll(io.LimitReader(&ctxReader{ctx: ctx, r: file}, maxInputBytes+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, violation("cannot read image")
	}
	if int64(len(body)) > maxInputBytes {
		return nil, violation("image exceeds 1 GiB")
	}
	if opts.ExpectedSHA256 != "" {
		sum := sha256.Sum256(body)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), opts.ExpectedSHA256) {
			return nil, violation("file SHA-256 does not match the expected value")
		}
	}

	expandedBytes, expandedDigest, err := expand(ctx, body, opts.MaxExpandBytes)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	result := &Result{
		GzipBytes:      int64(len(body)),
		ExpandedBytes:  expandedBytes,
		ExpandedSHA256: expandedDigest,
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := inspect(ctx, body, result); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ctxReader fails a read as soon as its context is done, so a canceled
// verification stops streaming image bytes instead of running to completion.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// boundedHash counts and hashes the expanded stream and rejects any chunk
// that crosses the size bound while reading, not after.
type boundedHash struct {
	remaining int64
	total     int64
	digest    hash.Hash
}

func (w *boundedHash) Write(p []byte) (int, error) {
	if w.remaining < int64(len(p)) {
		return 0, violation("expanded image exceeds the size bound")
	}
	w.remaining -= int64(len(p))
	w.total += int64(len(p))
	return w.digest.Write(p)
}

// expand streams the gzip body once, verifying the CRC at stream end and
// enforcing the expanded-size bound during the copy. A done context fails
// the stream with the context error.
func expand(ctx context.Context, body []byte, maxExpandBytes int64) (int64, string, error) {
	reader, err := gzip.NewReader(&ctxReader{ctx: ctx, r: bytes.NewReader(body)})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, "", ctxErr
		}
		return 0, "", violation("cannot decode the gzip stream")
	}
	counter := &boundedHash{remaining: maxExpandBytes, digest: sha256.New()}
	if _, err := io.Copy(counter, reader); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, "", ctxErr
		}
		if errors.Is(err, ErrImage) {
			return 0, "", err
		}
		return 0, "", violation("gzip stream failed its integrity check")
	}
	return counter.total, hex.EncodeToString(counter.digest.Sum(nil)), nil
}

// inspect walks the expanded stream a second time for the structure
// checks: MBR signature and entries, exactly one type-83 rootfs, and the
// SquashFS superblock at the rootfs offset.
func inspect(ctx context.Context, body []byte, result *Result) error {
	reader, err := gzip.NewReader(&ctxReader{ctx: ctx, r: bytes.NewReader(body)})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return violation("cannot decode the gzip stream")
	}
	var mbr [512]byte
	if _, err := io.ReadFull(reader, mbr[:]); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return violation("cannot read the partition table")
	}
	if mbr[510] != 0x55 || mbr[511] != 0xAA {
		return violation("missing DOS/MBR signature")
	}

	// Scan all four slots: stopping at the first zero slot would let an
	// entry hidden behind a gap bypass the rootfs selection and the
	// minimum-target calculation. Trailing zero slots are fine; a non-zero
	// entry after a zero one is a table hole and is rejected.
	parts := make([]Partition, 0, 4)
	hole := false
	for i := 0; i < 4; i++ {
		entry := mbr[446+16*i : 446+16*i+16]
		if isZeroEntry(entry) {
			hole = true
			continue
		}
		if hole {
			return violation("partition entries have a gap")
		}
		part := Partition{
			Type:  entry[4],
			Start: uint64(binary.LittleEndian.Uint32(entry[8:12])),
			Size:  uint64(binary.LittleEndian.Uint32(entry[12:16])),
		}
		if part.Start == 0 || part.Size == 0 {
			return violation("partition entry has a zero start or size")
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return violation("partition table has no entries")
	}
	for i := 1; i < len(parts); i++ {
		if parts[i].Start < parts[i-1].Start+parts[i-1].Size {
			return violation("partitions overlap or are out of order")
		}
	}

	rootfs := -1
	for i, part := range parts {
		if part.Type == 0x83 {
			if rootfs != -1 {
				return violation("more than one type-83 rootfs partition")
			}
			rootfs = i
		}
	}
	if rootfs == -1 {
		return violation("no type-83 rootfs partition")
	}

	result.Partitions = parts
	result.RootfsIndex = rootfs
	result.RootfsBytes = int64(parts[rootfs].Size * 512)
	var maxEnd uint64
	for _, part := range parts {
		if end := part.Start + part.Size; end > maxEnd {
			maxEnd = end
		}
	}
	result.MinTargetBytes = int64(maxEnd * 512)
	result.PartitionEndBeyondImage = maxEnd*512 > uint64(result.ExpandedBytes)

	offset := parts[rootfs].Start * 512
	// The first 512 bytes were consumed above; skip the remaining gap.
	if _, err := io.CopyN(io.Discard, reader, int64(offset)-512); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return violation("cannot reach the rootfs partition")
	}
	var superblock [96]byte
	if _, err := io.ReadFull(reader, superblock[:]); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return violation("cannot read the filesystem superblock")
	}
	if binary.LittleEndian.Uint32(superblock[0:4]) != 0x73717368 {
		return violation("rootfs partition does not hold a SquashFS superblock")
	}
	major := int(binary.LittleEndian.Uint16(superblock[28:30]))
	if major != 4 {
		return violation("unexpected SquashFS major version")
	}
	bytesUsed := binary.LittleEndian.Uint64(superblock[40:48])
	if bytesUsed > parts[rootfs].Size*512 {
		return violation("SquashFS bytes used exceeds the rootfs partition")
	}
	if offset+bytesUsed > uint64(result.ExpandedBytes) {
		return violation("SquashFS bytes used extends beyond the stored image")
	}
	result.SquashfsMajor = major
	result.SquashfsBytesUsed = int64(bytesUsed)
	return nil
}

func isZeroEntry(entry []byte) bool {
	for _, b := range entry {
		if b != 0 {
			return false
		}
	}
	return true
}
