package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
)

// usageError marks a misuse of the command line. execute maps it to exit
// code 2 and prints the root usage on stderr; every other error maps to
// exit code 1 with no usage text.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }

func (e usageError) Unwrap() error { return e.err }

// newRootCmd wires the production root: offline loaders plus the
// public ASU client for the network commands.
func newRootCmd(load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error)) *cobra.Command {
	return newRootCmdWithASU(load, audit, asuclient.New())
}

// newRootCmdWithASU builds the root with injected ASU network commands.
// Tests drive it with fakes; the production path above uses the fixed
// public client.
func newRootCmdWithASU(load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error), net asuNetwork) *cobra.Command {
	root := &cobra.Command{
		Use:           "openwrt-ops",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return usageError{errors.New("a subcommand is required: validate, audit, asu, image, or migration")}
		},
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())}
			}
			return nil
		},
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return usageError{err}
	})
	root.AddCommand(newValidateCmd(load), newAuditCmd(audit), newASUCmd(load, net), newImageCmd(), newMigrationCmd())
	return root
}

func execute(root *cobra.Command, args []string) int {
	root.SetArgs(args)
	err := root.Execute()
	if err == nil {
		return 0
	}
	var usage usageError
	if errors.As(err, &usage) {
		io.WriteString(root.ErrOrStderr(), root.UsageString())
		return 2
	}
	return 1
}
