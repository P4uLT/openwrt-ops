package asuclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// syntheticID is a synthetic 64-digit lowercase hex build identifier. No
// real ASU request or response bytes appear in these fixtures.
const syntheticID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const hex64a = "1111111111111111111111111111111111111111111111111111111111111111"
const hex64b = "2222222222222222222222222222222222222222222222222222222222222222"

// doneResponse is a synthetic completed-build document in the observed
// ASU status shape. It deliberately carries fields the projection must
// never surface (logs, echoed manifest).
const doneResponse = `{
  "status": 200,
  "detail": "done",
  "imagebuilder_status": "done",
  "target": "bcm27xx/bcm2711",
  "bin_dir": "synthetic-bin-dir",
  "request": {"target": "bcm27xx/bcm2711", "profile": "rpi-4"},
  "images": [
    {"name": "openwrt-synthetic-rpi-4-squashfs-factory.img.gz", "type": "factory", "filesystem": "squashfs", "sha256": "` + hex64a + `", "size": 16219404},
    {"name": "openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz", "type": "sysupgrade", "filesystem": "ext4", "sha256": "` + hex64b + `", "size": 8388608}
  ],
  "imagebuilder_logs": ["synthetic-log-line"],
  "manifest": {"packages": {"synthetic-pkg": "1"}}
}`

// newTestClient wires a Client to a synthetic origin with production-like
// deadlines unless the caller overrides them. The handler is always the
// sole responder; tests assert on what it observed.
func newTestClient(t *testing.T, handler http.Handler) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := &Client{
		origin: server.URL,
		http: &http.Client{
			Transport: newTransport(),
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		metadata: 30 * time.Second,
		transfer: 20 * time.Minute,
	}
	return client, server
}

// recorder captures the requests a synthetic origin served.
type recorder struct {
	count atomic.Int64
	serve func(w http.ResponseWriter, r *http.Request)
}

func (rec *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec.count.Add(1)
	rec.serve(w, r)
}

func respond(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprint(w, body)
}

func TestValidBuildID(t *testing.T) {
	valid := []string{
		syntheticID,
		"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
	}
	for _, id := range valid {
		if !ValidBuildID(id) {
			t.Fatalf("expected %q to be a valid build identifier", id)
		}
	}
	invalid := []string{
		"",
		"zzz",
		strings.ToUpper(syntheticID),
		syntheticID[:63],
		syntheticID + "0",
		syntheticID + "g",
		"/api/v1/build/" + syntheticID,
		syntheticID + "\n",
		" " + syntheticID,
	}
	for _, id := range invalid {
		if ValidBuildID(id) {
			t.Fatalf("expected %q to be rejected", id)
		}
	}
}

func TestStatusStates(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		code    int
		state   State
		wantErr bool
	}{
		{name: "pending 202", code: http.StatusAccepted, body: `{"detail":"queued","queue_position":0}`, state: StatePending},
		{name: "not found 404", code: http.StatusNotFound, body: `{"detail":"not found"}`, state: StateNotFound},
		{name: "gone 410", code: http.StatusGone, body: `{"detail":"gone"}`, state: StateNotFound},
		{name: "done", code: http.StatusOK, body: doneResponse, state: StateDone},
		{name: "explicit build failure", code: http.StatusOK, body: `{"detail":"failed","imagebuilder_status":"failed"}`, state: StateFailed},
		{name: "unknown marker with failure", code: http.StatusOK, body: `{"detail":"unexpected","imagebuilder_status":"failed"}`, wantErr: true},
		{name: "pending conflicts with failed", code: http.StatusOK, body: `{"detail":"failed","imagebuilder_status":"building"}`, wantErr: true},
		{name: "invalid UTF-8 metadata", code: http.StatusOK, body: strings.Replace(doneResponse, "synthetic-bin-dir", "synthetic\xff", 1), wantErr: true},
		{name: "pending markers", code: http.StatusOK, body: `{"detail":"queued","imagebuilder_status":"building"}`, state: StatePending},
		{name: "unknown detail", code: http.StatusOK, body: `{"detail":"surprise","imagebuilder_status":"done"}`, wantErr: true},
		{name: "unknown imagebuilder status", code: http.StatusOK, body: `{"detail":"done","imagebuilder_status":"surprise"}`, wantErr: true},
		{name: "conflicting signals", code: http.StatusOK, body: `{"detail":"done","imagebuilder_status":"failed"}`, wantErr: true},
		{name: "missing markers", code: http.StatusOK, body: `{"status":200,"target":"bcm27xx/bcm2711"}`, wantErr: true},
		{name: "malformed body", code: http.StatusOK, body: `{not json`, wantErr: true},
		{name: "trailing data", code: http.StatusOK, body: doneResponse + "trailing", wantErr: true},
		{name: "server error", code: http.StatusInternalServerError, body: `{"detail":"boom"}`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
				respond(w, tc.code, tc.body)
			}}
			client, _ := newTestClient(t, rec)
			status, err := client.Status(context.Background(), syntheticID)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got state %q", status.State)
				}
				// Fail closed: raw response content never reaches errors.
				if strings.Contains(err.Error(), "synthetic-log-line") || strings.Contains(err.Error(), "not json") {
					t.Fatalf("error leaks response content: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if status.State != tc.state {
				t.Fatalf("state=%q want %q", status.State, tc.state)
			}
			if got := rec.count.Load(); got != 1 {
				t.Fatalf("expected exactly one request, got %d", got)
			}
		})
	}

	t.Run("done projection", func(t *testing.T) {
		var sawMethod, sawPath string
		rec := &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			sawMethod, sawPath = r.Method, r.URL.Path
			respond(w, http.StatusOK, doneResponse)
		}}
		client, _ := newTestClient(t, rec)
		status, err := client.Status(context.Background(), syntheticID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sawMethod != http.MethodGet || sawPath != "/api/v1/build/"+syntheticID {
			t.Fatalf("method=%q path=%q", sawMethod, sawPath)
		}
		want := BuildStatus{
			State:         StateDone,
			Target:        "bcm27xx/bcm2711",
			RequestTarget: "bcm27xx/bcm2711",
			Profile:       "rpi-4",
			BinDir:        "synthetic-bin-dir",
			Images: []Image{
				{Name: "openwrt-synthetic-rpi-4-squashfs-factory.img.gz", Filesystem: "squashfs", Type: "factory", Size: 16219404, SHA256: hex64a},
				{Name: "openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz", Filesystem: "ext4", Type: "sysupgrade", Size: 8388608, SHA256: hex64b},
			},
		}
		if !reflect.DeepEqual(status, want) {
			t.Fatalf("projection mismatch:\ngot  %+v\nwant %+v", status, want)
		}
	})

	t.Run("done without request identity fails closed", func(t *testing.T) {
		body := strings.Replace(doneResponse, `"request": {"target": "bcm27xx/bcm2711", "profile": "rpi-4"},`, ``, 1)
		client, _ := newTestClient(t, &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			respond(w, http.StatusOK, body)
		}})
		if _, err := client.Status(context.Background(), syntheticID); err == nil {
			t.Fatal("expected an error for a done build without request identity")
		}
	})
}

func TestStatusBoundsAndCancellation(t *testing.T) {
	t.Run("invalid identifiers never reach the service", func(t *testing.T) {
		for _, id := range []string{"", "zzz", syntheticID[:63], strings.ToUpper(syntheticID), syntheticID + "x"} {
			rec := &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
				respond(w, http.StatusOK, doneResponse)
			}}
			client, _ := newTestClient(t, rec)
			if _, err := client.Status(context.Background(), id); err == nil {
				t.Fatalf("expected rejection for id %q", id)
			}
			if got := rec.count.Load(); got != 0 {
				t.Fatalf("id %q reached the service", id)
			}
		}
	})

	t.Run("oversized metadata is rejected", func(t *testing.T) {
		padding := strings.Repeat("a", 9<<20)
		client, _ := newTestClient(t, &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			respond(w, http.StatusOK, `{"detail":"done","imagebuilder_status":"done","pad":"`+padding+`"}`)
		}})
		if _, err := client.Status(context.Background(), syntheticID); err == nil {
			t.Fatal("expected the oversized body to be rejected")
		}
	})

	t.Run("canceled context before the request", func(t *testing.T) {
		client, _ := newTestClient(t, &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			respond(w, http.StatusOK, doneResponse)
		}})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := client.Status(ctx, syntheticID)
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})

	t.Run("canceled context during the response", func(t *testing.T) {
		client, _ := newTestClient(t, &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			respond(w, http.StatusOK, doneResponse)
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
				t.Error("server response was never canceled")
			}
		}})
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()
		if _, err := client.Status(ctx, syntheticID); err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})

	t.Run("reads a valid body after flushed headers", func(t *testing.T) {
		client, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(25 * time.Millisecond):
				fmt.Fprint(w, doneResponse)
			}
		}))
		status, err := client.Status(context.Background(), syntheticID)
		if err != nil || status.State != StateDone {
			t.Fatalf("status=%q err=%v, want completed build", status.State, err)
		}
	})

	t.Run("deadline applies to the body", func(t *testing.T) {
		client, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
		client.metadata = 150 * time.Millisecond
		_, err := client.Status(context.Background(), syntheticID)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected metadata deadline during body read, got %v", err)
		}
	})

	t.Run("short deadline fails the request", func(t *testing.T) {
		client, _ := newTestClient(t, &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			respond(w, http.StatusOK, doneResponse)
		}})
		client.metadata = 10 * time.Millisecond
		if _, err := client.Status(context.Background(), syntheticID); err == nil {
			t.Fatal("expected the metadata deadline to fail the request")
		}
	})
}

func TestStatusRejectsRedirect(t *testing.T) {
	var targetHits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		respond(w, http.StatusOK, doneResponse)
	}))
	defer target.Close()

	rec := &recorder{serve: func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/store/synthetic.bin", http.StatusFound)
	}}
	client, _ := newTestClient(t, rec)
	if _, err := client.Status(context.Background(), syntheticID); err == nil {
		t.Fatal("expected the redirect to be rejected")
	}
	if got := rec.count.Load(); got != 1 {
		t.Fatalf("expected exactly one origin request, got %d", got)
	}
	if got := targetHits.Load(); got != 0 {
		t.Fatalf("redirect target was contacted %d times", got)
	}
}
