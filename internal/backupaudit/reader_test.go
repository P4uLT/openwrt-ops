package backupaudit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entry describes one tar member for the test archive builder.
type entry struct {
	name     string
	typeflag byte
	size     int64
	content  []byte
	linkname string
	devmajor int64
	devminor int64
}

// writeArchive builds a .tar.gz under t.TempDir() from entries and returns
// its path.
func writeArchive(t *testing.T, entries []entry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "backup.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0o644,
			Size:     e.size,
			Typeflag: e.typeflag,
			Linkname: e.linkname,
			Devmajor: e.devmajor,
			Devminor: e.devminor,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if len(e.content) > 0 {
			if _, err := tw.Write(e.content); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func reg(name, content string) entry {
	return entry{name: name, typeflag: tar.TypeReg, size: int64(len(content)), content: []byte(content)}
}

// patchTypeflag rewrites one header's typeflag byte in a raw tar stream and
// fixes the tar checksum, for cases the writer normalizes.
func patchTypeflag(t *testing.T, raw []byte, hdrIndex int, flag byte) []byte {
	t.Helper()
	off := hdrIndex * 512
	if off+512 > len(raw) {
		t.Fatal("archive too short for header patch")
	}
	b := append([]byte(nil), raw...)
	b[off+156] = flag
	copy(b[off+148:off+156], []byte("        "))
	sum := 0
	for _, c := range b[off : off+512] {
		sum += int(c)
	}
	copy(b[off+148:off+156], fmt.Sprintf("%06o\x00 ", sum))
	return b
}

func truncateFile(t *testing.T, p string, size int64) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "truncated.tar.gz")
	if err := os.WriteFile(out, b[:size], 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

func corruptTrailer(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-6] ^= 0xff // inside the gzip CRC32 field
	out := filepath.Join(t.TempDir(), "corrupt-trailer.tar.gz")
	if err := os.WriteFile(out, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

func rawFile(t *testing.T, content []byte, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func gzippedFile(t *testing.T, raw []byte, name string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return rawFile(t, buf.Bytes(), name)
}

func TestWalk(t *testing.T) {
	type row struct {
		name       string
		path       string
		wantErr    bool
		wantVisits int
		wantMember []Member // full expectation for the happy path
	}
	happyEntries := []entry{
		reg("etc/banner", "banner\n"),
		reg("etc/config/dhcp", "config dhcp 'lan'\n"),
		reg("etc/rc.local", "#!/bin/sh\n"),
	}
	happyPath := writeArchive(t, happyEntries)

	rows := []row{
		{
			name: "happy path visits members in order",
			path: happyPath,
			wantMember: []Member{
				{Name: "etc/banner", Size: 7, Content: []byte("banner\n")},
				{Name: "etc/config/dhcp", Size: 18, Content: []byte("config dhcp 'lan'\n")},
				{Name: "etc/rc.local", Size: 10, Content: []byte("#!/bin/sh\n")},
			},
			wantVisits: 3,
		},
		{name: "missing file", path: filepath.Join(t.TempDir(), "absent.tar.gz"), wantErr: true},
		{name: "not gzip", path: rawFile(t, []byte("plain text, not gzip"), "not-gzip.tar.gz"), wantErr: true},
		{name: "not tar", path: rawFile(t, func() []byte {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			zw.Write([]byte("plain text, not tar"))
			zw.Close()
			return buf.Bytes()
		}(), "not-tar.tar.gz"), wantErr: true},
		{name: "truncated gzip stream", path: truncateFile(t, happyPath, 20), wantErr: true},
		{name: "truncated tar", path: func() string {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			tw := tar.NewWriter(zw)
			hdr := &tar.Header{Name: "etc/config/dhcp", Mode: 0o644, Size: 512, Typeflag: tar.TypeReg}
			if err := tw.WriteHeader(hdr); err != nil {
				t.Fatal(err)
			}
			// Cut the member mid-data: no tw.Close, the tar ends inside the
			// declared 512 bytes while the gzip trailer stays valid.
			tw.Write(bytes.Repeat([]byte("x"), 200))
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			return rawFile(t, buf.Bytes(), "truncated-tar.tar.gz")
		}(), wantErr: true},
		{name: "corrupt gzip trailer", path: corruptTrailer(t, happyPath), wantErr: true, wantVisits: 3},
		{name: "absolute path", path: writeArchive(t, []entry{{name: "/etc/passwd", typeflag: tar.TypeReg, size: 5, content: []byte("root\n")}}), wantErr: true},
		{name: "dotdot segment", path: writeArchive(t, []entry{reg("etc/../shadow", "x\n")}), wantErr: true},
		{name: "duplicate member", path: writeArchive(t, []entry{reg("etc/config/dhcp", "a\n"), reg("etc/config/dhcp", "b\n")}), wantErr: true, wantVisits: 1},
		{name: "empty member name", path: writeArchive(t, []entry{{name: "", typeflag: tar.TypeReg, size: 1, content: []byte("x")}}), wantErr: true},
		{name: "dot-slash directory entry", path: writeArchive(t, []entry{{name: "./", typeflag: tar.TypeDir}}), wantErr: true},
		{name: "hardlink member", path: writeArchive(t, []entry{{name: "etc/config/dhcp", typeflag: tar.TypeLink, linkname: "etc/config/dhcp"}}), wantErr: true},
		{name: "device member", path: writeArchive(t, []entry{{name: "dev/null", typeflag: tar.TypeChar, devmajor: 1, devminor: 3}}), wantErr: true},
		{
			name:    "member over per-member cap",
			path:    writeArchive(t, []entry{reg("etc/big", string(bytes.Repeat([]byte("a"), 8<<20+1)))}),
			wantErr: true,
		},
		{
			name: "member count over cap",
			path: func() string {
				entries := make([]entry, 4097)
				for i := range entries {
					entries[i] = reg(fmt.Sprintf("etc/f%d", i), "x")
				}
				return writeArchive(t, entries)
			}(),
			wantErr:    true,
			wantVisits: 4096,
		},
	}

	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			var got []Member
			err := Walk(r.path, func(m Member) error {
				got = append(got, m)
				return nil
			})
			if r.wantErr {
				if !errors.Is(err, ErrAudit) {
					t.Fatalf("want ErrAudit, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != r.wantVisits {
				t.Fatalf("want %d visits, got %d", r.wantVisits, len(got))
			}
			if r.wantMember != nil {
				if len(got) != len(r.wantMember) {
					t.Fatalf("want %d members, got %d", len(r.wantMember), len(got))
				}
				for i, want := range r.wantMember {
					if got[i].Name != want.Name || got[i].Size != want.Size || !bytes.Equal(got[i].Content, want.Content) {
						t.Fatalf("member %d: want %+v, got %+v", i, want, got[i])
					}
				}
			}
		})
	}
}

func TestWalkSymlinkMetadata(t *testing.T) {
	p := writeArchive(t, []entry{{name: "etc/banner-link", typeflag: tar.TypeSymlink, linkname: "../../SYNTHETIC-LINK-TARGET"}})
	var got []Member
	err := Walk(p, func(m Member) error {
		got = append(got, m)
		return nil
	})
	if err != nil {
		t.Fatalf("safe symlink metadata rejected: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want one symlink metadata record, got %d", len(got))
	}
	if got[0].Name != "etc/banner-link" || !got[0].Symlink || got[0].Size != 0 || len(got[0].Content) != 0 {
		t.Fatalf("unexpected symlink metadata: %+v", got[0])
	}
}

func TestWalkTotalCap(t *testing.T) {
	saved := maxTotalBytes
	t.Cleanup(func() { maxTotalBytes = saved })
	maxTotalBytes = 2048

	p := writeArchive(t, []entry{
		reg("etc/a", string(bytes.Repeat([]byte("a"), 1024))),
		reg("etc/b", string(bytes.Repeat([]byte("b"), 1024))),
		reg("etc/c", string(bytes.Repeat([]byte("c"), 1024))),
	})
	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit, got %v", err)
	}
	if visits != 2 {
		t.Fatalf("want 2 visits before the cap rejection, got %d", visits)
	}
}

func TestWalkDirectoryMembers(t *testing.T) {
	t.Run("regular directory is skipped", func(t *testing.T) {
		p := writeArchive(t, []entry{
			{name: "etc/", typeflag: tar.TypeDir},
			reg("etc/config/dhcp", "config dhcp 'lan'\n"),
		})
		var got []Member
		if err := Walk(p, func(m Member) error { got = append(got, m); return nil }); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].Name != "etc/config/dhcp" {
			t.Fatalf("want only the regular member, got %+v", got)
		}
	})

	t.Run("directory with nonzero size is rejected", func(t *testing.T) {
		var raw bytes.Buffer
		tw := tar.NewWriter(&raw)
		hdr := &tar.Header{Name: "etcdir", Mode: 0o644, Size: 512, Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(bytes.Repeat([]byte("x"), 512)); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		patched := patchTypeflag(t, raw.Bytes(), 0, tar.TypeDir)
		p := gzippedFile(t, patched, "dir-with-size.tar.gz")
		var visits int
		err := Walk(p, func(Member) error { visits++; return nil })
		if !errors.Is(err, ErrAudit) {
			t.Fatalf("want ErrAudit, got %v", err)
		}
		if visits != 0 {
			t.Fatalf("want no visits, got %d", visits)
		}
	})
}

func TestWalkTrailingData(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	hdr := &tar.Header{Name: "etc/banner", Mode: 0o644, Size: 7, Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	tw.Write([]byte("banner\n"))
	tw.Close()
	zw.Write([]byte("junk after tar end")) // same gzip member, after the tar terminator
	zw.Close()

	p := rawFile(t, buf.Bytes(), "trailing.tar.gz")
	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit, got %v", err)
	}
	if visits != 1 {
		t.Fatalf("want 1 visit before the trailing-data rejection, got %d", visits)
	}
}

func TestWalkRejectsEmptyGzipAndAcceptsEmptyTar(t *testing.T) {
	t.Run("empty gzip has no tar terminator", func(t *testing.T) {
		p := gzippedFile(t, nil, "empty-gzip.tar.gz")
		err := Walk(p, func(Member) error { t.Fatal("unexpected member"); return nil })
		if !errors.Is(err, ErrAudit) {
			t.Fatalf("want ErrAudit, got %v", err)
		}
	})

	t.Run("valid empty tar", func(t *testing.T) {
		p := writeArchive(t, nil)
		if err := Walk(p, func(Member) error { t.Fatal("unexpected member"); return nil }); err != nil {
			t.Fatalf("valid empty tar rejected: %v", err)
		}
	})
}

func TestWalkRejectsMissingTarTerminator(t *testing.T) {
	valid := writeArchive(t, []entry{reg("etc/banner", "banner\n")})
	raw := readGzipArchive(t, valid)
	if len(raw) < 1024 {
		t.Fatalf("valid tar too short: %d bytes", len(raw))
	}
	p := gzipArchive(t, raw[:len(raw)-1024], "missing-terminator.tar.gz")
	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit, got %v", err)
	}
	if visits != 1 {
		t.Fatalf("want member visited before missing terminator, got %d visits", visits)
	}
}

func TestWalkAccepts10240ByteZeroPadding(t *testing.T) {
	valid := writeArchive(t, []entry{reg("etc/banner", "banner\n")})
	raw := readGzipArchive(t, valid)
	if len(raw) > 10240 {
		t.Fatalf("test tar unexpectedly exceeds 10240 bytes: %d", len(raw))
	}
	raw = append(raw, bytes.Repeat([]byte{0}, 10240-len(raw))...)
	p := gzipArchive(t, raw, "padded.tar.gz")
	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if err != nil {
		t.Fatalf("valid zero-padded tar rejected: %v", err)
	}
	if visits != 1 {
		t.Fatalf("want 1 visited member, got %d", visits)
	}
}

func readGzipArchive(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if err := zr.Close(); err != nil {
		t.Fatal(err)
	}
	return raw
}

func gzipArchive(t *testing.T, raw []byte, name string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return rawFile(t, buf.Bytes(), name)
}

func TestWalkRejectsNonRegularInput(t *testing.T) {
	err := Walk(t.TempDir(), func(Member) error { t.Fatal("unexpected member"); return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit, got %v", err)
	}
	if !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("want non-regular input rejection before gzip parsing, got %v", err)
	}
}

func TestWalkCompressedInputLimit(t *testing.T) {
	p := writeArchive(t, []entry{reg("etc/banner", "banner\n")})
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	saved := maxCompressedBytes
	t.Cleanup(func() { maxCompressedBytes = saved })
	maxCompressedBytes = info.Size() - 1

	var visits int
	err = Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit for compressed input over cap, got %v", err)
	}
	if visits != 0 {
		t.Fatalf("compressed input cap must reject before visiting members, got %d", visits)
	}
}

func TestWalkExpandedStreamLimit(t *testing.T) {
	p := writeArchive(t, []entry{reg("etc/banner", "banner\n")})
	saved := maxExpandedBytes
	t.Cleanup(func() { maxExpandedBytes = saved })
	maxExpandedBytes = 1024

	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit for expanded stream over cap, got %v", err)
	}
}

func TestWalkRepeatedPAXMetadataCountsTowardExpandedLimit(t *testing.T) {
	p := writePAXArchive(t, 8, 256)
	raw := readGzipArchive(t, p)
	if len(raw) <= 4096 {
		t.Fatalf("test archive should exceed 4096 bytes due to metadata: %d", len(raw))
	}
	saved := maxExpandedBytes
	t.Cleanup(func() { maxExpandedBytes = saved })
	maxExpandedBytes = 4096

	var visits int
	err := Walk(p, func(Member) error { visits++; return nil })
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit for repeated PAX metadata over cap, got %v", err)
	}
}

func FuzzWalk(f *testing.F) {
	f.Add([]byte("not gzip"))
	f.Add(gzipTarSeed(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		if int64(len(data)) > maxCompressedBytes {
			t.Skip()
		}
		p := filepath.Join(t.TempDir(), "fuzz.tar.gz")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		err := Walk(p, func(Member) error { return nil })
		if err != nil && !errors.Is(err, ErrAudit) {
			t.Fatalf("Walk returned unclassified error: %v", err)
		}
	})
}

func gzipTarSeed(tb testing.TB) []byte {
	tb.Helper()
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{Name: "etc/banner", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
		tb.Fatal(err)
	}
	if _, err := tw.Write([]byte("x")); err != nil {
		tb.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		tb.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return compressed.Bytes()
}

func writePAXArchive(t *testing.T, members, valueSize int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pax.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	tw := tar.NewWriter(zw)
	value := strings.Repeat("x", valueSize)
	for i := 0; i < members; i++ {
		hdr := &tar.Header{
			Name:     fmt.Sprintf("etc/pax-%d", i),
			Mode:     0o644,
			Size:     1,
			Typeflag: tar.TypeReg,
			Format:   tar.FormatPAX,
			PAXRecords: map[string]string{
				"comment": value,
			},
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}
