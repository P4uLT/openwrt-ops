package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

const (
	statusFailure = "error: cannot check ASU build\n"
	fetchFailure  = "error: cannot fetch ASU image\n"
	submitFailure = "error: cannot submit ASU request\n"
)

// Only network commands catch termination signals; offline commands
// retain the process's default signal behavior.
func networkContext(cmd *cobra.Command) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
}

// newASUStatusCmd checks one build by identifier with a single GET. It
// prints the projected state and image summaries; it never prints build
// logs, echoed requests, or raw response bodies, and it never polls.
func newASUStatusCmd(check func(context.Context, string) (asuclient.BuildStatus, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "status <build-id>",
		Short: "Check one ASU build with a single network GET",
		Long: "Check one ASU build by its 64-digit hex build identifier.\n" +
			"Performs exactly one GET against the public build service and\n" +
			"reports the projected state and image summaries. Pending builds\n" +
			"are reported as pending; look again manually. Nothing is sent\n" +
			"besides the identifier in the URL, and no polling or retry occurs.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !asuclient.ValidBuildID(args[0]) {
				return usageError{errors.New("status takes exactly one 64-digit lowercase hex build identifier")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := networkContext(cmd)
			defer stop()
			status, err := check(ctx, args[0])
			if err != nil {
				if errors.Is(err, context.Canceled) {
					io.WriteString(cmd.ErrOrStderr(), "error: canceled\n")
				} else {
					io.WriteString(cmd.ErrOrStderr(), statusFailure)
				}
				return err
			}
			out := cmd.OutOrStdout()
			switch status.State {
			case asuclient.StateDone:
				fmt.Fprintf(out, "State: done\n")
				fmt.Fprintf(out, "Target: %q\n", status.Target)
				fmt.Fprintf(out, "Profile: %q\n", status.Profile)
				fmt.Fprintf(out, "Bin dir: %q\n", status.BinDir)
				io.WriteString(out, "Images:\n")
				for _, image := range status.Images {
					fmt.Fprintf(out, "  - %q %q %q %d bytes sha256:%q\n",
						image.Name, image.Filesystem, image.Type, image.Size, image.SHA256)
				}
				return nil
			case asuclient.StatePending:
				fmt.Fprintf(out, "State: pending\n")
				return nil
			case asuclient.StateFailed:
				io.WriteString(cmd.ErrOrStderr(), "error: ASU build failed\n")
				return errors.New("ASU build failed")
			case asuclient.StateNotFound:
				io.WriteString(cmd.ErrOrStderr(), "error: ASU build not found (possibly expired)\n")
				return errors.New("ASU build not found")
			default:
				io.WriteString(cmd.ErrOrStderr(), statusFailure)
				return errors.New("unknown ASU build state")
			}
		},
	}
}

// newASUFetchCmd downloads and verifies the single SquashFS factory image
// of a completed build. It performs its own one status lookup plus one
// artifact download against the fixed public origin, verifies size,
// digest, and layout before publishing atomically, never replaces an
// existing output, and never retries.
func newASUFetchCmd(fetch func(context.Context, string, string) (imageverify.Result, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fetch <build-id>",
		Short: "Download and verify one completed ASU build's image",
		Long: "Download and verify the SquashFS factory image of one\n" +
			"completed ASU build. Performs exactly one status lookup and\n" +
			"one artifact download against the public build service, then\n" +
			"checks the compressed size, the service SHA-256, the MBR\n" +
			"partition table, and the SquashFS rootfs layout before\n" +
			"publishing. A service digest proves transfer integrity, not\n" +
			"authenticity. The output is created atomically and never\n" +
			"replaces an existing path. Incomplete builds are refused.\n" +
			"No retry, resume, or fallback occurs.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || !asuclient.ValidBuildID(args[0]) {
				return usageError{errors.New("fetch takes exactly one 64-digit lowercase hex build identifier")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			output, err := cmd.Flags().GetString("output")
			if err != nil {
				return err
			}
			if output == "" {
				return usageError{errors.New("--output is required")}
			}
			ctx, stop := networkContext(cmd)
			defer stop()
			result, err := fetch(ctx, args[0], output)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					io.WriteString(cmd.ErrOrStderr(), "error: canceled\n")
				} else {
					io.WriteString(cmd.ErrOrStderr(), fetchFailure)
				}
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Saved: %s\n", strconv.Quote(output))
			fmt.Fprintf(out, "Compressed size: %d bytes\n", result.GzipBytes)
			fmt.Fprintf(out, "Rootfs: %d MiB\n", result.RootfsBytes>>20)
			fmt.Fprintf(out, "SquashFS v%d, bytes used %d\n", result.SquashfsMajor, result.SquashfsBytesUsed)
			fmt.Fprintf(out, "Minimum target size: %d bytes (%d MiB)\n", result.MinTargetBytes, result.MinTargetBytes>>20)
			return nil
		},
	}
	cmd.Flags().StringP("output", "o", "", "verified image output path (required, never replaced)")
	return cmd
}

// newASUSubmitCmd sends one approved request in a single explicit POST.
// It requires the operator's exact approved digest, never retries, and
// reports a lost response as an unknown outcome rather than permission
// to resend.
func newASUSubmitCmd(submit func(context.Context, string, string) (string, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "submit <request.json> --sha256 <approved-sha256>",
		Short: "Send one approved ASU build request in a single POST",
		Long: "Send one prepared ASU build request to the public build\n" +
			"service with a single POST and print the returned build\n" +
			"identifier. The request must be a regular local file in the\n" +
			"exact nine-field prepared form, and --sha256 must match the\n" +
			"SHA-256 of the bytes actually sent; the flag is required so the\n" +
			"send is a deliberate, owner-approved act. The service is\n" +
			"shared: submitted requests and their builds may be publicly\n" +
			"observable. Nothing is retried, polled, or resent\n" +
			"automatically. If the response is lost, the outcome is\n" +
			"reported as unknown: the service may still have accepted the\n" +
			"request, and resending needs a new explicit approval.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("submit takes exactly one request path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			approved, err := cmd.Flags().GetString("sha256")
			if err != nil {
				return err
			}
			if !asuclient.ValidSHA256(approved) {
				return usageError{errors.New("--sha256 must be a 64-digit hexadecimal SHA-256")}
			}
			ctx, stop := networkContext(cmd)
			defer stop()
			id, err := submit(ctx, args[0], approved)
			if err != nil {
				stderr := cmd.ErrOrStderr()
				switch {
				case errors.Is(err, asuclient.ErrOutcomeUnknown):
					io.WriteString(stderr, "error: submit outcome is unknown; the service may have accepted the request\n")
				case errors.Is(err, context.Canceled):
					io.WriteString(stderr, "error: canceled\n")
				default:
					io.WriteString(stderr, submitFailure)
				}
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Build ID: %s\n", id)
			return nil
		},
	}
	cmd.Flags().String("sha256", "", "approved 64-digit hex SHA-256 of the exact request bytes (required)")
	return cmd
}
