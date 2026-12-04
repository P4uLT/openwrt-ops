package asuclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// syntheticRequestBody is a valid nine-field prepared request with
// deliberately noncanonical whitespace (spaces after colons, an aligned
// boolean gap). No real request bytes are reused.
const syntheticRequestBody = `{
  "distro": "openwrt",
  "version": "24.10.1",
  "target": "bcm27xx/bcm2711",
  "profile": "rpi-4",
  "rootfs_size_mb": 1024,
  "diff_packages":  false,
  "packages": ["luci-ssl"],
  "version_code": "r99999-synthetic",
  "filesystem": "squashfs"
}
`

// submitServer records every request; handlers answer per case.
type submitServer struct {
	mu       sync.Mutex
	requests []recordedRequest
	respond  func(w http.ResponseWriter, r *http.Request, body []byte)
}

type recordedRequest struct {
	method      string
	path        string
	contentType string
	body        []byte
}

func (s *submitServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, readErr := io.ReadAll(r.Body)
	if readErr != nil && len(body) == 0 {
		// keep whatever was delivered; the recorder keeps it
	}
	s.mu.Lock()
	s.requests = append(s.requests, recordedRequest{
		method:      r.Method,
		path:        r.URL.Path,
		contentType: r.Header.Get("Content-Type"),
		body:        body,
	})
	handler := s.respond
	s.mu.Unlock()
	if handler != nil {
		handler(w, r, body)
	} else {
		respond(w, http.StatusAccepted, `{"request_hash":"`+syntheticID+`","detail":"queued","queue_position":0}`)
	}
}

func (s *submitServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *submitServer) methods() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	methods := make([]string, len(s.requests))
	for i, req := range s.requests {
		methods[i] = req.method
	}
	return methods
}

func writeRequestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSubmitRejectsBeforeNetwork(t *testing.T) {
	valid := syntheticRequestBody
	pad := strings.Repeat(" ", 1<<20)

	for _, tc := range []struct {
		name    string
		body    string
		sha     string
		request func(t *testing.T) string
	}{
		{name: "empty digest", body: valid, sha: ""},
		{name: "short digest", body: valid, sha: hex64a[:63]},
		{name: "non-hex digest", body: valid, sha: strings.Repeat("z", 64)},
		{name: "digest mismatch", body: valid, sha: hex64a},
		{name: "directory as request", body: valid, sha: hexOfBody(valid), request: func(t *testing.T) string {
			dir := t.TempDir()
			return dir
		}},
		{name: "missing request path", body: valid, sha: hexOfBody(valid), request: func(t *testing.T) string {
			return filepath.Join(t.TempDir(), "absent.json")
		}},
		{name: "malformed json", body: `{not json`, sha: hexOfBody(`{not json`)},
		{name: "trailing data", body: valid + "trailing", sha: hexOfBody(valid + "trailing")},
		{name: "duplicate keys", body: strings.Replace(valid, `"distro": "openwrt",`, `"distro": "openwrt",`+"\n  "+`"distro": "openwrt",`, 1), sha: hexOfBody(valid)},
		{name: "missing field", body: strings.Replace(valid, ",\n  \"filesystem\": \"squashfs\"\n", "\n", 1), sha: "fix-me"},
		{name: "extra defaults field", body: strings.Replace(valid, "\"filesystem\": \"squashfs\"\n", "\"filesystem\": \"squashfs\","+"\n  "+`"defaults": {"foo": "bar"}`+"\n", 1), sha: "fix-me"},
		{name: "extra repositories field", body: strings.Replace(valid, "\"filesystem\": \"squashfs\"\n", "\"filesystem\": \"squashfs\","+"\n  "+`"repositories": ["https://synthetic.example/feed"]`+"\n", 1), sha: "fix-me"},
		{name: "extra scripts field", body: strings.Replace(valid, "\"filesystem\": \"squashfs\"\n", "\"filesystem\": \"squashfs\","+"\n  "+`"scripts": {"/etc/rc.local": "synthetic"}`+"\n", 1), sha: "fix-me"},
		{name: "wrong distro", body: strings.Replace(valid, `"openwrt",`, `"debian",`, 1), sha: "fix-me"},
		{name: "wrong target", body: strings.Replace(valid, `bcm27xx/bcm2711`, `ath79/generic`, 1), sha: "fix-me"},
		{name: "wrong profile", body: strings.Replace(valid, `"rpi-4"`, `"rpi-3"`, 1), sha: "fix-me"},
		{name: "wrong rootfs size", body: strings.Replace(valid, `"rootfs_size_mb": 1024,`, `"rootfs_size_mb": 512,`, 1), sha: "fix-me"},
		{name: "diff packages true", body: strings.Replace(valid, `"diff_packages":  false,`, `"diff_packages":  true,`, 1), sha: "fix-me"},
		{name: "empty packages", body: strings.Replace(valid, `["luci-ssl"]`, `[]`, 1), sha: "fix-me"},
		{name: "bad package name", body: strings.Replace(valid, `["luci-ssl"]`, `["b@d-name"]`, 1), sha: "fix-me"},
		{name: "duplicate packages", body: strings.Replace(valid, `["luci-ssl"]`, `["luci-ssl", "luci-ssl"]`, 1), sha: "fix-me"},
		{name: "bad version", body: strings.Replace(valid, `"version": "24.10.1",`, `"version": "24.10",`, 1), sha: "fix-me"},
		{name: "bad version code", body: strings.Replace(valid, `"version_code": "r99999-synthetic",`, `"version_code": "bad code",`, 1), sha: "fix-me"},
		{name: "empty version code", body: strings.Replace(valid, `"version_code": "r99999-synthetic",`, `"version_code": "",`, 1), sha: "fix-me"},
		{name: "unsupported filesystem", body: strings.Replace(valid, `"filesystem": "squashfs"`, `"filesystem": "btrfs"`, 1), sha: "fix-me"},
		{name: "oversized request", body: valid + pad, sha: "fix-me"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &submitServer{}
			client, _ := newTestClient(t, server)
			requestPath := ""
			if tc.request != nil {
				requestPath = tc.request(t)
			}
			if requestPath == "" {
				requestPath = writeRequestFile(t, tc.body)
			}
			sha := tc.sha
			if sha == "fix-me" {
				sha = hexOfBody(readFileOr(t, requestPath))
			}
			if _, err := client.Submit(context.Background(), requestPath, sha); err == nil {
				t.Fatal("expected a rejection")
			}
			if got := server.count(); got != 0 {
				t.Fatalf("rejection still made %d requests", got)
			}
		})
	}

	t.Run("fifo is rejected without opening", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no FIFOs on this platform")
		}
		dir := t.TempDir()
		fifo := filepath.Join(dir, "request.json")
		if err := syscall.Mkfifo(fifo, 0600); err != nil {
			t.Fatal(err)
		}
		server := &submitServer{}
		client, _ := newTestClient(t, server)
		// A preflight-only rejection must not block on the FIFO.
		if _, err := client.Submit(context.Background(), fifo, hexOfBody(syntheticRequestBody)); err == nil {
			t.Fatal("expected the FIFO to be rejected")
		}
		if got := server.count(); got != 0 {
			t.Fatalf("FIFO still made %d requests", got)
		}
	})
}

func readFileOr(t *testing.T, path string) string {
	t.Helper()
	if path == "" {
		return syntheticRequestBody
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read fixture %s: %v", path, err)
	}
	return string(content)
}

func hexOfBody(body string) string {
	return hexSHA([]byte(body))
}

// observeRequest inspects the request before the real loopback transport sends it.
type observeRequest func(*http.Request) (*http.Response, error)

func (f observeRequest) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSubmitSendsExactBytesOnce(t *testing.T) {
	body := []byte(syntheticRequestBody)
	server := &submitServer{}
	client, _ := newTestClient(t, server)
	upstream := client.http.Transport
	client.http.Transport = observeRequest(func(req *http.Request) (*http.Response, error) {
		if req.GetBody != nil || req.ContentLength != int64(len(body)) {
			t.Errorf("POST must have no replay body and must declare the exact length; length=%d", req.ContentLength)
		}
		return upstream.RoundTrip(req)
	})

	id, err := client.Submit(context.Background(), writeRequestFile(t, syntheticRequestBody), hexSHA(body))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != syntheticID {
		t.Fatalf("build id=%q", id)
	}
	if got := server.count(); got != 1 {
		t.Fatalf("expected exactly one POST, got %d requests", got)
	}
	server.mu.Lock()
	req := server.requests[0]
	server.mu.Unlock()
	if req.method != http.MethodPost || req.path != "/api/v1/build" {
		t.Fatalf("method=%q path=%q", req.method, req.path)
	}
	if req.contentType != "application/json" {
		t.Fatalf("content type=%q", req.contentType)
	}
	if string(req.body) != string(body) {
		t.Fatalf("sent bytes differ from the approved file:\n%q\n%q", req.body, body)
	}
}

func TestSubmitReadsReceiptAfterFlushedHeaders(t *testing.T) {
	server := &submitServer{respond: func(w http.ResponseWriter, r *http.Request, _ []byte) {
		w.WriteHeader(http.StatusAccepted)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(25 * time.Millisecond):
			io.WriteString(w, `{"request_hash":"`+syntheticID+`"}`)
		}
	}}
	client, _ := newTestClient(t, server)
	id, err := client.Submit(context.Background(), writeRequestFile(t, syntheticRequestBody), hexOfBody(syntheticRequestBody))
	if err != nil || id != syntheticID {
		t.Fatalf("id=%q err=%v, want the accepted build ID", id, err)
	}
	if got := server.methods(); len(got) != 1 || got[0] != http.MethodPost {
		t.Fatalf("methods=%v, want exactly one POST", got)
	}
}

func TestSubmitUnknownDoesNotReplay(t *testing.T) {
	newCase := func(respond func(w http.ResponseWriter, r *http.Request, body []byte)) (*Client, *submitServer) {
		server := &submitServer{respond: respond}
		client, _ := newTestClient(t, server)
		return client, server
	}

	for _, tc := range []struct {
		name    string
		respond func(w http.ResponseWriter, r *http.Request, body []byte)
		unknown bool
	}{
		{name: "connection drop after receipt", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				t.Skip("server cannot hijack")
			}
			conn, _, err := hijacker.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			conn.Close()
		}},
		{name: "acceptance without request hash", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusAccepted, `{"detail":"queued"}`)
		}},
		{name: "malformed acceptance", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusAccepted, `{not json`)
		}},
		{name: "invalid request hash", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusAccepted, `{"request_hash":"zzz","detail":"queued"}`)
		}},
		{name: "duplicate request hashes", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusAccepted, `{"request_hash":"`+hex64a+`","request_hash":"`+syntheticID+`"}`)
		}},
		{name: "case folded request hash", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusAccepted, `{"REQUEST_HASH":"`+syntheticID+`"}`)
		}},
		{name: "unexpected 200", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusOK, `{"detail":"done"}`)
		}},
		{name: "server error", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusInternalServerError, `{"detail":"boom"}`)
		}},
		{name: "redirect refused", unknown: true, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			http.Redirect(w, r, "https://synthetic.example/elsewhere", http.StatusFound)
		}},
		{name: "definitive denial 400", unknown: false, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusBadRequest, `{"detail":"invalid profile"}`)
		}},
		{name: "definitive denial 422", unknown: false, respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			respond(w, http.StatusUnprocessableEntity, `{"detail":"unsupported target"}`)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, server := newCase(tc.respond)
			_, err := client.Submit(context.Background(), writeRequestFile(t, syntheticRequestBody), hexOfBody(syntheticRequestBody))
			if err == nil {
				t.Fatal("expected an error")
			}
			if errors.Is(err, ErrOutcomeUnknown) != tc.unknown {
				t.Fatalf("unknown=%v err=%v", tc.unknown, err)
			}
			if got := server.count(); got != 1 {
				t.Fatalf("expected exactly one request, got %d", got)
			}
			for _, method := range server.methods() {
				if method != http.MethodPost {
					t.Fatalf("unexpected %s request", method)
				}
			}
		})
	}

	t.Run("redirect target is never contacted", func(t *testing.T) {
		var hits atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			respond(w, http.StatusOK, "{}")
		}))
		defer other.Close()
		server := &submitServer{respond: func(w http.ResponseWriter, r *http.Request, body []byte) {
			http.Redirect(w, r, other.URL+"/elsewhere", http.StatusFound)
		}}
		client, _ := newTestClient(t, server)
		if _, err := client.Submit(context.Background(), writeRequestFile(t, syntheticRequestBody), hexOfBody(syntheticRequestBody)); err == nil {
			t.Fatal("expected the redirect to be rejected")
		}
		if got := hits.Load(); got != 0 {
			t.Fatalf("redirect target contacted %d times", got)
		}
	})

	t.Run("cancellation after receipt leaves the outcome unknown", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client, server := newCase(func(w http.ResponseWriter, r *http.Request, body []byte) {
			if string(body) != syntheticRequestBody {
				t.Errorf("service did not receive the approved body")
			}
			cancel()
			// Returning earlier would send an implicit 200 that can race cancellation.
			<-r.Context().Done()
		})
		_, err := client.Submit(ctx, writeRequestFile(t, syntheticRequestBody), hexOfBody(syntheticRequestBody))
		if !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected a canceled submit with unknown outcome, got %v", err)
		}
		if got := server.methods(); len(got) != 1 || got[0] != http.MethodPost {
			t.Fatalf("methods=%v, want exactly one POST", got)
		}
	})

	t.Run("an already canceled context sends nothing", func(t *testing.T) {
		client, server := newCase(nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := client.Submit(ctx, writeRequestFile(t, syntheticRequestBody), hexOfBody(syntheticRequestBody))
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrOutcomeUnknown) || server.count() != 0 {
			t.Fatalf("err=%v, requests=%d, want canceled before send", err, server.count())
		}
	})
}
