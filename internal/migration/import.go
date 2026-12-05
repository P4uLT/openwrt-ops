package migration

import (
	"errors"
	"path"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
)

var errArchive = errors.New("backup archive rejected")

// ImportBackup reads a native backup without extracting or writing anything.
func ImportBackup(archive string, pick SelectionFile) (Desired, error) {
	content, err := readDHCP(archive)
	if err != nil {
		return Desired{}, err
	}
	return SelectDHCP(content, pick)
}

func readDHCP(archive string) ([]byte, error) {
	const dhcp = "etc/config/dhcp"
	var content []byte
	var found, blocked bool
	err := backupaudit.Walk(archive, func(m backupaudit.Member) error {
		name := path.Clean(m.Name)
		if m.Symlink {
			switch name {
			case "etc", "etc/config", dhcp:
				blocked = true
			}
		} else if name == dhcp {
			content, found = m.Content, true
		}
		return nil
	})
	if err != nil || blocked || !found {
		return nil, errArchive
	}
	return content, nil
}
