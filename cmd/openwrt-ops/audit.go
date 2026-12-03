package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
)

const (
	auditFailure = "error: cannot audit backup archive\n"
	auditError   = "cannot audit backup archive"
)

func newAuditCmd(audit func(string) (backupaudit.Findings, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit [--json] <backup.tar.gz>",
		Short: "Audit an OpenWrt backup archive",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("audit takes exactly one backup archive path")}
			}
			// A dash-prefixed path is an argument only when it follows the
			// end-of-flags marker; anything else pflag rejects as a flag
			// before this validator runs.
			if strings.HasPrefix(args[0], "-") && cmd.Flags().ArgsLenAtDash() != 0 {
				return usageError{errors.New("audit takes exactly one backup archive path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			jsonOut, err := cmd.Flags().GetBool("json")
			if err != nil {
				return err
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
			renderAudit(cmd.OutOrStdout(), path, findings)
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "emit findings as JSON")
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
