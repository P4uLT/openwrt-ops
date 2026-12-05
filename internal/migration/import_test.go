package migration

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type archiveEntry struct {
	name    string
	kind    byte
	content string
}

func archiveTar(t *testing.T, entries ...archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, entry := range entries {
		hdr := &tar.Header{Name: entry.name, Typeflag: entry.kind, Mode: 0600, Size: int64(len(entry.content))}
		if entry.kind == tar.TypeSymlink {
			hdr.Linkname = "sensitive-sentinel"
		}
		if err := w.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(entry.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func archiveGzip(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImportBackup(t *testing.T) {
	const content = "config host\n option mac '02:00:00:00:00:01'\n option ip '192.0.2.10'\n"
	valid := archiveEntry{"./etc/config/dhcp", tar.TypeReg, content}
	makeArchive := func(entries ...archiveEntry) []byte { return archiveGzip(t, archiveTar(t, entries...)) }
	good := makeArchive(valid)
	badTar := archiveTar(t, valid)
	copy(badTar[len(badTar)-1024:], "sensitive-sentinel")
	badGzip := append([]byte(nil), good...)
	badGzip[len(badGzip)-8] ^= 0xff
	var zipData bytes.Buffer
	zw := zip.NewWriter(&zipData)
	if _, err := zw.Create("etc/config/dhcp"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pick := SelectionFile{Version: 1, Select: []Selection{{Type: "host", Index: 0, ID: "node"}}}
	for _, tc := range []struct {
		name string
		data []byte
		want bool
	}{
		{"cleaned member", good, true},
		{"absent", makeArchive(archiveEntry{"etc/config/sensitive-sentinel", tar.TypeReg, content}), false},
		{"directory", makeArchive(archiveEntry{"etc/config/dhcp/", tar.TypeDir, ""}), false},
		{"direct symlink", makeArchive(archiveEntry{"etc/config/dhcp", tar.TypeSymlink, ""}), false},
		{"ancestor etc first", makeArchive(archiveEntry{"./etc", tar.TypeSymlink, ""}, valid), false},
		{"ancestor config late", makeArchive(valid, archiveEntry{"etc/config", tar.TypeSymlink, ""}), false},
		{"duplicate cleaned path", makeArchive(valid, archiveEntry{"etc/config/dhcp", tar.TypeReg, content}), false},
		{"traversal late", makeArchive(valid, archiveEntry{"../sensitive-sentinel", tar.TypeReg, content}), false},
		{"malformed late header", archiveGzip(t, badTar), false},
		{"damaged gzip trailer", badGzip, false},
		{"ZIP", zipData.Bytes(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "sensitive-sentinel.tar.gz")
			if err := os.WriteFile(source, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := ImportBackup(source, pick)
			current, readErr := os.ReadFile(source)
			if readErr != nil || !bytes.Equal(current, tc.data) {
				t.Fatal("source bytes changed")
			}
			if tc.want {
				if err != nil || len(got.Records) != 1 || got.Records[0].ID != "node" || got.Records[0].IPv4 != "192.0.2.10" {
					t.Fatalf("valid clean member rejected: %v", err)
				}
			} else if err == nil || got.Version != 0 || got.Records != nil || strings.Contains(err.Error(), "sensitive-sentinel") || strings.Contains(err.Error(), "192.0.2.10") || strings.Contains(err.Error(), "etc/config/dhcp") {
				t.Fatalf("expected empty candidate and class-only error: %v", err)
			}
		})
	}
}
