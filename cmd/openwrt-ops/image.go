package main

import (
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

const imageVerifyFailure = "error: cannot verify image\n"

// newImageCmd groups offline image inspection. Everything it runs reads
// regular local files; nothing is mounted or written.
func newImageCmd() *cobra.Command {
	cmd := commandGroup("image", "Verify downloaded images offline")
	cmd.AddCommand(newImageVerifyCmd())
	return cmd
}

func newImageVerifyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "verify IMAGE",
		Short:   "Verify a gzipped image offline",
		Long:    "Check a gzip file offline. The file must have a DOS/MBR partition table and SquashFS rootfs. Report size and layout. An expected SHA-256 checks transfer integrity, not authenticity. Nothing is mounted or written.",
		Example: "  openwrt-ops image verify fixture.img.gz",
		Args: func(cmd *cobra.Command, args []string) error {
			if !pathOperand(cmd, args) {
				return usageError{reason: "verify takes exactly one image path"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			expected, err := cmd.Flags().GetString("sha256")
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("sha256") && !asuclient.ValidSHA256(expected) {
				return usageError{reason: "--sha256 must be a 64-digit hexadecimal SHA-256"}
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
				return usageError{reason: "--max-expand-mib must be between 1 and 8796093022207"}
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

			return writeReport(cmd, projectImage(*result), func(out io.Writer) {
				fmt.Fprintf(out, "Verified %s: gzip %d bytes, expanded %d bytes.\n",
					strconv.Quote(path), result.GzipBytes, result.ExpandedBytes)
				fmt.Fprintf(out, "Rootfs: %d MiB (partition %d, type 0x83).\n",
					result.RootfsBytes/(1<<20), result.RootfsIndex)
				fmt.Fprintf(out, "SquashFS: v%d, %d bytes used.\n",
					result.SquashfsMajor, result.SquashfsBytesUsed)
				fmt.Fprintf(out, "Minimum target size: %d bytes.\n", result.MinTargetBytes)
				if result.PartitionEndBeyondImage {
					io.WriteString(out, "Note: partition end exceeds stored image; padded rootfs is not corruption.\n")
				}
				io.WriteString(out, "Nothing was mounted or written.\n")
			})
		},
	}
	cmd.Flags().String("sha256", "", "expected hex SHA-256 of the stored gzip file")
	cmd.Flags().Int64("max-expand-mib", 1536, "bound on the expanded image size")
	addReportFormat(cmd)
	return cmd
}
