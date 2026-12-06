package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/migration"
)

var (
	errMigrationUsage  = usageError{reason: "migration requires explicit flag arguments"}
	errMigrationRead   = errors.New("cannot read migration input file")
	errMigrationOutput = errors.New("cannot publish migration JSON to a new file")
	errSelectionData   = errors.New("invalid migration selection")
	errDesiredData     = errors.New("invalid migration desired state")
	errBaselineData    = errors.New("invalid migration baseline")
	errImportData      = errors.New("migration backup import rejected")
	errPlanData        = errors.New("migration plan rejected")
)

func newMigrationCmd() *cobra.Command {
	cmd := commandGroup("migration", "Select and plan DHCP/DNS records offline")
	cmd.AddCommand(newMigrationImportCmd(), newMigrationPlanCmd(), newMigrationTemplateCmd())
	return cmd
}

func migrationNoArgs(_ *cobra.Command, args []string) error {
	if len(args) != 0 {
		return errMigrationUsage
	}
	return nil
}

func newMigrationImportCmd() *cobra.Command {
	var backupPath, selectionPath, out string
	cmd := &cobra.Command{
		Use:     "import --backup BACKUP --selection FILE --output NEW_FILE",
		Short:   "Import reviewed records into a candidate file",
		Long:    "Import selected DHCP/DNS records offline from a reviewed native backup. Write candidate JSON only to a new protected file, not stdout or -. Nothing is applied.",
		Example: "  openwrt-ops migration import --backup fixture-backup.tar.gz --selection fixture-selection.json -o fixture-desired.json",
		Args:    migrationNoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if backupPath == "" || selectionPath == "" || out == "" {
				return errMigrationUsage
			}
			selection, err := loadMigrationInput(selectionPath, migration.DecodeSelection, errSelectionData)
			if err != nil {
				return migrationFailure(cmd, err)
			}
			desired, err := migration.ImportBackup(backupPath, selection)
			if err != nil {
				return migrationFailure(cmd, errImportData)
			}
			if err := publishMigrationJSON(out, desired); err != nil {
				return migrationFailure(cmd, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&backupPath, "backup", "", "native OpenWrt backup archive")
	cmd.Flags().StringVar(&selectionPath, "selection", "", "reviewed V1 selection JSON file")
	cmd.Flags().StringVarP(&out, "output", "o", "", "new destination for candidate JSON")
	return cmd
}

func newMigrationPlanCmd() *cobra.Command {
	var desiredPath, baselinePath, out string
	cmd := &cobra.Command{
		Use: "plan --desired FILE --baseline FILE [--output NEW_FILE]", Short: "Preview owned DHCP/DNS changes offline",
		Long:    "Compare DHCP/DNS records offline.\nDesired: the records you want on the router.\nBaseline: the records the router has today, each marked owned true or false.\nReport counts only as a preview of owned changes. With --output, write typed plan JSON to a new protected file, not stdout or -. Nothing is applied.",
		Example: "  openwrt-ops migration plan --desired fixture-desired.json --baseline fixture-baseline.json",
		Args:    migrationNoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			writePlan := cmd.Flags().Changed("output")
			if desiredPath == "" || baselinePath == "" || (writePlan && out == "") {
				return errMigrationUsage
			}
			desired, err := loadMigrationInput(desiredPath, migration.DecodeDesired, errDesiredData)
			if err != nil {
				return migrationFailure(cmd, err)
			}
			baseline, err := loadMigrationInput(baselinePath, migration.DecodeBaseline, errBaselineData)
			if err != nil {
				return migrationFailure(cmd, err)
			}
			plan, err := migration.BuildPlan(desired, baseline)
			if err != nil {
				return migrationFailure(cmd, errPlanData)
			}
			if writePlan {
				if err := publishMigrationJSON(out, plan); err != nil {
					return migrationFailure(cmd, err)
				}
			}
			c := plan.Counts
			return writeReport(cmd, c, func(out io.Writer) {
				fmt.Fprintf(out, "create=%d update=%d delete=%d unchanged=%d\n", c.Create, c.Update, c.Delete, c.Unchanged)
			})
		},
	}
	cmd.Flags().StringVar(&desiredPath, "desired", "", "V1 desired records JSON file")
	cmd.Flags().StringVar(&baselinePath, "baseline", "", "V1 baseline records JSON file")
	cmd.Flags().StringVarP(&out, "output", "o", "", "new destination for typed plan JSON (optional)")
	addReportFormat(cmd)
	return cmd
}

func migrationFailure(cmd *cobra.Command, err error) error {
	fmt.Fprintln(cmd.ErrOrStderr(), "error:", err)
	return err
}

// Only the fixed error classes above leave the CLI, even on file I/O failure.
func loadMigrationInput[T any](path string, decode func(io.Reader) (T, error), invalid error) (T, error) {
	var zero T
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return zero, errMigrationRead
	}
	f, err := os.Open(path)
	if err != nil {
		return zero, errMigrationRead
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return zero, errMigrationRead
	}
	value, err := decode(f)
	if err != nil {
		return zero, invalid
	}
	return value, nil
}

// Publish only a fully encoded and closed file. A hard link refuses even a
// destination created while encoding; never fall back to a replacing rename.
func publishMigrationJSON(destination string, payload any) error {
	if destination == "" || destination == "-" {
		return errMigrationOutput
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		return errMigrationOutput
	}
	temp, err := os.CreateTemp(filepath.Dir(destination), ".openwrt-ops-migration-*")
	if err != nil {
		return errMigrationOutput
	}
	defer os.Remove(temp.Name())
	enc := json.NewEncoder(temp)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false) // These files are edited as JSON, not embedded in HTML.
	encodeErr := enc.Encode(payload)
	closeErr := temp.Close()
	if encodeErr != nil || closeErr != nil {
		return errMigrationOutput
	}
	if os.Link(temp.Name(), destination) != nil {
		return errMigrationOutput
	}
	return nil
}
