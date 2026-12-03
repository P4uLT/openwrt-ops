package backupaudit

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const (
	dhcpContent     = "config dhcp 'lan'\nconfig dhcp 'wan'\nconfig dhcp 'guest'\n"
	firewallContent = "config defaults\nconfig zone\n"
	networkContent  = "config interface 'lan'\nconfig interface 'wan'\nconfig device\n"
	systemContent   = "config system\n"
	wirelessContent = "config wifi-device\nconfig wifi-iface\n"
)

func happyInventoryEntries() []entry {
	return []entry{
		reg("etc/banner", "OpenWrt\n"),
		reg("etc/config/dhcp", dhcpContent),
		reg("etc/config/firewall", firewallContent),
		reg("etc/config/network", networkContent),
		reg("etc/config/system", systemContent),
		reg("etc/config/wireless", wirelessContent),
		reg("etc/dropbear/dropbear", "host key material\n"),
		reg("etc/rc.local", "#!/bin/sh\n"),
		reg("etc/shadow", "synthetic password hash\n"),
		{name: "etc/board-link", typeflag: tar.TypeSymlink, linkname: "../../rom/board.json"},
		reg("var/log/foo", "log line\n"),
	}
}

func wantHappyFindings() Findings {
	return Findings{
		RegularFiles: 10,
		ConfigFiles: []ConfigFile{
			{Name: "etc/config/dhcp", Size: int64(len(dhcpContent)), Sections: 3},
			{Name: "etc/config/firewall", Size: int64(len(firewallContent)), Sections: 2},
			{Name: "etc/config/network", Size: int64(len(networkContent)), Sections: 3},
			{Name: "etc/config/system", Size: int64(len(systemContent)), Sections: 1},
			{Name: "etc/config/wireless", Size: int64(len(wirelessContent)), Sections: 2},
		},
		DhcpSections: 3,
		Sensitive:    []string{"etc/config/wireless", "etc/dropbear/dropbear", "etc/rc.local", "etc/shadow"},
		Anomalies:    []string{"var/log/foo"},
		Symlinks:     []string{"etc/board-link"},
	}
}

func TestInventory(t *testing.T) {
	t.Run("happy archive", func(t *testing.T) {
		f, err := Inventory(writeArchive(t, happyInventoryEntries()))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := wantHappyFindings(); !reflect.DeepEqual(f, want) {
			t.Fatalf("want %+v, got %+v", want, f)
		}
	})

	t.Run("directory member ignored", func(t *testing.T) {
		entries := happyInventoryEntries()
		entries = append(entries, entry{name: "etc/config/", typeflag: tar.TypeDir})
		f, err := Inventory(writeArchive(t, entries))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := wantHappyFindings(); !reflect.DeepEqual(f, want) {
			t.Fatalf("want %+v, got %+v", want, f)
		}
	})

	t.Run("empty archive", func(t *testing.T) {
		f, err := Inventory(writeArchive(t, nil))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := Findings{ConfigFiles: []ConfigFile{}, Sensitive: []string{}, Anomalies: []string{}, Symlinks: []string{}}
		if !reflect.DeepEqual(f, want) {
			t.Fatalf("want %+v, got %+v", want, f)
		}
	})

	t.Run("rejection propagates", func(t *testing.T) {
		_, err := Inventory(rawFile(t, []byte("not gzip"), "bad.tar.gz"))
		if !errors.Is(err, ErrAudit) {
			t.Fatalf("want ErrAudit, got %v", err)
		}
	})

	t.Run("dot segment classified by clean name", func(t *testing.T) {
		p := writeArchive(t, []entry{reg("etc/./config/dhcp", dhcpContent)})
		f, err := Inventory(p)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := Findings{
			RegularFiles: 1,
			ConfigFiles:  []ConfigFile{{Name: "etc/config/dhcp", Size: int64(len(dhcpContent)), Sections: 3}},
			DhcpSections: 3,
			Sensitive:    []string{},
			Anomalies:    []string{},
			Symlinks:     []string{},
		}
		if !reflect.DeepEqual(f, want) {
			t.Fatalf("want %+v, got %+v", want, f)
		}
	})
}

func TestInventorySectionCounting(t *testing.T) {
	// Leading/trailing whitespace is ignored; config requires a space or tab
	// separator, while package, option, and comment lines do not count.
	content := "config interface 'lan'\n\toption proto 'static'\n#config commented out\n\nconfig interface 'wan'\nconfig\tinterface 'guest'\npackage network\n"
	p := writeArchive(t, []entry{reg("etc/config/network", content)})
	f, err := Inventory(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := Findings{
		RegularFiles: 1,
		ConfigFiles:  []ConfigFile{{Name: "etc/config/network", Size: int64(len(content)), Sections: 3}},
		Sensitive:    []string{},
		Anomalies:    []string{},
		Symlinks:     []string{},
	}
	if !reflect.DeepEqual(f, want) {
		t.Fatalf("want %+v, got %+v", want, f)
	}
}

func TestInventoryExpandedSensitivePaths(t *testing.T) {
	const wirelessContent = "config wifi-iface\noption key 'SYNTHETIC-WIRELESS-SECRET'\n"
	p := writeArchive(t, []entry{
		reg("etc/config/network", "config interface 'lan'\n"),
		reg("etc/config/wireless", wirelessContent),
		reg("etc/dropbear/dropbear", "synthetic host key\n"),
		reg("etc/shadow", "synthetic password hash\n"),
	})
	f, err := Inventory(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantSensitive := []string{"etc/config/wireless", "etc/dropbear/dropbear", "etc/shadow"}
	if !reflect.DeepEqual(f.Sensitive, wantSensitive) {
		t.Fatalf("want sensitive paths %v, got %v", wantSensitive, f.Sensitive)
	}
	if f.RegularFiles != 4 || len(f.ConfigFiles) != 2 {
		t.Fatalf("sensitive classification changed config inventory: %+v", f)
	}
	encoded, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "SYNTHETIC-WIRELESS-SECRET") {
		t.Fatal("wireless content leaked into findings")
	}
}

func TestInventorySymlinkMetadata(t *testing.T) {
	const targetSentinel = "SYNTHETIC-LINK-TARGET-SECRET"
	p := writeArchive(t, []entry{
		{name: "etc/z-link", typeflag: tar.TypeSymlink, linkname: "../../" + targetSentinel},
		{name: "etc/a-link", typeflag: tar.TypeSymlink, linkname: "/etc/" + targetSentinel},
	})
	f, err := Inventory(p)
	if err != nil {
		t.Fatalf("safe symlink metadata rejected: %v", err)
	}
	encoded, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if got["regular_files"] != float64(0) {
		t.Fatalf("symlinks counted as regular files: %v", got["regular_files"])
	}
	links, ok := got["symlinks"].([]any)
	if !ok || !reflect.DeepEqual(links, []any{"etc/a-link", "etc/z-link"}) {
		t.Fatalf("want sorted symlink metadata, got %v", got["symlinks"])
	}
	if strings.Contains(string(encoded), targetSentinel) {
		t.Fatal("symlink target leaked into findings")
	}
}

func TestInventoryRejectsUnsafeSymlinkPath(t *testing.T) {
	p := writeArchive(t, []entry{{name: "etc/../shadow-link", typeflag: tar.TypeSymlink, linkname: "etc/shadow"}})
	_, err := Inventory(p)
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("want ErrAudit for unsafe symlink path, got %v", err)
	}
}

func TestInventorySensitiveSymlinkPaths(t *testing.T) {
	const targetSentinel = "SYNTHETIC-SENSITIVE-LINK-TARGET"
	p := writeArchive(t, []entry{
		{name: "etc/shadow", typeflag: tar.TypeSymlink, linkname: targetSentinel},
		{name: "etc/config/wireless", typeflag: tar.TypeSymlink, linkname: targetSentinel},
	})
	f, err := Inventory(p)
	if err != nil {
		t.Fatalf("sensitive symlinks rejected: %v", err)
	}

	wantPaths := []string{"etc/config/wireless", "etc/shadow"}
	if !reflect.DeepEqual(f.Symlinks, wantPaths) {
		t.Fatalf("want sorted symlink paths %v, got %v", wantPaths, f.Symlinks)
	}
	if !reflect.DeepEqual(f.Sensitive, wantPaths) {
		t.Fatalf("want sorted sensitive paths %v, got %v", wantPaths, f.Sensitive)
	}
	if f.RegularFiles != 0 || !reflect.DeepEqual(f.ConfigFiles, []ConfigFile{}) {
		t.Fatalf("symlink classification changed regular/config counts: %+v", f)
	}

	encoded, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), targetSentinel) {
		t.Fatal("symlink target leaked into findings")
	}
}
