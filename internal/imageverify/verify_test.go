package imageverify

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Synthetic fixture geometry, mirroring the rpi-4 layout: a 64 MiB boot
// partition and a 1 MiB rootfs partition beyond the stored image end.
const (
	bootStart         = uint64(8192)
	bootSize          = uint64(131072)
	rootfsType        = byte(0x83)
	rootfsStartSector = uint64(147456)
	rootfsSizeSectors = uint64(2048)
	rootfsOffset      = rootfsStartSector * 512
)

func fixtureParts() []Partition {
	return []Partition{
		{Start: bootStart, Size: bootSize, Type: 0x0C},
		{Start: rootfsStartSector, Size: rootfsSizeSectors, Type: rootfsType},
	}
}

// rawImage lays out a synthetic uncompressed image: 512-byte MBR (entries at
// 446, signature 0x55AA at 510), zero padding, and an hsqs v4 superblock at
// superblockAt declaring bytesUsed (no superblock when superblockAt is 0),
// truncated to imageEnd.
func rawImage(parts []Partition, superblockAt, bytesUsed, imageEnd uint64) []byte {
	raw := make([]byte, imageEnd)
	for i, part := range parts {
		entry := raw[446+16*i : 446+16*i+16]
		entry[4] = part.Type
		binary.LittleEndian.PutUint32(entry[8:12], uint32(part.Start))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(part.Size))
	}
	raw[510], raw[511] = 0x55, 0xAA
	if superblockAt != 0 {
		sb := raw[superblockAt : superblockAt+96]
		binary.LittleEndian.PutUint32(sb[0:4], 0x73717368) // "hsqs"
		binary.LittleEndian.PutUint32(sb[24:28], 262144)   // block size
		binary.LittleEndian.PutUint16(sb[28:30], 4)        // major version
		binary.LittleEndian.PutUint64(sb[40:48], bytesUsed)
	}
	return raw
}

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// buildImage is the plan-pinned helper: the superblock declares exactly the
// bytes stored from its offset to imageEnd.
func buildImage(parts []Partition, superblockAt, imageEnd uint64) []byte {
	return gzipBytes(rawImage(parts, superblockAt, imageEnd-superblockAt, imageEnd))
}

func writeTemp(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "image.img.gz")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyValidPadded(t *testing.T) {
	raw := rawImage(fixtureParts(), rootfsOffset, 4096, rootfsOffset+4096)
	path := writeTemp(t, gzipBytes(raw))
	res, err := Verify(path, Options{})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if res.RootfsIndex != 1 {
		t.Fatalf("RootfsIndex = %d, want 1", res.RootfsIndex)
	}
	if res.RootfsBytes != 2048*512 {
		t.Fatalf("RootfsBytes = %d, want %d", res.RootfsBytes, 2048*512)
	}
	if res.MinTargetBytes != (147456+2048)*512 {
		t.Fatalf("MinTargetBytes = %d, want %d", res.MinTargetBytes, (147456+2048)*512)
	}
	if !res.PartitionEndBeyondImage {
		t.Fatal("padded partition end must be flagged, not rejected")
	}
	if res.SquashfsMajor != 4 {
		t.Fatalf("SquashfsMajor = %d, want 4", res.SquashfsMajor)
	}
	if res.SquashfsBytesUsed != 4096 {
		t.Fatalf("SquashfsBytesUsed = %d, want 4096", res.SquashfsBytesUsed)
	}
	sum := sha256.Sum256(raw)
	if res.ExpandedSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("ExpandedSHA256 = %q, want %q", res.ExpandedSHA256, hex.EncodeToString(sum[:]))
	}
	if res.GzipBytes != int64(len(gzipBytes(raw))) {
		t.Fatalf("GzipBytes = %d, want the stored file size", res.GzipBytes)
	}
	if res.ExpandedBytes != int64(len(raw)) {
		t.Fatalf("ExpandedBytes = %d, want %d", res.ExpandedBytes, len(raw))
	}
	if len(res.Partitions) != 2 {
		t.Fatalf("Partitions = %v, want the two fixture entries", res.Partitions)
	}
}

func TestVerifyHashIsOfCompressedFile(t *testing.T) {
	raw := rawImage(fixtureParts(), rootfsOffset, 4096, rootfsOffset+4096)
	sum := sha256.Sum256(raw) // hash of the EXPANDED content, not the file
	path := writeTemp(t, gzipBytes(raw))
	res, err := Verify(path, Options{ExpectedSHA256: hex.EncodeToString(sum[:])})
	if err == nil || !errors.Is(err, ErrImage) {
		t.Fatalf("expected ErrImage for the expanded-content hash, got res=%v err=%v", res, err)
	}
	if res != nil {
		t.Fatal("no result expected on rejection")
	}
}

func TestVerifyBoundEnforced(t *testing.T) {
	img := buildImage(fixtureParts(), rootfsOffset, rootfsOffset+4096)
	path := writeTemp(t, img)
	res, err := Verify(path, Options{MaxExpandBytes: 512})
	if err == nil || !errors.Is(err, ErrImage) {
		t.Fatalf("expected ErrImage while streaming past the bound, got res=%v err=%v", res, err)
	}
}

func TestVerifyRejections(t *testing.T) {
	validRaw := func() []byte {
		return rawImage(fixtureParts(), rootfsOffset, 4096, rootfsOffset+4096)
	}
	notGzip := []byte("not a gzip stream, just plain synthetic text")
	truncated := func() []byte {
		img := gzipBytes(validRaw())
		return img[:len(img)-8] // cut CRC and size trailer
	}
	noSignature := func() []byte {
		raw := validRaw()
		raw[510], raw[511] = 0, 0
		return gzipBytes(raw)
	}
	zeroPartitions := gzipBytes(rawImage(nil, 0, 0, 4096))
	duplicatedRootfs := func() []byte {
		parts := append(fixtureParts(), Partition{Start: 149504, Size: 2048, Type: rootfsType})
		return buildImage(parts, rootfsOffset, rootfsOffset+4096)
	}
	noRootfs := gzipBytes(rawImage([]Partition{{Start: bootStart, Size: bootSize, Type: 0x0C}}, 0, 0, 1<<20))
	overlapping := func() []byte {
		parts := append(fixtureParts(), Partition{Start: 149000, Size: 2048, Type: rootfsType})
		return buildImage(parts, rootfsOffset, rootfsOffset+4096)
	}
	missingMagic := buildImage(fixtureParts(), 0, rootfsOffset+4096)
	bytesUsedExceedsRootfs := rawImage(fixtureParts(), rootfsOffset, 2*1024*1024, rootfsOffset+2*1024*1024+4096)
	bytesUsedBeyondImage := rawImage(fixtureParts(), rootfsOffset, 8192, rootfsOffset+4096)
	// Move the rootfs entry past a zero slot: the table has a hole.
	entryBehindGapRaw := func(slot int) []byte {
		raw := validRaw()
		copy(raw[446+16*slot:446+16*slot+16], raw[446+16*1:446+16*1+16])
		clear(raw[446+16*1 : 446+16*1+16])
		return raw
	}
	gappedTable := gzipBytes(entryBehindGapRaw(2))
	hiddenDuplicate := func() []byte {
		raw := entryBehindGapRaw(2)
		copy(raw[446+16*3:446+16*3+16], raw[446+16*2:446+16*2+16])
		return gzipBytes(raw)
	}

	for _, tc := range []struct {
		name    string
		content []byte
		wantMsg string // the named failing check, not just the sentinel
	}{
		{name: "not gzip", content: notGzip, wantMsg: "cannot decode the gzip stream"},
		{name: "truncated gzip", content: truncated(), wantMsg: "failed its integrity check"},
		{name: "mbr signature missing", content: noSignature(), wantMsg: "missing DOS/MBR signature"},
		{name: "zero partitions", content: zeroPartitions, wantMsg: "partition table has no entries"},
		{name: "duplicated type-83 rootfs", content: duplicatedRootfs(), wantMsg: "more than one type-83 rootfs partition"},
		{name: "no type-83 rootfs", content: noRootfs, wantMsg: "no type-83 rootfs partition"},
		{name: "overlapping partitions", content: overlapping(), wantMsg: "overlap or are out of order"},
		{name: "partition table gap", content: gappedTable, wantMsg: "partition entries have a gap"},
		{name: "duplicated rootfs hidden by a gap", content: hiddenDuplicate(), wantMsg: "partition entries have a gap"},
		{name: "missing hsqs magic", content: missingMagic, wantMsg: "does not hold a SquashFS superblock"},
		{name: "bytes used exceeds rootfs", content: gzipBytes(bytesUsedExceedsRootfs), wantMsg: "exceeds the rootfs partition"},
		{name: "bytes used beyond stored image", content: gzipBytes(bytesUsedBeyondImage), wantMsg: "beyond the stored image"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTemp(t, tc.content)
			res, err := Verify(path, Options{})
			if err == nil || !errors.Is(err, ErrImage) {
				t.Fatalf("expected ErrImage, got res=%v err=%v", res, err)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error %q must name %q", err.Error(), tc.wantMsg)
			}
			if res != nil {
				t.Fatal("no result expected on rejection")
			}
		})
	}
}

// TestVerifyNonRegularInputs pins the regular-local-files contract: a
// directory or FIFO is rejected by name, and a FIFO must not block Verify.
func TestVerifyNonRegularInputs(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		res, err := Verify(t.TempDir(), Options{})
		if err == nil || !errors.Is(err, ErrImage) {
			t.Fatalf("expected ErrImage, got res=%v err=%v", res, err)
		}
		if !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("error %q must name the regular-file check", err.Error())
		}
	})
	t.Run("fifo", func(t *testing.T) {
		fifo := filepath.Join(t.TempDir(), "fifo.img.gz")
		if err := syscall.Mkfifo(fifo, 0600); err != nil {
			t.Fatal(err)
		}
		type outcome struct {
			res *Result
			err error
		}
		done := make(chan outcome, 1)
		go func() {
			res, err := Verify(fifo, Options{})
			done <- outcome{res, err}
		}()
		select {
		case out := <-done:
			if out.err == nil || !errors.Is(out.err, ErrImage) {
				t.Fatalf("expected ErrImage, got res=%v err=%v", out.res, out.err)
			}
			if !strings.Contains(out.err.Error(), "not a regular file") {
				t.Fatalf("error %q must name the regular-file check", out.err.Error())
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Verify blocked on a FIFO instead of rejecting it")
		}
	})
}

func TestVerifyContextCancellation(t *testing.T) {
	t.Run("opening either gzip reader preserves cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		t.Run("expand", func(t *testing.T) {
			if _, _, err := expand(ctx, nil, 1024); !errors.Is(err, context.Canceled) {
				t.Fatalf("expand returned %v, want cancellation", err)
			}
		})
		t.Run("inspect", func(t *testing.T) {
			if err := inspect(ctx, nil, &Result{}); !errors.Is(err, context.Canceled) {
				t.Fatalf("inspect returned %v, want cancellation", err)
			}
		})
	})

	t.Run("canceled context is honored", func(t *testing.T) {
		path := writeTemp(t, buildImage(fixtureParts(), rootfsOffset, rootfsOffset+4096))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := VerifyContext(ctx, path, Options{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})

	t.Run("nil context behaves as background", func(t *testing.T) {
		path := writeTemp(t, buildImage(fixtureParts(), rootfsOffset, rootfsOffset+4096))
		if _, err := VerifyContext(nil, path, Options{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("cancel during verifier reads", func(t *testing.T) {
		// A 256 MiB mostly-zero expanded image keeps the verifier busy
		// long enough that a 2 ms cancel lands mid-read, not after it.
		path := writeTemp(t, gzipBytes(rawImage(fixtureParts(), rootfsOffset, 4096, 256<<20)))
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(2 * time.Millisecond)
			cancel()
		}()
		if _, err := VerifyContext(ctx, path, Options{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}
