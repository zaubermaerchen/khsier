//go:build !windows

package khsier

// This file verifies, in a subprocess of the real binary, that pre-start
// errors exit 2 without touching stdin or stdout, that meta options survive a
// closed stdout, and that an event write failure still wins over stdout EPIPE.

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// closedPipeWriter returns a pipe write end whose read end is already closed,
// so any write to it fails with EPIPE.
func closedPipeWriter(t *testing.T) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	return writer
}

func captureFile(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func fileContents(t *testing.T, f *os.File) string {
	t.Helper()
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// runBinary runs the built binary and returns its wait status. Extra files
// become descriptors 3 and up in the child.
func runBinary(t *testing.T, binary string, args []string, stdin, stdout, stderr *os.File, extra ...*os.File) syscall.WaitStatus {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.ExtraFiles = extra
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("khsier did not exit")
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return cmd.ProcessState.Sys().(syscall.WaitStatus)
}

func assertExitStatus(t *testing.T, status syscall.WaitStatus, want int) {
	t.Helper()
	if status.Signaled() {
		t.Fatalf("killed by signal %v, want exit %d", status.Signal(), want)
	}
	if !status.Exited() || status.ExitStatus() != want {
		t.Fatalf("status = %v, want exit %d", status, want)
	}
}

// unreadStdin returns a pipe read end holding payload, so the test can check
// afterwards that the child did not consume it.
func unreadStdin(t *testing.T, payload string) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	if _, err := writer.WriteString(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return reader
}

func assertStdinUnread(t *testing.T, stdin *os.File, payload string) {
	t.Helper()
	data, err := io.ReadAll(stdin)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != payload {
		t.Fatalf("stdin remaining = %q, want %q (child read stdin)", data, payload)
	}
}

func TestSubprocessPreStartErrorsExitTwo(t *testing.T) {
	binary := buildKhsierBinary(t)
	const payload = "must stay unread\n"
	for _, tt := range []struct {
		name string
		args []string
	}{
		{"unknown option", []string{"--bogus"}},
		{"positional", []string{"file"}},
		{"idle zero", []string{"--idle=0"}},
		{"idle missing", []string{"--idle"}},
		{"events-fd too small", []string{"--events-fd=2"}},
		{"events-fd closed descriptor", []string{"--events-fd=999"}},
		{"version combined", []string{"--version", "--idle=1s"}},
		{"describe combined", []string{"--describe", "--idle=1s"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdin, stdout, stderr := unreadStdin(t, payload), captureFile(t, "stdout"), captureFile(t, "stderr")
			assertExitStatus(t, runBinary(t, binary, tt.args, stdin, stdout, stderr), 2)
			if got := fileContents(t, stdout); got != "" {
				t.Fatalf("stdout = %q, want empty", got)
			}
			if got := fileContents(t, stderr); !strings.HasPrefix(got, "khsier: ") {
				t.Fatalf("stderr = %q, want a diagnostic", got)
			}
			assertStdinUnread(t, stdin, payload)
		})
	}
}

func TestSubprocessPreStartErrorWithClosedStderrExitsTwo(t *testing.T) {
	binary := buildKhsierBinary(t)
	for _, args := range [][]string{{"--bogus"}, {"--idle=0"}, {"--events-fd=999"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			stdout := captureFile(t, "stdout")
			status := runBinary(t, binary, args, unreadStdin(t, "x"), stdout, closedPipeWriter(t))
			assertExitStatus(t, status, 2)
			if got := fileContents(t, stdout); got != "" {
				t.Fatalf("stdout = %q, want empty", got)
			}
		})
	}
}

func TestSubprocessMetaOptionWithClosedStdoutExitsZero(t *testing.T) {
	binary := buildKhsierBinary(t)
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--version"}, {"--describe"}, {"--help", "--bogus"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			stderr := captureFile(t, "stderr")
			assertExitStatus(t, runBinary(t, binary, args, unreadStdin(t, "x"), closedPipeWriter(t), stderr), 0)
			if got := fileContents(t, stderr); got != "" {
				t.Fatalf("stderr = %q, want empty", got)
			}
		})
	}
}

func TestSubprocessHelpWithOtherArgumentsExitsZero(t *testing.T) {
	binary := buildKhsierBinary(t)
	for _, args := range [][]string{{"--idle=0", "--help"}, {"--bogus", "-h"}, {"-h", "file"}, {"--events-fd=999", "--help"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			const payload = "x"
			stdin, stdout, stderr := unreadStdin(t, payload), captureFile(t, "stdout"), captureFile(t, "stderr")
			assertExitStatus(t, runBinary(t, binary, args, stdin, stdout, stderr), 0)
			if got := fileContents(t, stdout); !strings.HasPrefix(got, "Usage:") {
				t.Fatalf("stdout = %q, want usage", got)
			}
			if got := fileContents(t, stderr); got != "" {
				t.Fatalf("stderr = %q, want empty", got)
			}
			assertStdinUnread(t, stdin, payload)
		})
	}
}

func TestSubprocessEventFailureThenStdoutEPIPEExitsOne(t *testing.T) {
	binary := buildKhsierBinary(t)
	t.Run("default stderr events", func(t *testing.T) {
		status := runBinary(t, binary, nil, unreadStdin(t, "data\n"), closedPipeWriter(t), closedPipeWriter(t))
		assertExitStatus(t, status, 1)
	})
	t.Run("events-fd", func(t *testing.T) {
		stderr := captureFile(t, "stderr")
		status := runBinary(t, binary, []string{"--events-fd=3"}, unreadStdin(t, "data\n"), closedPipeWriter(t), stderr, closedPipeWriter(t))
		assertExitStatus(t, status, 1)
		if got := fileContents(t, stderr); got != "" {
			t.Fatalf("stderr = %q, want empty", got)
		}
	})
}
