//go:build aix || android || darwin || dragonfly || freebsd || illumos || ios || linux || netbsd || openbsd || solaris

package khsier

// This file exercises the real binary with a stalled stderr on pre-start
// error paths, so that the exit-2 contract holds even when the stderr reader
// never reads (SPEC §9; shared spec C3, G3). Closed stderr is covered in
// exit_status_unix_test.go.

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// fullBlockingPipe returns a pipe write end whose buffer is full and which is
// back in blocking mode, so the next write blocks until a reader drains it.
// The read end stays open and unread.
func fullBlockingPipe(t *testing.T) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	fd := int(writer.Fd()) // Fd switches the descriptor to blocking mode.
	if err := unix.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	chunk := make([]byte, 4096)
	for {
		if _, err := unix.Write(fd, chunk); err != nil {
			if err == unix.EAGAIN {
				break
			}
			t.Fatal(err)
		}
	}
	if err := unix.SetNonblock(fd, false); err != nil {
		t.Fatal(err)
	}
	return writer
}

func TestSubprocessPreStartErrorWithStalledStderrExitsTwo(t *testing.T) {
	binary := buildKhsierBinary(t)
	const payload = "must stay unread\n"
	for _, args := range [][]string{
		{"--bogus"},
		{"--idle=0"},
		{"--events-fd=2"},
		{"--events-fd=999"},
		{"--version", "--idle=1s"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			stdin, stdout := unreadStdin(t, payload), captureFile(t, "stdout")
			status := runBinary(t, binary, args, stdin, stdout, fullBlockingPipe(t))
			assertExitStatus(t, status, 2)
			if got := fileContents(t, stdout); got != "" {
				t.Fatalf("stdout = %q, want empty", got)
			}
			assertStdinUnread(t, stdin, payload)
		})
	}
}
