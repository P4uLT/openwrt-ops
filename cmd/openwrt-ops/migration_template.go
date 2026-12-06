package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/migration"
)

var errTemplateData = errors.New("migration backup template rejected")

func newMigrationTemplateCmd() *cobra.Command {
	var backupPath, out string
	cmd := &cobra.Command{
		Use:   "template --backup BACKUP --output NEW_FILE",
		Short: "Write a private selection skeleton from a native backup",
		Long: "Read a native backup offline. First review the audit, then replace the placeholder IDs for the rows you want to import.\n\n" +
			"The template contains no option values, such as ip, mac, or name. Write it to a new protected path in a directory you control, not stdout or -.",
		Example: "  openwrt-ops migration template --backup fixture-backup.tar.gz -o fixture-selection.json",
		Args:    migrationNoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if backupPath == "" || out == "" {
				return errMigrationUsage
			}
			selection, err := migration.TemplateBackup(backupPath)
			if err != nil {
				return migrationFailure(cmd, errTemplateData)
			}
			if err := publishMigrationJSON(out, selection); err != nil {
				return migrationFailure(cmd, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&backupPath, "backup", "", "native OpenWrt backup archive")
	cmd.Flags().StringVarP(&out, "output", "o", "", "new destination for private selection JSON")
	return cmd
}
