package asuclient

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// Synthetic fetch fixture geometry: a compact MBR image with a small boot
// partition and a table-declared 1024 MiB rootfs holding an hsqs v4
// superblock. Expanded it is under 2 MiB; the rootfs is padding beyond
// the stored image, which is the native layout, not corruption.
const (
	syntheticBootStart   = uint64(2048)
	syntheticBootSize    = uint64(1024)
	syntheticRootfsStart = uint64(3072)
	syntheticRootfsSize  = uint64(2097152) // 1024 MiB
)

var syntheticRootfsOffset = syntheticRootfsStart * 512

// syntheticMinTarget is the minimum target size implied by the fixture's
// partition table.
var syntheticMinTarget = int64((syntheticRootfsStart + syntheticRootfsSize) * 512)

func syntheticImageGzip() []byte {
	raw := make([]byte, syntheticRootfsOffset+96)
	entry := func(i int, start, size uint64, typ byte) {
		e := raw[446+16*i : 446+16*i+16]
		e[4] = typ
		binary.LittleEndian.PutUint32(e[8:12], uint32(start))
		binary.LittleEndian.PutUint32(e[12:16], uint32(size))
	}
	entry(0, syntheticBootStart, syntheticBootSize, 0x0C)
	entry(1, syntheticRootfsStart, syntheticRootfsSize, 0x83)
	raw[510], raw[511] = 0x55, 0xAA
	sb := raw[syntheticRootfsOffset : syntheticRootfsOffset+96]
	binary.LittleEndian.PutUint32(sb[0:4], 0x73717368) // "hsqs"
	binary.LittleEndian.PutUint16(sb[28:30], 4)
	binary.LittleEndian.PutUint64(sb[40:48], 64)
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

// syntheticImageGzipRootfsMiB builds a fixture whose rootfs partition
// declares rootfsMiB instead of 1024.
func syntheticImageGzipRootfsMiB(rootfsMiB uint64) []byte {
	raw := make([]byte, syntheticRootfsOffset+96)
	e := raw[446 : 446+16]
	e[4] = 0x0C
	binary.LittleEndian.PutUint32(e[8:12], uint32(syntheticBootStart))
	binary.LittleEndian.PutUint32(e[12:16], uint32(syntheticBootSize))
	e2 := raw[446+16 : 446+32]
	e2[4] = 0x83
	binary.LittleEndian.PutUint32(e2[8:12], uint32(syntheticRootfsStart))
	binary.LittleEndian.PutUint32(e2[12:16], uint32(rootfsMiB*2048))
	raw[510], raw[511] = 0x55, 0xAA
	sb := raw[syntheticRootfsOffset : syntheticRootfsOffset+96]
	binary.LittleEndian.PutUint32(sb[0:4], 0x73717368)
	binary.LittleEndian.PutUint16(sb[28:30], 4)
	binary.LittleEndian.PutUint64(sb[40:48], 64)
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

const (
	syntheticBinDir = "synthetic-bin"
	syntheticName   = "openwrt-synthetic-rpi-4-squashfs-factory.img.gz"
)

func hexSHA(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// fetchDoneBody renders a completed-build document. The identity fields
// default to the supported RPi4 values; callers override them per case.
func fetchDoneBody(binDir, target, requestTarget, profile, images string) string {
	return `{"status":200,"detail":"done","imagebuilder_status":"done",` +
		`"target":"` + target + `","bin_dir":"` + binDir + `",` +
		`"request":{"target":"` + requestTarget + `","profile":"` + profile + `"},` +
		`"images":[` + images + `]}`
}

func standardDoneBody() string {
	return fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", standardImages())
}

func factoryImageEntry(name string, size int64, sha string) string {
	return fmt.Sprintf(`{"name":%q,"type":"factory","filesystem":"squashfs","sha256":%q,"size":%d}`, name, sha, size)
}

func standardImages() string {
	image := syntheticImageGzip()
	decoy := `{"name":"openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz","type":"sysupgrade","filesystem":"ext4","sha256":"` + hex64b + `","size":8388608}`
	return factoryImageEntry(syntheticName, int64(len(image)), hexSHA(image)) + "," + decoy
}

// fetchServer serves the build document at /api/v1/build/<id> and one
// artifact at /store/<bin_dir>/<name>, recording every request path.
type fetchServer struct {
	mu     sync.Mutex
	paths  []string
	status func(w http.ResponseWriter, r *http.Request) // build document
	// artifact serves /store/...; nil serves the standard image bytes.
	artifact func(w http.ResponseWriter, r *http.Request)
}

func (s *fetchServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.paths = append(s.paths, r.URL.Path)
	status, artifact := s.status, s.artifact
	s.mu.Unlock()
	if status == nil && strings.HasPrefix(r.URL.Path, "/api/v1/build/") {
		respond(w, http.StatusOK, standardDoneBody())
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/v1/build/") {
		status(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/store/") {
		if artifact == nil {
			image := syntheticImageGzip()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			w.Write(image)
			return
		}
		artifact(w, r)
		return
	}
	http.NotFound(w, r)
}

func (s *fetchServer) countPaths(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, p := range s.paths {
		if strings.HasPrefix(p, prefix) {
			total++
		}
	}
	return total
}

func (s *fetchServer) total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.paths)
}

// dirState lists the destination directory: no file must survive a
// rejection, and only the published file may survive a success.
func dirState(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestFetchSelectsSingleFactory(t *testing.T) {
	server := &fetchServer{}
	client, _ := newTestClient(t, server)
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.img.gz")

	image := syntheticImageGzip()
	result, err := client.Fetch(context.Background(), syntheticID, dest)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.RootfsBytes != 1024<<20 {
		t.Fatalf("rootfs=%d", result.RootfsBytes)
	}
	if result.MinTargetBytes != syntheticMinTarget {
		t.Fatalf("min target=%d", result.MinTargetBytes)
	}
	if got := server.countPaths("/api/v1/build/"); got != 1 {
		t.Fatalf("expected one status GET, got %d", got)
	}
	if got := server.countPaths("/store/"); got != 1 {
		t.Fatalf("expected one artifact GET, got %d", got)
	}
	wantPath := "/store/" + syntheticBinDir + "/" + syntheticName
	server.mu.Lock()
	found := false
	for _, p := range server.paths {
		if p == wantPath {
			found = true
		}
	}
	server.mu.Unlock()
	if !found {
		t.Fatalf("artifact path never requested: %v", server.paths)
	}
	published, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("no published file: %v", err)
	}
	if !bytes.Equal(published, image) {
		t.Fatal("published bytes differ from the artifact")
	}
	if names := dirState(t, dir); len(names) != 1 || names[0] != "out.img.gz" {
		t.Fatalf("destination dir must hold only the published file, got %v", names)
	}
}

func TestFetchAcceptsBinaryArtifact(t *testing.T) {
	image := syntheticImageGzip()
	server := &fetchServer{artifact: func(w http.ResponseWriter, r *http.Request) {
		// An image response cannot satisfy a JSON-only Accept header.
		if r.Header.Get("Accept") == "application/json" {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(image)
	}}
	client, _ := newTestClient(t, server)
	destination := filepath.Join(t.TempDir(), "out.img.gz")
	if _, err := client.Fetch(context.Background(), syntheticID, destination); err != nil {
		t.Fatalf("fetch could not download a binary image: %v", err)
	}
	if got, err := os.ReadFile(destination); err != nil || !bytes.Equal(got, image) {
		t.Fatalf("published image differs from the artifact: %v", err)
	}
}

func TestFetchIgnoresExt4FactoryDecoy(t *testing.T) {
	// The contract is exactly one squashfs factory entry. An ext4
	// factory decoy is not a match, not an ambiguity: the fetch still
	// selects the squashfs factory and downloads only that artifact.
	image := syntheticImageGzip()
	decoy := fmt.Sprintf(`{"name":"openwrt-synthetic-rpi-4-ext4-factory.img.gz","type":"factory","filesystem":"ext4","sha256":%q,"size":%d}`, hex64b, int64(len(image)))
	images := factoryImageEntry(syntheticName, int64(len(image)), hexSHA(image)) + "," + decoy
	server := &fetchServer{status: func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", images))
	}}
	client, _ := newTestClient(t, server)
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.img.gz")
	if _, err := client.Fetch(context.Background(), syntheticID, dest); err != nil {
		t.Fatalf("unexpected rejection: %v", err)
	}
	server.mu.Lock()
	paths := append([]string{}, server.paths...)
	server.mu.Unlock()
	if len(paths) != 2 || !strings.HasSuffix(paths[1], "/"+syntheticName) {
		t.Fatalf("expected only the squashfs factory artifact, got %v", paths)
	}
	published, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(published, image) {
		t.Fatalf("published bytes differ: %v", err)
	}
}

func TestFetchArtifactPathAndIdentity(t *testing.T) {
	image := syntheticImageGzip()
	for _, tc := range []struct {
		name    string
		images  string
		body    string
		noStore bool
	}{
		{name: "wrong request target", body: fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2712", "rpi-4", standardImages()), noStore: true},
		{name: "wrong top-level target", body: fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2712", "bcm27xx/bcm2711", "rpi-4", standardImages()), noStore: true},
		{name: "wrong profile", body: fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-3", standardImages()), noStore: true},
		{name: "conflicting request profile keys", body: strings.Replace(standardDoneBody(), `"profile":"rpi-4"`, `"profile":"rpi-3","profile":"rpi-4"`, 1), noStore: true},
		{name: "case folded image name", images: strings.Replace(standardImages(), `"name":`, `"NAME":`, 1), noStore: true},
		{name: "duplicate image arrays", body: strings.Replace(standardDoneBody(), `"images":`, `"images":[],"images":`, 1), noStore: true},
		{name: "duplicate factory entries", images: func() string {
			entry := factoryImageEntry(syntheticName, int64(len(image)), hexSHA(image))
			return entry + "," + entry
		}(), noStore: true},
		{name: "no factory entry", images: `{"name":"openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz","type":"sysupgrade","filesystem":"ext4","sha256":"` + hex64b + `","size":8388608}`, noStore: true},
		{name: "parent traversal name", images: fetchImagesWithName("../evil.img.gz", image), noStore: true},
		{name: "separator in name", images: fetchImagesWithName("a/b.img.gz", image), noStore: true},
		{name: "dotfile name", images: fetchImagesWithName(".hidden.img.gz", image), noStore: true},
		{name: "space in name", images: fetchImagesWithName("img img.img.gz", image), noStore: true},
		{name: "encoded separator in name", images: fetchImagesWithName("img%2fetc.img.gz", image), noStore: true},
		{name: "query in name", images: fetchImagesWithName("img.img.gz?x=1", image), noStore: true},
		{name: "fragment in name", images: fetchImagesWithName("img.img.gz#f", image), noStore: true},
		{name: "not img.gz", images: fetchImagesWithName("openwrt.zip", image), noStore: true},
		{name: "parent traversal bin dir", body: fetchDoneBody("../up", "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", standardImages()), noStore: true},
		{name: "separator in bin dir", body: fetchDoneBody("a/b", "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", standardImages()), noStore: true},
		{name: "zero size", images: fetchImagesWithSize(0, image), noStore: true},
		{name: "oversize", images: fetchImagesWithSize(257<<20, image), noStore: true},
		{name: "negative size", images: fetchImagesWithSize(-1, image), noStore: true},
		{name: "bad digest", images: fetchImagesWithDigest(strings.Repeat("z", 64), image), noStore: true},
		{name: "short digest", images: fetchImagesWithDigest(hex64a[:63], image), noStore: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body string
			if tc.images != "" {
				body = fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", tc.images)
			} else {
				body = tc.body
			}
			server := &fetchServer{status: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, body)
			}}
			client, _ := newTestClient(t, server)
			dir := t.TempDir()
			dest := filepath.Join(dir, "out.img.gz")
			if _, err := client.Fetch(context.Background(), syntheticID, dest); err == nil {
				t.Fatal("expected a rejection")
			}
			if tc.noStore && server.countPaths("/store/") != 0 {
				t.Fatalf("reached the store: %v", server.paths)
			}
			if names := dirState(t, dir); len(names) != 0 {
				t.Fatalf("rejection left files behind: %v", names)
			}
		})
	}
}

func fetchImagesWithName(name string, image []byte) string {
	return factoryImageEntry(name, int64(len(image)), hexSHA(image))
}

func fetchImagesWithSize(size int64, image []byte) string {
	return factoryImageEntry(syntheticName, size, hexSHA(image))
}

func fetchImagesWithDigest(sha string, image []byte) string {
	return factoryImageEntry(syntheticName, int64(len(image)), sha)
}

func TestFetchRejectsBadBody(t *testing.T) {
	image := syntheticImageGzip()

	t.Run("pending build refuses before any download", func(t *testing.T) {
		server := &fetchServer{status: func(w http.ResponseWriter, r *http.Request) {
			respond(w, http.StatusAccepted, `{"detail":"queued","queue_position":0}`)
		}}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
			t.Fatal("expected incomplete build to be refused")
		}
		if got := server.countPaths("/store/"); got != 0 {
			t.Fatalf("store reached %d times", got)
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("refusal left files behind: %v", names)
		}
	})

	t.Run("artifact redirect is refused without following", func(t *testing.T) {
		var targetHits atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			targetHits.Add(1)
			w.Write(image)
		}))
		defer other.Close()
		server := &fetchServer{artifact: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/evil.img.gz", http.StatusFound)
		}}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
			t.Fatal("expected the redirect to be rejected")
		}
		if got := targetHits.Load(); got != 0 {
			t.Fatalf("redirect target contacted %d times", got)
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("rejection left files behind: %v", names)
		}
	})

	for _, tc := range []struct {
		name    string
		serve   func(w http.ResponseWriter, r *http.Request)
		declare int64
	}{
		{name: "truncated artifact", declare: int64(len(image)), serve: func(w http.ResponseWriter, r *http.Request) {
			w.Write(image[:len(image)/2])
		}},
		{name: "surplus bytes", declare: int64(len(image)), serve: func(w http.ResponseWriter, r *http.Request) {
			w.Write(append(append([]byte{}, image...), 0))
		}},
		{name: "artifact not found", declare: int64(len(image)), serve: func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			image := syntheticImageGzip()
			server := &fetchServer{
				status: func(w http.ResponseWriter, r *http.Request) {
					respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", factoryImageEntry(syntheticName, tc.declare, hexSHA(image))))
				},
				artifact: tc.serve,
			}
			client, _ := newTestClient(t, server)
			dir := t.TempDir()
			if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
				t.Fatal("expected a rejection")
			}
			if names := dirState(t, dir); len(names) != 0 {
				t.Fatalf("rejection left files behind: %v", names)
			}
		})
	}

	t.Run("wrong digest", func(t *testing.T) {
		other := syntheticImageGzipRootfsMiB(1024)
		other = append(other, 0) // different bytes, same declared size class
		server := &fetchServer{
			status: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", factoryImageEntry(syntheticName, int64(len(other)), hexSHA(image))))
			},
			artifact: func(w http.ResponseWriter, r *http.Request) {
				w.Write(other)
			},
		}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
			t.Fatal("expected the digest mismatch to be rejected")
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("rejection left files behind: %v", names)
		}
	})

	t.Run("valid digest with bad layout", func(t *testing.T) {
		garbage := []byte("not a gzip stream, just plain synthetic text")
		server := &fetchServer{
			status: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", factoryImageEntry(syntheticName, int64(len(garbage)), hexSHA(garbage))))
			},
			artifact: func(w http.ResponseWriter, r *http.Request) {
				w.Write(garbage)
			},
		}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
			t.Fatal("expected the bad layout to be rejected")
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("rejection left files behind: %v", names)
		}
	})

	t.Run("1023 MiB rootfs is refused", func(t *testing.T) {
		shortImage := syntheticImageGzipRootfsMiB(1023)
		server := &fetchServer{
			status: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", factoryImageEntry(syntheticName, int64(len(shortImage)), hexSHA(shortImage))))
			},
			artifact: func(w http.ResponseWriter, r *http.Request) {
				w.Write(shortImage)
			},
		}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		if _, err := client.Fetch(context.Background(), syntheticID, filepath.Join(dir, "out.img.gz")); err == nil {
			t.Fatal("expected the 1023 MiB rootfs to be refused")
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("rejection left files behind: %v", names)
		}
	})
}

func TestFetchNoClobber(t *testing.T) {
	t.Run("existing destination refuses before any request", func(t *testing.T) {
		server := &fetchServer{}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		dest := filepath.Join(dir, "out.img.gz")
		original := []byte("original synthetic bytes")
		if err := os.WriteFile(dest, original, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Fetch(context.Background(), syntheticID, dest); err == nil {
			t.Fatal("expected an existing destination to be refused")
		}
		if got := server.total(); got != 0 {
			t.Fatalf("existing destination still made %d requests", got)
		}
		current, err := os.ReadFile(dest)
		if err != nil || !bytes.Equal(current, original) {
			t.Fatalf("original destination changed: %q", current)
		}
	})

	t.Run("dangling symlink destination is refused", func(t *testing.T) {
		server := &fetchServer{}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		dest := filepath.Join(dir, "out.img.gz")
		if err := os.Symlink(filepath.Join(dir, "missing"), dest); err != nil {
			t.Skip("platform without symlinks")
		}
		if _, err := client.Fetch(context.Background(), syntheticID, dest); err == nil {
			t.Fatal("expected a dangling symlink destination to be refused")
		}
		if got := server.total(); got != 0 {
			t.Fatalf("dangling destination still made %d requests", got)
		}
	})

	t.Run("competing file created after preflight survives", func(t *testing.T) {
		dir := t.TempDir()
		dest := filepath.Join(dir, "out.img.gz")
		server := &fetchServer{status: func(w http.ResponseWriter, r *http.Request) {
			// The competitor appears after Fetch's preflight lstat but
			// before publication: the link must fail without replacing.
			if err := os.WriteFile(dest, []byte("competing synthetic bytes"), 0600); err != nil {
				t.Error(err)
			}
			respond(w, http.StatusOK, standardDoneBody())
		}}
		client, _ := newTestClient(t, server)
		if _, err := client.Fetch(context.Background(), syntheticID, dest); err == nil {
			t.Fatal("expected publication against a competing file to fail")
		}
		current, err := os.ReadFile(dest)
		if err != nil || string(current) != "competing synthetic bytes" {
			t.Fatalf("competing file was replaced: %q %v", current, err)
		}
		if names := dirState(t, dir); len(names) != 1 || names[0] != "out.img.gz" {
			t.Fatalf("unexpected leftovers: %v", names)
		}
	})
}

func TestFetchCancellation(t *testing.T) {
	image := syntheticImageGzip()

	t.Run("cancel during streaming", func(t *testing.T) {
		halfway := make(chan struct{})
		server := &fetchServer{
			status: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, fetchDoneBody(syntheticBinDir, "bcm27xx/bcm2711", "bcm27xx/bcm2711", "rpi-4", factoryImageEntry(syntheticName, int64(len(image)), hexSHA(image))))
			},
			artifact: func(w http.ResponseWriter, r *http.Request) {
				w.Write(image[:len(image)/2])
				close(halfway)
				<-r.Context().Done()
			},
		}
		client, _ := newTestClient(t, server)
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			<-halfway
			cancel()
		}()
		if _, err := client.Fetch(ctx, syntheticID, filepath.Join(dir, "out.img.gz")); err == nil || !hasCanceled(err) {
			t.Fatalf("expected cancellation, got %v", err)
		}
		if names := dirState(t, dir); len(names) != 0 {
			t.Fatalf("cancellation left files behind: %v", names)
		}
	})

}

func TestPublishVerifiedCancellation(t *testing.T) {
	dir := t.TempDir()
	staged := filepath.Join(dir, "staged.img.gz")
	destination := filepath.Join(dir, "out.img.gz")
	image := syntheticImageGzip()
	if err := os.WriteFile(staged, image, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := verifyArtifact(ctx, staged, hexSHA(image)); err != nil {
		t.Fatalf("cannot verify the staged fixture: %v", err)
	}
	cancel()
	if err := publishVerified(ctx, staged, destination); !errors.Is(err, context.Canceled) {
		t.Errorf("publish returned %v, want cancellation", err)
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination exists after canceled publication: %v", err)
	}
}

func hasCanceled(err error) bool {
	return err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded))
}
