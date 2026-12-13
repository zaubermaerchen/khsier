package khsier

// This file verifies the exit status and output of --help, --version and
// --describe, including precedence of --help and write-failure handling.

import (
	"bytes"
	"errors"
	"strings"
	"syscall"
	"testing"
)

func TestRunHelpTakesPrecedenceOverOtherArguments(t *testing.T) {
	for _, args := range [][]string{
		{"--help", "--idle=1s"}, {"-h", "input"}, {"--idle=1s", "--help"}, {"--bogus", "-h"},
		{"--idle=0", "--help"}, {"--idle", "-h"}, {"--idle", "--help"}, {"--events-fd=1", "--help"},
		{"--events-fd", "--help"}, {"--version", "--help"}, {"--help", "--version"}, {"--describe", "-h"},
		{"-h", "--describe"}, {"--help", "--help"}, {"-h", "-h", "extra"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			input := newTimedReader(readStep{data: []byte("must not read")})
			var output, diagnostics bytes.Buffer
			if got := Run(args, input, &output, &diagnostics); got != 0 {
				t.Fatalf("Run(%q) = %d, want 0; stderr=%q", args, got, diagnostics.String())
			}
			if !strings.HasPrefix(output.String(), "Usage:") || diagnostics.Len() != 0 || input.readCount() != 0 {
				t.Fatalf("stdout=%q stderr=%q reads=%d", output.String(), diagnostics.String(), input.readCount())
			}
		})
	}
}

func TestRunMetaOptionWriteFailures(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--version"}, {"--describe"}} {
		t.Run(strings.Join(args, "_")+"/downstream disconnect", func(t *testing.T) {
			var diagnostics bytes.Buffer
			if got := Run(args, versionPanicReader{}, errorWriter{err: syscall.EPIPE}, &diagnostics); got != 0 {
				t.Fatalf("Run(%q) = %d, want 0", args, got)
			}
			if diagnostics.Len() != 0 {
				t.Fatalf("stderr = %q, want no diagnostic", diagnostics.String())
			}
		})
		t.Run(strings.Join(args, "_")+"/other error", func(t *testing.T) {
			var diagnostics bytes.Buffer
			if got := Run(args, versionPanicReader{}, errorWriter{err: errors.New("output unavailable")}, &diagnostics); got != 1 {
				t.Fatalf("Run(%q) = %d, want 1", args, got)
			}
			if !strings.HasPrefix(diagnostics.String(), "khsier: ") || !strings.Contains(diagnostics.String(), "output unavailable") {
				t.Fatalf("stderr = %q, want a diagnostic naming the write error", diagnostics.String())
			}
		})
		t.Run(strings.Join(args, "_")+"/short write", func(t *testing.T) {
			var diagnostics bytes.Buffer
			if got := Run(args, versionPanicReader{}, partialWriter{max: 1}, &diagnostics); got != 1 {
				t.Fatalf("Run(%q) = %d, want 1", args, got)
			}
			if !strings.Contains(diagnostics.String(), "short write") {
				t.Fatalf("stderr = %q, want short write diagnostic", diagnostics.String())
			}
		})
	}
}
