package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

func TestCLIReports(t *testing.T) {
	const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	manifest := filepath.Join("..", "..", "examples", "rpi4", "manifest.json")
	backup := filepath.Join("..", "..", "examples", "ansible", "synthetic-backup.tar.gz")
	desired := filepath.Join("..", "..", "examples", "ansible", "desired.json")
	baseline := filepath.Join("..", "..", "examples", "ansible", "baseline.json")
	temp := t.TempDir()
	request := filepath.Join(temp, "request.json")
	image := filepath.Join(temp, "image.img.gz")
	fetched := filepath.Join(temp, "fetched.img.gz")
	plan := filepath.Join(temp, "plan.json")
	raw, gz := buildSyntheticImage(t)
	if err := os.WriteFile(image, gz, 0600); err != nil {
		t.Fatal(err)
	}

	status := asuclient.BuildStatus{
		State: asuclient.StateDone, Target: "fixture/target", RequestTarget: "not-in-report",
		Profile: "fixture-profile", BinDir: "fixture-bin-dir",
		Images: []asuclient.Image{{Name: "fixture.img.gz", Filesystem: "squashfs", Type: "factory", Size: 42, SHA256: id}},
	}
	net := &fakeASUNetwork{
		submit: func(_ context.Context, path, digest string) (string, error) {
			if path != request || digest != id {
				t.Fatal("submit argument was changed by report mode")
			}
			return id, nil
		},
		status: func(_ context.Context, got string) (asuclient.BuildStatus, error) {
			if got != id {
				t.Fatal("status argument was changed by report mode")
			}
			return status, nil
		},
		fetch: func(_ context.Context, got, dest string) (imageverify.Result, error) {
			if got != id || dest != fetched {
				t.Fatal("fetch argument was changed by report mode")
			}
			return imageverify.Result{GzipBytes: 42, ExpandedBytes: 123, ExpandedSHA256: "not-in-report", RootfsIndex: 2,
				RootfsBytes: 64, MinTargetBytes: 128, PartitionEndBeyondImage: true, SquashfsMajor: 4, SquashfsBytesUsed: 48}, nil
		},
	}
	findings := backupaudit.Findings{
		RegularFiles: 3, DhcpSections: 1,
		ConfigFiles: []backupaudit.ConfigFile{{Name: "etc/config/dhcp", Size: 32, Sections: 1}},
		Sensitive:   []string{"etc/shadow"}, Anomalies: []string{}, Symlinks: []string{},
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"validate", []string{"firmware", "validate", manifest}, `{"valid":true}`},
		{"audit", []string{"backup", "audit", backup}, `{"regular_files":3,"config_files":[{"name":"etc/config/dhcp","size":32,"sections":1}],"dhcp_sections":1,"sensitive":["etc/shadow"],"anomalies":[],"symlinks":[]}`},
		{"prepare", []string{"asu", "prepare", manifest, "--version-code", "r12345-example", "-o", request}, ""},
		{"submit", []string{"asu", "submit", request, "--sha256", id}, fmt.Sprintf(`{"build_id":%q}`, id)},
		{"status done", []string{"asu", "status", id}, fmt.Sprintf(`{"state":"done","target":"fixture/target","profile":"fixture-profile","bin_dir":"fixture-bin-dir","images":[{"name":"fixture.img.gz","filesystem":"squashfs","type":"factory","size":42,"sha256":%q}]}`, id)},
		{"status pending", []string{"asu", "status", id}, `{"state":"pending"}`},
		{"fetch", []string{"asu", "fetch", id, "-o", fetched}, `{"gzip_bytes":42,"expanded_bytes":123,"rootfs_index":2,"rootfs_bytes":64,"min_target_bytes":128,"partition_end_beyond_image":true,"squashfs_major":4,"squashfs_bytes_used":48}`},
		{"image verify", []string{"image", "verify", image}, fmt.Sprintf(`{"gzip_bytes":%d,"expanded_bytes":%d,"rootfs_index":1,"rootfs_bytes":1048576,"min_target_bytes":76546048,"partition_end_beyond_image":true,"squashfs_major":4,"squashfs_bytes_used":4096}`, len(gz), len(raw))},
		{"migration plan", []string{"migration", "plan", "--desired", desired, "--baseline", baseline, "-o", plan}, `{"create":1,"update":0,"delete":0,"unchanged":0}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "status pending" {
				status.State = asuclient.StatePending // Even then, other fields must not appear.
			}
			var out, stderr bytes.Buffer
			root := newRootCmdWithASU(func(string) (map[string]json.RawMessage, error) { return asuManifest(), nil },
				func(string) (backupaudit.Findings, error) { return findings, nil }, net)
			root.SetOut(&out)
			root.SetErr(&stderr)
			if code := execute(root, append([]string{tc.args[0], tc.args[1], "--format", "json"}, tc.args[2:]...)); code != 0 || stderr.Len() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &stderr)
			}
			want := tc.want
			if tc.name == "prepare" {
				body, err := os.ReadFile(request)
				if err != nil {
					t.Fatal(err)
				}
				want = fmt.Sprintf(`{"sha256":"%x"}`, sha256.Sum256(body))
			}
			assertReportObject(t, out.Bytes(), want)
		})
	}
	if body, err := os.ReadFile(plan); err != nil || !bytes.Contains(body, []byte(`"changes"`)) {
		t.Fatal("report mode did not also publish the typed plan artifact")
	}

	for _, tc := range []struct{ path, tail string }{
		{"firmware validate", "fixture.json"}, {"backup audit", "fixture.tar.gz"},
		{"asu prepare", "fixture.json --version-code r12345-example"}, {"asu status", id},
		{"asu submit", "fixture-request.json --sha256 " + id}, {"asu fetch", id + " -o " + fetched},
		{"image verify", "missing.img.gz"}, {"migration plan", "--desired missing.json --baseline missing.json"},
	} {
		t.Run("invalid format "+tc.path, func(t *testing.T) {
			for _, invalid := range []string{"fixture-private-format", ""} {
				args := append(strings.Fields(tc.path), "--format", invalid)
				args = append(args, strings.Fields(tc.tail)...)
				var out, stderr bytes.Buffer
				code := runNetworkCLI(&out, &stderr, &fakeASUNetwork{}, args)
				want := "error: --format must be text or json\nRun 'openwrt-ops " + tc.path + " --help' for usage.\n"
				if code != 2 || out.Len() != 0 || stderr.String() != want {
					t.Fatalf("exit=%d stdout=%q stderr=%q; want %q", code, &out, &stderr, want)
				}
			}
		})
	}
	t.Run("explicit text", func(t *testing.T) {
		var out, stderr bytes.Buffer
		code := runCLI(&out, &stderr, func(string) (map[string]json.RawMessage, error) { return nil, nil }, noAudit(t),
			[]string{"firmware", "validate", "--format", "text", "--", "-fixture.json"})
		if code != 0 || out.String() != "Valid public manifest (local contract only; package availability not checked).\n" || stderr.Len() != 0 {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &stderr)
		}
	})
}

func TestCLIExitClasses(t *testing.T) {
	id := strings.Repeat("a", 64)
	missing := filepath.Join(t.TempDir(), "fixture-private.json")
	secret := errors.New("fixture-private-value")
	net := &fakeASUNetwork{
		submit: func(context.Context, string, string) (string, error) {
			return "", fmt.Errorf("%w: %v", asuclient.ErrOutcomeUnknown, secret)
		},
		fetch: func(context.Context, string, string) (imageverify.Result, error) {
			return imageverify.Result{}, fmt.Errorf("%w: %v", context.Canceled, secret)
		},
	}
	for _, tc := range []struct {
		name       string
		args       []string
		status     func(context.Context, string) (asuclient.BuildStatus, error)
		code       int
		wantStderr string
	}{
		{"validate", []string{"firmware", "validate", "--format", "json", missing}, nil, 1, "error: cannot validate firmware manifest\n"},
		{"audit", []string{"backup", "audit", "--format", "json", missing}, nil, 1, "error: cannot audit backup archive\n"},
		{"prepare", []string{"asu", "prepare", "--format", "json", "--version-code", "r12345-example", missing}, nil, 1, "error: cannot prepare ASU request\n"},
		{"unknown submit", []string{"asu", "submit", "--format", "json", "--sha256", id, missing}, nil, 1, "error: submit outcome is unknown; the service may have accepted the request\n"},
		{"status failed", []string{"asu", "status", "--format", "json", id}, func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{State: asuclient.StateFailed, BinDir: secret.Error()}, nil
		}, 1, "error: ASU build failed\n"},
		{"status not found", []string{"asu", "status", "--format", "json", id}, func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{State: asuclient.StateNotFound}, nil
		}, 1, "error: ASU build not found (possibly expired)\n"},
		{"status service error", []string{"asu", "status", "--format", "json", id}, func(context.Context, string) (asuclient.BuildStatus, error) {
			return asuclient.BuildStatus{}, secret
		}, 1, "error: cannot check ASU build\n"},
		{"canceled fetch", []string{"asu", "fetch", "--format", "json", id, "-o", missing}, nil, 1, "error: canceled\n"},
		{"image", []string{"image", "verify", "--format", "json", missing}, nil, 1, "error: cannot verify image\n"},
		{"plan", []string{"migration", "plan", "--format", "json", "--desired", missing, "--baseline", missing}, nil, 1, "error: cannot read migration input file\n"},
		{"audit missing operand", []string{"backup", "audit", "--format", "json"}, nil, 2, "error: audit takes exactly one backup archive path\nRun 'openwrt-ops backup audit --help' for usage.\n"},
		{"import has no report", []string{"migration", "import", "--format", "json"}, nil, 2, "error: invalid or unknown flag\nRun 'openwrt-ops migration import --help' for usage.\n"},
		{"template has no report", []string{"migration", "template", "--format", "json"}, nil, 2, "error: invalid or unknown flag\nRun 'openwrt-ops migration template --help' for usage.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			net.status = tc.status
			root := newRootCmdWithASU(func(string) (map[string]json.RawMessage, error) { return nil, secret },
				func(string) (backupaudit.Findings, error) { return backupaudit.Findings{}, secret }, net)
			root.SetOut(&out)
			root.SetErr(&stderr)
			if code := execute(root, tc.args); code != tc.code || out.Len() != 0 || stderr.String() != tc.wantStderr {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit=%d, empty stdout, stderr=%q", code, &out, &stderr, tc.code, tc.wantStderr)
			}
			if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("failure must not publish a destination")
			}
		})
	}
	if net.submitCalls != 1 || net.fetchCalls != 1 || net.statusCalls != 3 {
		t.Fatalf("unexpected call counts: submit=%d fetch=%d status=%d", net.submitCalls, net.fetchCalls, net.statusCalls)
	}
	for _, tc := range []struct {
		format, prefix string
		err            error
	}{
		{"text", "End", secret},
		{"json", `{"s`, nil},
	} {
		t.Run("broken stdout "+tc.format, func(t *testing.T) {
			var stderr bytes.Buffer
			dst := filepath.Join(t.TempDir(), "request.json")
			out := &partialReportSink{err: tc.err}
			code := runCLI(out, &stderr, func(string) (map[string]json.RawMessage, error) { return asuManifest(), nil }, noAudit(t),
				[]string{"asu", "prepare", "--format", tc.format, "fixture.json", "--version-code", "r12345-example", "-o", dst})
			if code != 1 || stderr.String() != "error: cannot write command report\n" || out.buf.String() != tc.prefix {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit=1 and only the unwritable report prefix", code, out.buf.String(), &stderr)
			}
			if body, err := os.ReadFile(dst); err != nil || !json.Valid(body) {
				t.Fatal("report write failure must not change the already published request")
			}
		})
	}
}

type partialReportSink struct {
	buf bytes.Buffer
	err error
}

func (s *partialReportSink) Write(p []byte) (int, error) {
	n, _ := s.buf.Write(p[:min(3, len(p))])
	return n, s.err
}

func assertReportObject(t *testing.T, data []byte, want string) {
	t.Helper()
	var got, expected map[string]any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("report=%q, want object %s (decode error: %v)", data, want, err)
	}
}
