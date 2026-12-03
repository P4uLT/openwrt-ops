package backupaudit

import (
	pathutil "path"
	"sort"
	"strings"
)

// ConfigFile describes one /etc/config member of a backup.
type ConfigFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Sections int    `json:"sections"`
}

// Findings is the audit's result document. It carries paths, counts, and
// flags only; member contents never appear in it.
type Findings struct {
	RegularFiles int          `json:"regular_files"`
	ConfigFiles  []ConfigFile `json:"config_files"`
	DhcpSections int          `json:"dhcp_sections"`
	Sensitive    []string     `json:"sensitive"`
	Anomalies    []string     `json:"anomalies"`
	Symlinks     []string     `json:"symlinks"`
}

var sensitivePrefixes = []string{"etc/dropbear/", "etc/opkg/keys/", "etc/uci-defaults/"}

// Inventory audits the native backup at path and returns its findings.
// Every rejection from the walker is propagated unchanged.
func Inventory(path string) (Findings, error) {
	f := Findings{
		ConfigFiles: []ConfigFile{},
		Sensitive:   []string{},
		Anomalies:   []string{},
		Symlinks:    []string{},
	}
	err := Walk(path, func(m Member) error {
		name := pathutil.Clean(m.Name)
		if isSensitive(name) {
			f.Sensitive = append(f.Sensitive, name)
		}
		if m.Symlink {
			f.Symlinks = append(f.Symlinks, name)
			return nil
		}

		f.RegularFiles++
		switch {
		case strings.HasPrefix(name, "etc/config/"):
			cf := ConfigFile{Name: name, Size: m.Size, Sections: countSections(m.Content)}
			f.ConfigFiles = append(f.ConfigFiles, cf)
			if name == "etc/config/dhcp" {
				f.DhcpSections = cf.Sections
			}
		case !strings.HasPrefix(name, "etc/"):
			f.Anomalies = append(f.Anomalies, name)
		}
		return nil
	})
	if err != nil {
		return Findings{}, err
	}
	sort.Slice(f.ConfigFiles, func(i, j int) bool { return f.ConfigFiles[i].Name < f.ConfigFiles[j].Name })
	sort.Strings(f.Sensitive)
	sort.Strings(f.Anomalies)
	sort.Strings(f.Symlinks)
	return f, nil
}

func isSensitive(name string) bool {
	if name == "etc/rc.local" || name == "etc/shadow" || name == "etc/config/wireless" {
		return true
	}
	for _, p := range sensitivePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// countSections counts UCI section stanzas: lines whose trimmed form
// starts with "config ".
func countSections(content []byte) int {
	n := 0
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "config ") || strings.HasPrefix(line, "config\t") {
			n++
		}
	}
	return n
}
