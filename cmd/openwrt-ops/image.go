package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

const imageVerifyFailure = "error: cannot verify image\n"

// newImageCmd groups offline image inspection. Everything it runs reads
// regular local files; nothing is mounted or written.
func newImageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "image",
		Short: "Verify downloaded images offline",
		RunE: func(cmd *cobra.Command, args []string) error {
			return usageError{errors.New("a subcommand is required: verify")}
		},
	}
	cmd.AddCommand(newImageVerifyCmd())
	return cmd
}

func newImageVerifyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify [--sha256 <expected>] [--max-expand-mib <n>] <image.img.gz>",
		Short: "Check a gzipped image offline before any installation",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] == "" {
				return usageError{errors.New("verify takes exactly one image path")}
			}
			// A dash-prefixed path is an argument only when it follows the
			// end-of-flags marker; anything else pflag rejects as a flag
			// before this validator runs.
			if strings.HasPrefix(args[0], "-") && cmd.Flags().ArgsLenAtDash() != 0 {
				return usageError{errors.New("verify takes exactly one image path")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			expected, err := cmd.Flags().GetString("sha256")
			if err != nil {
				return err
			}
			maxExpandMiB, err := cmd.Flags().GetInt64("max-expand-mib")
			if err != nil {
				return err
			}
			// The bound is a safety knob: a non-positive value must not
			// silently fall back to the loosest default, and the MiB to
			// byte shift must not overflow int64.
			const maxExpandUpperBound = math.MaxInt64 >> 20
			if maxExpandMiB < 1 || maxExpandMiB > maxExpandUpperBound {
				return usageError{errors.New("--max-expand-mib must be between 1 and 8796093022207")}
			}
			opts := imageverify.Options{
				ExpectedSHA256: expected,
				MaxExpandBytes: maxExpandMiB << 20,
			}
			path := args[0]
			result, err := imageverify.Verify(path, opts)
			if err != nil {
				io.WriteString(cmd.ErrOrStderr(), imageVerifyFailure)
				return err
			}

			stdout := cmd.OutOrStdout()
			fmt.Fprintf(stdout, "Verified %s: gzip %d bytes, expanded %d bytes.\n",
				strconv.Quote(path), result.GzipBytes, result.ExpandedBytes)
			fmt.Fprintf(stdout, "Rootfs: %d MiB (partition %d, type 0x83).\n",
				result.RootfsBytes/(1<<20), result.RootfsIndex)
			fmt.Fprintf(stdout, "SquashFS: v%d, %d bytes used.\n",
				result.SquashfsMajor, result.SquashfsBytesUsed)
			fmt.Fprintf(stdout, "Minimum target size: %d bytes.\n", result.MinTargetBytes)
			if result.PartitionEndBeyondImage {
				io.WriteString(stdout, "Note: partition end exceeds stored image; padded rootfs is not corruption.\n")
			}
			io.WriteString(stdout, "Nothing was mounted or written.\n")
			return nil
		},
	}
	cmd.Flags().String("sha256", "", "expected hex SHA-256 of the stored gzip file")
	cmd.Flags().Int64("max-expand-mib", 1536, "bound on the expanded image size")
	return cmd
}
