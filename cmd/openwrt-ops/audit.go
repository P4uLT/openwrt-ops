package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
)

const (
	auditFailure = "error: cannot audit backup archive\n"
	auditError   = "cannot audit backup archive"
)

func newAuditCmd(audit func(string) (backupaudit.Findings, error), legacy bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "audit BACKUP",
		Short:   "Audit a native OpenWrt backup offline",
		Long:    "Inventory a native OpenWrt .tar.gz backup offline. Report archive metadata, not file contents. Nothing is extracted or restored.",
		Example: "  openwrt-ops backup audit fixture-backup.tar.gz",
		Args: func(cmd *cobra.Command, args []string) error {
			if !pathOperand(cmd, args) {
				return usageError{reason: "audit takes exactly one backup archive path"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			var jsonOut bool
			if legacy {
				jsonOut, _ = cmd.Flags().GetBool("json")
			}
			path := args[0]
			findings, err := audit(path)
			if err != nil {
				if jsonOut {
					if encErr := encodeAuditJSON(cmd.OutOrStdout(), struct {
						Error string `json:"error"`
					}{auditError}); encErr != nil {
						io.WriteString(cmd.ErrOrStderr(), auditFailure)
					}
				} else {
					io.WriteString(cmd.ErrOrStderr(), auditFailure)
				}
				return err
			}
			if jsonOut {
				if encErr := encodeAuditJSON(cmd.OutOrStdout(), findings); encErr != nil {
					io.WriteString(cmd.ErrOrStderr(), auditFailure)
					return encErr
				}
				return nil
			}
			return writeReport(cmd, findings, func(out io.Writer) {
				renderAudit(out, path, findings)
			})
		},
	}
	if legacy {
		cmd.Use = "audit BACKUP [--json]"
		cmd.Example = "  openwrt-ops audit --json fixture-backup.tar.gz"
		cmd.Flags().Bool("json", false, "emit findings as JSON")
	} else {
		addReportFormat(cmd)
	}
	return cmd
}

func encodeAuditJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func renderAudit(stdout io.Writer, path string, f backupaudit.Findings) {
	fmt.Fprintf(stdout, "Audited %s: %d regular files, %d config files, %d DHCP sections.\n", strconv.Quote(path), f.RegularFiles, len(f.ConfigFiles), f.DhcpSections)
	for _, s := range f.Sensitive {
		fmt.Fprintf(stdout, "Sensitive: %s\n", strconv.Quote(s))
	}
	for _, link := range f.Symlinks {
		fmt.Fprintf(stdout, "Symlink: %s\n", strconv.Quote(link))
	}
	for _, a := range f.Anomalies {
		fmt.Fprintf(stdout, "Anomaly: %s\n", strconv.Quote(a))
	}
}
