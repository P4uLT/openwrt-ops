package backupaudit

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fixturePath is the committed synthetic archive the offline gate audits.
const fixturePath = "testdata/synthetic-backup.tar.gz"

// fixtureSentinel is unique synthetic content inside the fixture. Tests
// assert it never appears in command output.
const fixtureSentinel = "SYNTHETIC-FIXTURE-7q4-not-a-real-device"

// fixtureEntries are the synthetic inventory entries, with the banner
// carrying the sentinel instead of plain text. The findings count regular
// files separately from symlink metadata; etc/banner is not a config file.
func fixtureEntries() []entry {
	entries := happyInventoryEntries()
	entries[0] = reg("etc/banner", fixtureSentinel+"\n")
	return entries
}

// TestWriteSyntheticFixture regenerates the committed fixture. It is skipped
// unless WRITE_FIXTURE=1, and is the documented way to rebuild
// testdata/synthetic-backup.tar.gz.
func TestWriteSyntheticFixture(t *testing.T) {
	if os.Getenv("WRITE_FIXTURE") != "1" {
		t.Skip("set WRITE_FIXTURE=1 to regenerate testdata/synthetic-backup.tar.gz")
	}
	src := writeArchive(t, fixtureEntries())
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(fixturePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixturePath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d bytes)", fixturePath, len(b))
}

// TestCommittedFixture audits the committed fixture and pins its findings.
// It fails if the fixture drifts from the synthetic content the tests expect.
func TestCommittedFixture(t *testing.T) {
	f, err := Inventory(fixturePath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := wantHappyFindings(); !reflect.DeepEqual(f, want) {
		t.Fatalf("want %+v, got %+v", want, f)
	}

	// The sentinel must be present in the fixture, so the command tests
	// prove that member contents stay out of every output.
	var found bool
	err = Walk(fixturePath, func(m Member) error {
		if m.Name == "etc/banner" && bytes.Contains(m.Content, []byte(fixtureSentinel)) {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !found {
		t.Fatal("sentinel missing from the committed fixture; regenerate with WRITE_FIXTURE=1")
	}
}
