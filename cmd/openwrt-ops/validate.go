package main

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

const (
	validateSuccess = "Valid public manifest (local contract only; package availability not checked).\n"
	validateFailure = "error: cannot validate firmware manifest\n"
)

func newValidateCmd(load func(string) (map[string]json.RawMessage, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "validate <manifest.json>",
		Short: "Validate a public firmware manifest locally",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
				return usageError{errors.New("validate takes exactly one manifest path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := load(args[0]); err != nil {
				io.WriteString(cmd.ErrOrStderr(), validateFailure)
				return err
			}
			io.WriteString(cmd.OutOrStdout(), validateSuccess)
			return nil
		},
	}
}
