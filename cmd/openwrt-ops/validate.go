package main

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"
)

const (
	validateSuccess = "Valid public manifest (local contract only; package availability not checked).\n"
	validateFailure = "error: cannot validate firmware manifest\n"
)

func newValidateCmd(load func(string) (map[string]json.RawMessage, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "validate MANIFEST",
		Short:   "Validate a firmware manifest offline",
		Long:    "Check the local firmware manifest contract offline. Report the verdict without checking package availability or writing files.",
		Example: "  openwrt-ops firmware validate fixture-manifest.json",
		Args: func(cmd *cobra.Command, args []string) error {
			if !pathOperand(cmd, args) {
				return usageError{reason: "validate takes exactly one manifest path"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := load(args[0]); err != nil {
				io.WriteString(cmd.ErrOrStderr(), validateFailure)
				return err
			}
			return writeReport(cmd, manifestReport{Valid: true}, func(out io.Writer) {
				io.WriteString(out, validateSuccess)
			})
		},
	}
}
