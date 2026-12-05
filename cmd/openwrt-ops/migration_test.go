package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/migration"
)

func TestMigrationCommands(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	source := write("native-synthetic.tar.gz", string(syntheticMigrationArchive(t)))
	selection := write("selection.json", `{"version":1,"local_dns_suffix":"fixture.test","select":[{"type":"host","index":0,"id":"client_a"}]}`)
	const counts = "create=1 update=0 delete=0 unchanged=0\n"
	const hostJSON = `{"id":"client_a","type":"host","ipv4":"192.0.2.10","mac":"02:00:00:00:00:01","name":"client-a","publish_dns":true}`
	desired := filepath.Join("..", "..", "examples", "ansible", "desired.json")
	baseline := filepath.Join("..", "..", "examples", "ansible", "baseline.json")
	planArgs := []string{"migration", "plan", "--desired", desired, "--baseline", baseline}
	importArgs := []string{"migration", "import", "--backup", source, "--selection", selection}
	withOut := func(args []string, p string) []string { return append(append([]string{}, args...), "--output", p) }
	run := func(t *testing.T, wantCode int, wantOut string, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), args)
		if code != wantCode || stdout.String() != wantOut || (stderr.Len() == 0) != (wantCode == 0) {
			t.Fatalf("exit/stdout/stderr = %d/%q/%q; want exit %d and stdout %q", code, &stdout, &stderr, wantCode, wantOut)
		}
		for _, hidden := range []string{dir, "sensitive-sentinel", "192.0.2.10", "02:00:00:00:00:01", "client_a"} {
			if strings.Contains(stdout.String()+stderr.String(), hidden) {
				t.Fatal("migration diagnostics exposed path or record data")
			}
		}
	}
	t.Run("valid import", func(t *testing.T) {
		destination := filepath.Join(dir, "candidate.json")
		run(t, 0, "", withOut(importArgs, destination)...)
		f, err := os.Open(destination)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.Mode().Perm()&^0600 != 0 {
			t.Fatal("output is not private")
		}
		got, err := migration.DecodeDesired(f)
		if err != nil || got.LocalDNSSuffix != "fixture.test" || len(got.Records) != 1 {
			t.Fatalf("invalid imported desired state: %v", err)
		}
		b, err := json.Marshal(got.Records[0])
		if err != nil || string(b) != hostJSON {
			t.Fatalf("incorrect imported host: %s (%v)", b, err)
		}
	})
	t.Run("public fixture counts and typed plan", func(t *testing.T) {
		run(t, 0, counts, planArgs...)
		destination := filepath.Join(dir, "plan.json")
		run(t, 0, counts, withOut(planArgs, destination)...)
		data, err := os.ReadFile(destination)
		if err != nil {
			t.Fatal(err)
		}
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		var got migration.Plan
		if err := d.Decode(&got); err != nil {
			t.Fatal(err)
		}
		var want migration.Plan
		expected := `{"version":1,"counts":{"create":1,"update":0,"delete":0,"unchanged":0},"changes":[{"op":"create","id":"client_a","after":` + hostJSON + `}]}`
		if err := json.Unmarshal([]byte(expected), &want); err != nil {
			t.Fatal(err)
		}
		var actualJSON, expectedJSON any
		if json.Unmarshal(data, &actualJSON) != nil || json.Unmarshal([]byte(expected), &expectedJSON) != nil || !reflect.DeepEqual(actualJSON, expectedJSON) || !reflect.DeepEqual(got, want) {
			t.Fatalf("incorrect typed plan: %s", data)
		}
		info, err := os.Stat(destination)
		if err != nil || info.Mode().Perm()&^0600 != 0 {
			t.Fatal("plan output is not private")
		}
	})
	t.Run("short output alias", func(t *testing.T) {
		for _, tc := range []struct {
			name, stdout string
			args         []string
		}{{"import", "", importArgs}, {"plan", counts, planArgs}} {
			t.Run(tc.name, func(t *testing.T) {
				destination := filepath.Join(t.TempDir(), "output.json")
				run(t, 0, tc.stdout, append(append([]string{}, tc.args...), "-o", destination)...)
				data, err := os.ReadFile(destination)
				if err != nil || !json.Valid(data) {
					t.Fatal("short alias did not publish JSON")
				}
			})
		}
	})
	for name, args := range map[string][]string{
		"group": {"migration"}, "unknown child": {"migration", "sensitive-sentinel"}, "import missing output": importArgs,
		"plan flags": {"migration", "plan", "--desired", desired}, "plan positional": append(append([]string{}, planArgs...), "sensitive-sentinel"),
		"unknown flag": append(append([]string{}, planArgs...), "--sensitive-sentinel"), "empty output": withOut(planArgs, ""),
		"import output missing value": append(append([]string{}, importArgs...), "--output"),
		"plan output missing value":   append(append([]string{}, planArgs...), "-o"),
	} {
		t.Run(name, func(t *testing.T) { run(t, 2, "", args...) })
	}
	for _, args := range [][]string{importArgs, planArgs} {
		leaf := args[1]
		t.Run(leaf+" help", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), []string{"migration", leaf, "--help"}); code != 0 {
				t.Fatalf("help exited %d", code)
			}
			assertHelp(t, stdout.String(), stderr.String(), "--output NEW_FILE", "-o, --output")
		})
		t.Run(leaf+" rejects retired spelling", func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "rejected.json")
			run(t, 2, "", append(append([]string{}, args...), "--out", destination)...)
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("retired flag created an output file")
			}
		})
	}
	invalid := write("bad-synthetic.json", `{"version":1,"records":[{"id":"sensitive-sentinel"}]}`)
	badArchive := write("bad-native-synthetic.tar.gz", "sensitive-sentinel")
	unowned := write("unowned.json", `{"version":1,"local_dns_suffix":"fixture.test","records":[`+strings.TrimSuffix(hostJSON, "}")+`,"owned":false}]}`)
	missing := filepath.Join(dir, "missing-synthetic-sentinel.json")
	rejectedOut := filepath.Join(dir, "rejected.json")
	for name, args := range map[string][]string{
		"rejected archive":   {"migration", "import", "--backup", badArchive, "--selection", selection},
		"rejected selection": {"migration", "import", "--backup", source, "--selection", invalid},
		"rejected desired":   {"migration", "plan", "--desired", invalid, "--baseline", baseline},
		"rejected conflict":  {"migration", "plan", "--desired", desired, "--baseline", unowned},
		"failed file read":   {"migration", "plan", "--desired", missing, "--baseline", baseline},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, 1, "", withOut(args, rejectedOut)...)
			if _, err := os.Lstat(rejectedOut); !os.IsNotExist(err) {
				t.Fatal("refusal created output")
			}
		})
	}
	t.Run("failed output", func(t *testing.T) {
		run(t, 1, "", withOut(planArgs, filepath.Join(dir, "missing", "output"))...)
		run(t, 1, "", withOut(planArgs, "-")...)
		run(t, 1, "", withOut(importArgs, "-")...)
	})
	t.Run("existing regular and symlink", func(t *testing.T) {
		regular := write("do-not-replace.json", "original")
		link := filepath.Join(dir, "link.json")
		if err := os.Symlink(regular, link); err != nil {
			t.Fatal(err)
		}
		dangling := filepath.Join(dir, "dangling.json")
		if err := os.Symlink(missing, dangling); err != nil {
			t.Fatal(err)
		}
		for _, out := range []string{regular, link, dangling} {
			run(t, 1, "", withOut(planArgs, out)...)
		}
		data, err := os.ReadFile(regular)
		if err != nil || string(data) != "original" {
			t.Fatal("existing file changed")
		}
		for symlink, target := range map[string]string{link: regular, dangling: missing} {
			if got, err := os.Readlink(symlink); err != nil || got != target {
				t.Fatal("existing symlink changed")
			}
		}
		if _, err := os.Lstat(missing); !os.IsNotExist(err) {
			t.Fatal("wrote through dangling symlink")
		}
	})
	t.Run("destination created during preparation", func(t *testing.T) {
		destination := filepath.Join(t.TempDir(), "racing.json")
		var created bool
		payload := migrationMarshaler(func() ([]byte, error) {
			err := os.WriteFile(destination, []byte("late arrival"), 0600)
			created = err == nil
			return []byte(`{"version":1}`), err
		})
		if err := publishMigrationJSON(destination, payload); err == nil || !created {
			t.Fatal("did not reject the concurrent destination")
		}
		data, err := os.ReadFile(destination)
		if err != nil || string(data) != "late arrival" {
			t.Fatal("concurrent destination was replaced")
		}
		entries, err := os.ReadDir(filepath.Dir(destination))
		if err != nil || len(entries) != 1 {
			t.Fatal("temporary output leaked")
		}
	})
}

type migrationMarshaler func() ([]byte, error)

func (f migrationMarshaler) MarshalJSON() ([]byte, error) { return f() }

func syntheticMigrationArchive(t *testing.T) []byte {
	t.Helper()
	const dhcp = "config host\n option ip '192.0.2.10'\n option mac '02:00:00:00:00:01'\n option name 'client-a'\n option dns '1'\n"
	return syntheticDHCPArchive(t, dhcp)
}

func syntheticDHCPArchive(t *testing.T, dhcp string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "./etc/config/dhcp", Mode: 0600, Typeflag: tar.TypeReg, Size: int64(len(dhcp))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(dhcp)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
