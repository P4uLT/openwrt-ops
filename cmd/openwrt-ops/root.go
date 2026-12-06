package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/backupaudit"
)

// Only fixed, repository-authored reasons may reach the diagnostic.
type usageError struct {
	reason string
	topic  *cobra.Command
}

func (e usageError) Error() string { return e.reason }

func commandGroup(name, summary string) *cobra.Command {
	unknown := "unknown subcommand"
	if name == "openwrt-ops" {
		unknown = "unknown command"
	}
	return &cobra.Command{
		Use: name, Short: summary,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{reason: unknown}
			}
			return nil
		},
		RunE: func(*cobra.Command, []string) error {
			return usageError{reason: "a subcommand is required"}
		},
	}
}

// Resolve help topics without dispatching a leaf or printing Cobra's raw
// discovery errors. Hidden compatibility entry points still support help.
func helpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use: "help [COMMAND]", Short: "Show help for a command",
		RunE: func(_ *cobra.Command, args []string) error {
			topic := root
			for _, name := range args {
				var next *cobra.Command
				for _, child := range topic.Commands() {
					if child.Name() == name {
						next = child
						break
					}
				}
				if next == nil {
					return usageError{reason: "unknown help topic", topic: topic}
				}
				topic = next
			}
			return topic.Help()
		},
	}
}

// newRootCmd wires the production root: offline loaders plus the
// public ASU client for the network commands.
func newRootCmd(load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error)) *cobra.Command {
	return newRootCmdWithASU(load, audit, asuclient.New())
}

// newRootCmdWithASU builds the root with injected ASU network commands.
// Tests drive it with fakes; the production path above uses the fixed
// public client.
func newRootCmdWithASU(load func(string) (map[string]json.RawMessage, error), audit func(string) (backupaudit.Findings, error), net asuNetwork) *cobra.Command {
	root := commandGroup("openwrt-ops", "Prepare firmware and inspect OpenWrt data")
	root.Version = version
	root.SilenceUsage = true
	root.SilenceErrors = true
	root.CompletionOptions.HiddenDefaultCmd = true
	root.SetHelpCommand(helpCommand(root))
	root.SetFlagErrorFunc(func(*cobra.Command, error) error {
		return usageError{reason: "invalid or unknown flag"}
	})
	firmware := commandGroup("firmware", "Check firmware inputs")
	validateManifest := newValidateCmd(load)
	addReportFormat(validateManifest)
	firmware.AddCommand(validateManifest)
	backup := commandGroup("backup", "Inspect OpenWrt backups")
	backup.AddCommand(newAuditCmd(audit, false))
	validate, legacyAudit := newValidateCmd(load), newAuditCmd(audit, true)
	validate.Hidden, legacyAudit.Hidden = true, true
	validate.Example = "  openwrt-ops validate fixture-manifest.json"
	root.AddCommand(firmware, backup, validate, legacyAudit, newASUCmd(load, net), newImageCmd(), newMigrationCmd())
	return root
}

// A dash-prefixed path is an operand only after the end-of-flags marker.
func pathOperand(cmd *cobra.Command, args []string) bool {
	return len(args) == 1 && args[0] != "" &&
		(!strings.HasPrefix(args[0], "-") || cmd.Flags().ArgsLenAtDash() == 0)
}

func execute(root *cobra.Command, args []string) int {
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	if err == nil {
		return 0
	}
	var usage usageError
	if errors.As(err, &usage) {
		if usage.topic != nil {
			cmd = usage.topic
		}
		fmt.Fprintf(root.ErrOrStderr(), "error: %s\nRun '%s --help' for usage.\n", usage.reason, cmd.CommandPath())
		return 2
	}
	return 1
}
