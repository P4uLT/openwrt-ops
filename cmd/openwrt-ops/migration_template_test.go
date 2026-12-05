package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/P4uLT/openwrt-ops/internal/migration"
)

func TestMigrationTemplateCommand(t *testing.T) {
	const dhcp = `config host 'source_client'
 option mac '02:00:00:00:00:01'
 option ip '192.0.2.10'
 option name 'never-print-value'
 option dns '1'
config dnsmasq
 option domain 'never-print-value.test'
config host 'unsupported'
 option instance 'never-print-value'
config host 'invalid_address'
 option mac '02:00:00:00:00:03'
 option ip 'never-print-value'
config host 'no_dns_name'
 option mac '02:00:00:00:00:04'
 option ip '192.0.2.13'
 option dns '1'
config host
 option mac '02:00:00:00:00:02'
 option ip '192.0.2.11'
config hostrecord 'source_record'
 option name 'never-print-value-record.fixture.test'
 option ip '192.0.2.12'
config domain
 option name 'never-print-value-two.fixture.test'
 option ip '192.0.2.12'
`
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sourceBytes := syntheticDHCPArchive(t, dhcp)
	source := write("native-synthetic.tar.gz", sourceBytes)
	args := []string{"migration", "template", "--backup", source}
	call := func(t *testing.T, want int, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), args)
		if code != want || stdout.Len() != 0 || (stderr.Len() == 0) != (want == 0) {
			t.Fatalf("exit/stdout/stderr = %d/%q/%q; want %d/silent stdout", code, &stdout, &stderr, want)
		}
		for _, hidden := range []string{dir, "never-print-value", "source_client", "02:00:00:00:00:01", "192.0.2.10"} {
			if strings.Contains(stderr.String(), hidden) {
				t.Fatal("template diagnostic exposed archive data")
			}
		}
	}
	withOutput := func(args []string, out string) []string { return append(append([]string{}, args...), "--output", out) }
	for _, flag := range []string{"--output", "-o"} {
		t.Run("valid "+flag, func(t *testing.T) {
			template := filepath.Join(t.TempDir(), "selection.json")
			call(t, 0, append(append([]string{}, args...), flag, template)...)
			data, err := os.ReadFile(template)
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(template)
			if err != nil || info.Mode().Perm()&^0600 != 0 {
				t.Fatal("template permissions too wide")
			}
			if !bytes.Contains(data, []byte(`"<set id for source_client>"`)) {
				t.Fatal("placeholder is not readable in the saved JSON")
			}
			const expected = `{"version":1,"select":[{"type":"host","index":0,"id":"<set id for source_client>"},{"type":"host","index":4,"id":"<set id for @host[4]>"},{"type":"hostrecord","index":0,"id":"<set id for source_record>"},{"type":"domain","index":0,"id":"<set id for @domain[0]>"}]}`
			var got, want any
			if json.Unmarshal(data, &got) != nil || json.Unmarshal([]byte(expected), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("wrong template metadata: %s", data)
			}
			candidate := filepath.Join(t.TempDir(), "candidate.json")
			importArgs := []string{"migration", "import", "--backup", source, "--selection", template, "--output", candidate}
			call(t, 1, importArgs...)
			if _, err := os.Lstat(candidate); !os.IsNotExist(err) {
				t.Fatal("unedited skeleton produced a candidate")
			}
			var edited migration.SelectionFile
			if err := json.Unmarshal(data, &edited); err != nil {
				t.Fatal(err)
			}
			edited.LocalDNSSuffix = "fixture.test"
			for i, id := range []string{"client_a", "client_b", "record_a", "alias_a"} {
				edited.Select[i].ID = id
			}
			filled, err := json.Marshal(edited)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(template, filled, 0600); err != nil {
				t.Fatal(err)
			}
			call(t, 0, importArgs...)
			data, err = os.ReadFile(candidate)
			if err != nil {
				t.Fatal(err)
			}
			records, err := migration.DecodeDesired(bytes.NewReader(data))
			if err != nil || len(records.Records) != 4 {
				t.Fatalf("edited template did not select all four records: %v", err)
			}
		})
	}
	t.Run("help", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), []string{"migration", "template", "--help"}); code != 0 {
			t.Fatalf("help exited %d", code)
		}
		assertHelp(t, stdout.String(), stderr.String(), "--backup BACKUP --output NEW_FILE", "-o, --output", "review the audit")
	})
	t.Run("usage", func(t *testing.T) {
		call(t, 2, args...)
		call(t, 2, "migration", "template", "--output", filepath.Join(dir, "unused.json"))
		call(t, 1, withOutput(args, "-")...)
	})
	t.Run("reject incomplete input", func(t *testing.T) {
		output := filepath.Join(dir, "rejected.json")
		badTrailer := bytes.Clone(sourceBytes)
		badTrailer[len(badTrailer)-8] ^= 0xff
		for name, data := range map[string][]byte{
			"bad-trailer":  badTrailer,
			"bad-uci":      syntheticDHCPArchive(t, dhcp+"config host 'never-print-value\n"),
			"empty-cohort": syntheticDHCPArchive(t, "config dhcp 'empty'\n"),
		} {
			input := write(name, data)
			call(t, 1, "migration", "template", "--backup", input, "--output", output)
			if _, err := os.Lstat(output); !os.IsNotExist(err) {
				t.Fatal("rejected input created an output file")
			}
		}
	})
	t.Run("no clobber", func(t *testing.T) {
		original := write("existing.json", []byte("original"))
		link := filepath.Join(dir, "symlink.json")
		if err := os.Symlink(original, link); err != nil {
			t.Fatal(err)
		}
		for _, destination := range []string{original, link} {
			call(t, 1, withOutput(args, destination)...)
		}
		if value, err := os.Readlink(link); err != nil || value != original {
			t.Fatal("existing symlink changed")
		}
		if data, err := os.ReadFile(original); err != nil || string(data) != "original" {
			t.Fatal("existing file changed")
		}
	})
	if data, err := os.ReadFile(source); err != nil || !bytes.Equal(data, sourceBytes) {
		t.Fatal("backup changed")
	}
}

func TestMigrationPlanHelpInputs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runCLI(&stdout, &stderr, noLoad(t), noAudit(t), []string{"migration", "plan", "--help"}); code != 0 {
		t.Fatalf("help exited %d", code)
	}
	assertHelp(t, stdout.String(), stderr.String(), "Desired: the records you want on the router.", "Baseline: the records the router has today, each marked owned true or false.", "preview of owned changes")
}
