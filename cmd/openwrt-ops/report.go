package main

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"

	"github.com/P4uLT/openwrt-ops/internal/asuclient"
	"github.com/P4uLT/openwrt-ops/internal/imageverify"
)

const reportFailure = "error: cannot write command report\n"

func addReportFormat(cmd *cobra.Command) {
	format := cmd.Flags().String("format", "text", "report format: text or json")
	cmd.PreRunE = func(*cobra.Command, []string) error {
		if *format != "text" && *format != "json" {
			return usageError{reason: "--format must be text or json"}
		}
		return nil
	}
}

// Keep the first error from text renderers that make several writes.
type reportWriter struct {
	out io.Writer
	err error
}

func (w *reportWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	var n int
	n, w.err = w.out.Write(p)
	if n != len(p) && w.err == nil {
		w.err = io.ErrShortWrite
	}
	return n, w.err
}

func writeReport(cmd *cobra.Command, result any, text func(io.Writer)) error {
	w := &reportWriter{out: cmd.OutOrStdout()}
	format, _ := cmd.Flags().GetString("format") // Legacy text leaves do not have this flag.
	if format == "json" {
		if err := json.NewEncoder(w).Encode(result); err != nil {
			w.err = err
		}
	} else {
		text(w)
	}
	if w.err != nil {
		io.WriteString(cmd.ErrOrStderr(), reportFailure)
	}
	return w.err
}

type manifestReport struct {
	Valid bool `json:"valid"`
}

type prepareReport struct {
	SHA256 string `json:"sha256"`
}

type submitReport struct {
	BuildID string `json:"build_id"`
}

type pendingReport struct {
	State asuclient.State `json:"state"`
}

type buildImageReport struct {
	Name       string `json:"name"`
	Filesystem string `json:"filesystem"`
	Type       string `json:"type"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
}

type doneReport struct {
	State   asuclient.State    `json:"state"`
	Target  string             `json:"target"`
	Profile string             `json:"profile"`
	BinDir  string             `json:"bin_dir"`
	Images  []buildImageReport `json:"images"`
}

func projectDone(s asuclient.BuildStatus) doneReport {
	images := make([]buildImageReport, 0, len(s.Images))
	for _, image := range s.Images {
		images = append(images, buildImageReport{
			Name: image.Name, Filesystem: image.Filesystem, Type: image.Type,
			Size: image.Size, SHA256: image.SHA256,
		})
	}
	return doneReport{State: s.State, Target: s.Target, Profile: s.Profile, BinDir: s.BinDir, Images: images}
}

type imageReport struct {
	GzipBytes               int64 `json:"gzip_bytes"`
	ExpandedBytes           int64 `json:"expanded_bytes"`
	RootfsIndex             int   `json:"rootfs_index"`
	RootfsBytes             int64 `json:"rootfs_bytes"`
	MinTargetBytes          int64 `json:"min_target_bytes"`
	PartitionEndBeyondImage bool  `json:"partition_end_beyond_image"`
	SquashfsMajor           int   `json:"squashfs_major"`
	SquashfsBytesUsed       int64 `json:"squashfs_bytes_used"`
}

func projectImage(r imageverify.Result) imageReport {
	return imageReport{
		GzipBytes: r.GzipBytes, ExpandedBytes: r.ExpandedBytes, RootfsIndex: r.RootfsIndex,
		RootfsBytes: r.RootfsBytes, MinTargetBytes: r.MinTargetBytes,
		PartitionEndBeyondImage: r.PartitionEndBeyondImage,
		SquashfsMajor:           r.SquashfsMajor, SquashfsBytesUsed: r.SquashfsBytesUsed,
	}
}
