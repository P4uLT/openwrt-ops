package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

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
	cmd := commandGroup("asu", "Prepare requests or use the public Attended Sysupgrade service")
	cmd.AddCommand(newASUPrepareCmd(load), newASUStatusCmd(net.Status), newASUFetchCmd(net.Fetch), newASUSubmitCmd(net.Submit))
	return cmd
}

func newASUPrepareCmd(load func(string) (map[string]json.RawMessage, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "prepare MANIFEST --version-code CODE [--output NEW_FILE]",
		Short:   "Prepare an ASU request offline",
		Long:    "Prepare a request offline and report its SHA-256. With --output, save the request body to a new file, never stdout. The destination cannot be -. Nothing is sent or looked up.",
		Example: "  openwrt-ops asu prepare fixture-manifest.json --version-code r12345-example -o fixture-request.json",
		Args: func(cmd *cobra.Command, args []string) error {
			if !pathOperand(cmd, args) {
				return usageError{reason: "prepare takes exactly one manifest path"}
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
				return usageError{reason: "--version-code is required"}
			}
			if !asu.ValidVersionCode(versionCode) {
				return usageError{reason: "--version-code must be a revision token"}
			}
			if !asu.ValidFilesystem(filesystem) {
				return usageError{reason: "--filesystem must be a supported selector"}
			}
			if output == "-" {
				return usageError{reason: "--output must name a new file, not -"}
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

			digest := asu.Digest(body)
			return writeReport(cmd, prepareReport{SHA256: digest}, func(out io.Writer) {
				fmt.Fprintf(out, "Endpoint: POST %s\n", asu.BuildEndpoint)
				fmt.Fprintf(out, "Request SHA-256: %s\n", digest)
				io.WriteString(out, "Nothing was sent.\n")
				if output != "" {
					fmt.Fprintf(out, "Wrote %s.\n", strconv.Quote(output))
				}
			})
		},
	}
	cmd.Flags().String("version-code", "", "expected revision guard from the target image (required)")
	cmd.Flags().String("filesystem", "squashfs", "filesystem selector for the build")
	cmd.Flags().StringP("output", "o", "", "write the request body to a new file")
	addReportFormat(cmd)
	return cmd
}
