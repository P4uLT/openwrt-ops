package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asu"
	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

const prepareFailure = "error: cannot prepare ASU request\n"

// asuNetwork groups the production client's operations at CLI wiring only.
// Individual commands receive only the operation they use.
type asuNetwork interface {
	Status(ctx context.Context, id string) (asuclient.BuildStatus, error)
	Fetch(ctx context.Context, id, destination string) (imageverify.Result, error)
	Submit(ctx context.Context, requestPath, approvedSHA256 string) (string, error)
}

// newASUCmd groups offline preparation and explicit network commands.
func newASUCmd(load func(string) (map[string]json.RawMessage, error), net asuNetwork) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "asu",
		Short: "Prepare Attended Sysupgrade requests locally or check a build",
		RunE: func(cmd *cobra.Command, args []string) error {
			return usageError{errors.New("a subcommand is required: prepare, status, fetch, or submit")}
		},
	}
	cmd.AddCommand(newASUPrepareCmd(load), newASUStatusCmd(net.Status), newASUFetchCmd(net.Fetch), newASUSubmitCmd(net.Submit))
	return cmd
}

func newASUPrepareCmd(load func(string) (map[string]json.RawMessage, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "prepare <manifest.json>",
		Short: "Render the ASU build request body and its SHA-256 without sending it",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("prepare takes exactly one manifest path")}
			}
			// A dash-prefixed path is an argument only when it follows the
			// end-of-flags marker; anything else pflag rejects as a flag
			// before this validator runs.
			if strings.HasPrefix(args[0], "-") && cmd.Flags().ArgsLenAtDash() != 0 {
				return usageError{errors.New("prepare takes exactly one manifest path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			versionCode, err := cmd.Flags().GetString("version-code")
			if err != nil {
				return err
			}
			filesystem, err := cmd.Flags().GetString("filesystem")
			if err != nil {
				return err
			}
			output, err := cmd.Flags().GetString("output")
			if err != nil {
				return err
			}
			if versionCode == "" {
				return usageError{errors.New("--version-code is required")}
			}

			data, err := load(args[0])
			if err != nil {
				io.WriteString(cmd.ErrOrStderr(), prepareFailure)
				return err
			}
			body, err := asu.PrepareRequest(data, versionCode, filesystem)
			if err != nil {
				io.WriteString(cmd.ErrOrStderr(), prepareFailure)
				return err
			}

			if output != "" {
				// Refuse to clobber an existing file: the request bytes are
				// reproducible, but silently replacing a previous request
				// hides which bytes were prepared.
				file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					io.WriteString(cmd.ErrOrStderr(), prepareFailure)
					return err
				}
				if _, err := file.Write(body); err != nil {
					file.Close()
					io.WriteString(cmd.ErrOrStderr(), prepareFailure)
					return err
				}
				if err := file.Close(); err != nil {
					io.WriteString(cmd.ErrOrStderr(), prepareFailure)
					return err
				}
			}

			stdout := cmd.OutOrStdout()
			fmt.Fprintf(stdout, "Endpoint: POST %s\n", asu.BuildEndpoint)
			fmt.Fprintf(stdout, "Request SHA-256: %s\n", asu.Digest(body))
			io.WriteString(stdout, "Nothing was sent.\n")
			if output != "" {
				fmt.Fprintf(stdout, "Wrote %s.\n", strconv.Quote(output))
			}
			return nil
		},
	}
	cmd.Flags().String("version-code", "", "expected revision guard from the target image (required)")
	cmd.Flags().String("filesystem", "squashfs", "filesystem selector for the build")
	cmd.Flags().StringP("output", "o", "", "write the request body to a new file")
	return cmd
}
