package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

// fakeASUNetwork stands in for the ASU network commands without any
// transport. Every recorded call is synthetic.
type fakeASUNetwork struct {
	statusCalls int
	status      func(ctx context.Context, id string) (asuclient.BuildStatus, error)
	fetchCalls  int
	fetch       func(ctx context.Context, id, destination string) (imageverify.Result, error)
	submitCalls int
	submit      func(ctx context.Context, requestPath, approvedSHA256 string) (string, error)
}

func (f *fakeASUNetwork) Status(ctx context.Context, id string) (asuclient.BuildStatus, error) {
	f.statusCalls++
	return f.status(ctx, id)
}

func (f *fakeASUNetwork) Fetch(ctx context.Context, id, destination string) (imageverify.Result, error) {
	f.fetchCalls++
	return f.fetch(ctx, id, destination)
}

func (f *fakeASUNetwork) Submit(ctx context.Context, requestPath, approvedSHA256 string) (string, error) {
	f.submitCalls++
	return f.submit(ctx, requestPath, approvedSHA256)
}

// panicLoad and panicAudit fail loudly: network command tests must not
// reach the offline command dependencies.
func panicLoad(string) (map[string]json.RawMessage, error) {
	panic("load must not run")
}

func panicAudit(string) (backupaudit.Findings, error) {
	panic("audit must not run")
}

// runNetworkCLI drives the cobra surface the way main does, with the
// network commands injected.
func runNetworkCLI(stdout, stderr io.Writer, net asuNetwork, args []string) int {
	if args == nil {
		args = []string{}
	}
	root := newRootCmdWithASU(panicLoad, panicAudit, net)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetContext(context.Background())
	return execute(root, args)
}

func doneStatus() asuclient.BuildStatus {
	return asuclient.BuildStatus{
		State:         asuclient.StateDone,
		Target:        "bcm27xx/bcm2711",
		RequestTarget: "bcm27xx/bcm2711",
		Profile:       "rpi-4",
		BinDir:        "synthetic-bin-dir",
		Images: []asuclient.Image{
			{Name: "openwrt-synthetic-rpi-4-squashfs-factory.img.gz", Filesystem: "squashfs", Type: "factory", Size: 16219404, SHA256: "1111111111111111111111111111111111111111111111111111111111111111"},
			{Name: "openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz", Filesystem: "ext4", Type: "sysupgrade", Size: 8388608, SHA256: "2222222222222222222222222222222222222222222222222222222222222222"},
		},
	}
}

func TestASUStatusCLI(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	t.Run("done exits zero with the projection", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return doneStatus(), nil
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{
			"State: done\n",
			`Target: "bcm27xx/bcm2711"` + "\n",
			`Profile: "rpi-4"` + "\n",
			`Bin dir: "synthetic-bin-dir"` + "\n",
			`- "openwrt-synthetic-rpi-4-squashfs-factory.img.gz" "squashfs" "factory" 16219404 bytes`,
			`- "openwrt-synthetic-rpi-4-ext4-sysupgrade.img.gz" "ext4" "sysupgrade" 8388608 bytes`,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("stdout must contain %q, got %q", want, out)
			}
		}
		if strings.Contains(out, "synthetic-log") || strings.Contains(out, "imagebuilder") {
			t.Fatalf("stdout must not print logs, got %q", out)
		}
		if net.statusCalls != 1 {
			t.Fatalf("expected one status call, got %d", net.statusCalls)
		}
	})

	t.Run("service strings stay on their own lines", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			status := doneStatus()
			value := "synthetic\n\x1b[2J"
			status.Target, status.Profile = value, value
			status.Images[0].Filesystem, status.Images[0].Type, status.Images[0].SHA256 = value, value, value
			return status, nil
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		out := stdout.String()
		if code != 0 || stderr.Len() != 0 || strings.Contains(out, "\x1b") || strings.Count(out, "\n") != 7 {
			t.Fatalf("exit=%d stdout=%q stderr=%q; metadata must not escape its output line", code, out, stderr.String())
		}
		if strings.Count(out, `"synthetic\n\x1b[2J"`) != 5 {
			t.Fatalf("stdout must quote each service string: %q", out)
		}
	})

	t.Run("pending exits zero", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{State: asuclient.StatePending}, nil
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		if out := stdout.String(); out != "State: pending\n" {
			t.Fatalf("stdout=%q", out)
		}
	})

	t.Run("explicit build failure exits one", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{State: asuclient.StateFailed}, nil
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: ASU build failed\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("not found exits one naming expiry", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{State: asuclient.StateNotFound}, nil
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 1 || stdout.Len() != 0 {
			t.Fatalf("exit=%d stdout=%q", code, stdout.String())
		}
		if err := stderr.String(); err != "error: ASU build not found (possibly expired)\n" {
			t.Fatalf("stderr=%q", err)
		}
	})

	t.Run("client failure prints a fixed message only", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{}, errors.New("synthetic secret transport body")
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: cannot check ASU build\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("cancellation is reported", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := &fakeASUNetwork{status: func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{}, context.Canceled
		}}
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", id})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: canceled\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("bad identifier is a usage error", func(t *testing.T) {
		for _, bad := range []string{"zzz", id[:63], strings.ToUpper(id), "", "id with space"} {
			var stdout, stderr bytes.Buffer
			net := &fakeASUNetwork{}
			code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "status", bad})
			if code != 2 {
				t.Fatalf("id %q: exit=%d stderr=%q", bad, code, stderr.String())
			}
			if net.statusCalls != 0 {
				t.Fatalf("id %q reached the network layer", bad)
			}
		}
	})

	t.Run("argument count is a usage error", func(t *testing.T) {
		for _, args := range [][]string{
			{"asu", "status"},
			{"asu", "status", id, id},
		} {
			var stdout, stderr bytes.Buffer
			code := runNetworkCLI(&stdout, &stderr, &fakeASUNetwork{}, args)
			if code != 2 {
				t.Fatalf("args %v: exit=%d", args, code)
			}
		}
	})

	t.Run("help names the command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runNetworkCLI(&stdout, &stderr, &fakeASUNetwork{}, []string{"asu", "status", "--help"})
		if code != 0 {
			t.Fatalf("exit=%d", code)
		}
		assertHelp(t, stdout.String(), stderr.String(), "status")
	})

	t.Run("group help still names prepare", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runNetworkCLI(&stdout, &stderr, &fakeASUNetwork{}, []string{"asu", "--help"})
		if code != 0 {
			t.Fatalf("exit=%d", code)
		}
		assertHelp(t, stdout.String(), stderr.String(), "prepare", "status")
	})
}

func TestASUFetchCLI(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	newFake := func(fetch func(context.Context, string, string) (imageverify.Result, error)) *fakeASUNetwork {
		return &fakeASUNetwork{fetch: fetch}
	}

	t.Run("success prints the path and minimum target", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (imageverify.Result, error) {
			return imageverify.Result{
				GzipBytes:         16219404,
				ExpandedBytes:     82129344,
				RootfsBytes:       1024 << 20,
				MinTargetBytes:    1147483648,
				SquashfsMajor:     4,
				SquashfsBytesUsed: 6581148,
			}, nil
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "fetch", id, "-o", "out.img.gz"})
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		out := stdout.String()
		for _, want := range []string{
			`Saved: "out.img.gz"`,
			"Compressed size: 16219404 bytes",
			"Minimum target size: 1147483648 bytes (1094 MiB)",
			"Rootfs: 1024 MiB",
			"SquashFS v4",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("stdout must contain %q, got %q", want, out)
			}
		}
		if net.fetchCalls != 1 {
			t.Fatalf("expected one fetch call, got %d", net.fetchCalls)
		}
	})

	t.Run("fetch failure prints a fixed message only", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (imageverify.Result, error) {
			return imageverify.Result{}, errors.New("synthetic secret failure detail")
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "fetch", id, "-o", "out.img.gz"})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: cannot fetch ASU image\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("cancellation is reported", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (imageverify.Result, error) {
			return imageverify.Result{}, context.Canceled
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "fetch", id, "-o", "out.img.gz"})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: canceled\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("bad identifier is a usage error", func(t *testing.T) {
		for _, bad := range []string{"zzz", id[:63], strings.ToUpper(id), ""} {
			var stdout, stderr bytes.Buffer
			net := newFake(nil)
			code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "fetch", bad, "-o", "out.img.gz"})
			if code != 2 {
				t.Fatalf("id %q: exit=%d stderr=%q", bad, code, stderr.String())
			}
			if net.fetchCalls != 0 {
				t.Fatalf("id %q reached the network layer", bad)
			}
		}
	})

	t.Run("missing or extra arguments are usage errors", func(t *testing.T) {
		for _, args := range [][]string{
			{"asu", "fetch", id},
			{"asu", "fetch", id, "-o"},
			{"asu", "fetch", id, "-o", "out.img.gz", "extra"},
		} {
			var stdout, stderr bytes.Buffer
			code := runNetworkCLI(&stdout, &stderr, newFake(nil), args)
			if code != 2 {
				t.Fatalf("args %v: exit=%d", args, code)
			}
		}
	})

	t.Run("help names the command", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runNetworkCLI(&stdout, &stderr, &fakeASUNetwork{}, []string{"asu", "fetch", "--help"})
		if code != 0 {
			t.Fatalf("exit=%d", code)
		}
		assertHelp(t, stdout.String(), stderr.String(), "fetch")
	})
}

func TestASUSubmitCLI(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const sha = "1111111111111111111111111111111111111111111111111111111111111111"

	newFake := func(submit func(context.Context, string, string) (string, error)) *fakeASUNetwork {
		return &fakeASUNetwork{submit: submit}
	}

	t.Run("success prints only the build id", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (string, error) {
			return id, nil
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "submit", "request.json", "--sha256", sha})
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
		if out := stdout.String(); out != "Build ID: "+id+"\n" {
			t.Fatalf("stdout=%q", out)
		}
		if net.submitCalls != 1 {
			t.Fatalf("expected one submit call, got %d", net.submitCalls)
		}
	})

	t.Run("definitive refusal prints a fixed message", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (string, error) {
			return "", errors.New("fixed synthetic refusal")
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "submit", "request.json", "--sha256", sha})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: cannot submit ASU request\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("unknown outcome is distinct and never advises resending", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (string, error) {
			return "", errors.Join(asuclient.ErrOutcomeUnknown, context.Canceled)
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "submit", "request.json", "--sha256", sha})
		if code != 1 || stdout.Len() != 0 {
			t.Fatalf("exit=%d stdout=%q", code, stdout.String())
		}
		errOut := stderr.String()
		if !strings.Contains(errOut, "unknown") || strings.Contains(strings.ToLower(errOut), "retry") {
			t.Fatalf("stderr=%q", errOut)
		}
	})

	t.Run("cancellation is reported", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		net := newFake(func(context.Context, string, string) (string, error) {
			return "", context.Canceled
		})
		code := runNetworkCLI(&stdout, &stderr, net, []string{"asu", "submit", "request.json", "--sha256", sha})
		if code != 1 || stdout.Len() != 0 || stderr.String() != "error: canceled\n" {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("missing or malformed digest is a usage error", func(t *testing.T) {
		for _, args := range [][]string{
			{"asu", "submit", "request.json"},
			{"asu", "submit", "request.json", "--sha256", ""},
			{"asu", "submit", "request.json", "--sha256", "zzz"},
			{"asu", "submit", "request.json", "--sha256", sha[:63]},
		} {
			var stdout, stderr bytes.Buffer
			net := newFake(nil)
			code := runNetworkCLI(&stdout, &stderr, net, args)
			if code != 2 {
				t.Fatalf("args %v: exit=%d", args, code)
			}
			if net.submitCalls != 0 {
				t.Fatalf("args %v reached the network layer", args)
			}
		}
	})

	t.Run("missing or extra arguments are usage errors", func(t *testing.T) {
		for _, args := range [][]string{
			{"asu", "submit"},
			{"asu", "submit", "--sha256", sha},
			{"asu", "submit", "request.json", "--sha256", sha, "extra"},
		} {
			var stdout, stderr bytes.Buffer
			code := runNetworkCLI(&stdout, &stderr, newFake(nil), args)
			if code != 2 {
				t.Fatalf("args %v: exit=%d", args, code)
			}
		}
	})

	t.Run("help discloses shared-service visibility", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runNetworkCLI(&stdout, &stderr, &fakeASUNetwork{}, []string{"asu", "submit", "--help"})
		if code != 0 {
			t.Fatalf("exit=%d", code)
		}
		assertHelp(t, stdout.String(), stderr.String(), "submit")
		help := strings.ToLower(stdout.String())
		for _, want := range []string{"shared", "--sha256", "observable"} {
			if !strings.Contains(help, want) {
				t.Fatalf("help must mention %q, got %q", want, stdout.String())
			}
		}
	})
}
