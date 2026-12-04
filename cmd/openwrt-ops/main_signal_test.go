//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestOfflinePrepareSIGTERM(t *testing.T) {
	const inputEnv = "OPENWRT_OPS_TEST_SIGNAL_INPUT"
	if input := os.Getenv(inputEnv); input != "" {
		os.Args = []string{"openwrt-ops", "asu", "prepare", input, "--version-code", "r0000-synthetic"}
		main()
		return
	}

	input := filepath.Join(t.TempDir(), "synthetic.fifo")
	if err := syscall.Mkfifo(input, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOfflinePrepareSIGTERM$")
	cmd.Env = append(os.Environ(), inputEnv+"="+input)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()

	// A writer can open only once the CLI reaches its offline file load.
	// Keep the writer open without sending any bytes so the loader blocks.
	var writer *os.File
	for writer == nil {
		f, err := os.OpenFile(input, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			writer = f
			break
		}
		if !errors.Is(err, syscall.ENXIO) {
			t.Fatalf("open FIFO writer: %v", err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("offline command never opened its input")
		case <-time.After(5 * time.Millisecond):
		}
	}
	defer writer.Close()

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	var exited *exec.ExitError
	err := cmd.Wait()
	if !errors.As(err, &exited) || exited.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
		t.Fatalf("offline prepare should terminate on SIGTERM, got %v", err)
	}
}
