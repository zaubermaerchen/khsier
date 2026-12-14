package khsier

// This file verifies that pre-start diagnostics are written once, and that a
// writer that can block cannot keep the exit from happening (SPEC §9, §10;
// shared spec C3, G3).

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// failureDeadline only decides failure. A blocked diagnostic is abandoned
// after diagnosticWaitLimit (200 ms), so a few times that catches a regression
// to an unbounded wait while leaving room for CI scheduling.
const failureDeadline = 3 * time.Second

// blockedWriter returns a writer that is not an *os.File and whose writes
// block until the test ends, like a full stderr pipe wrapped by another writer.
func blockedWriter(t *testing.T) io.Writer {
	t.Helper()
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	return writer
}

// runWithin runs fn and fails the test if it does not return in time.
func runWithin(t *testing.T, fn func() int) int {
	t.Helper()
	result := make(chan int, 1)
	go func() { result <- fn() }()
	select {
	case code := <-result:
		return code
	case <-time.After(failureDeadline):
		t.Fatal("run did not return: the diagnostic write blocked the exit")
		return -1
	}
}

type recordingWriter struct {
	mu     sync.Mutex
	writes [][]byte
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writes = append(w.writes, append([]byte(nil), p...))
	return len(p), nil
}

func (w *recordingWriter) snapshot() [][]byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([][]byte(nil), w.writes...)
}

func TestWriteDiagnosticWritesOneFormattedMessage(t *testing.T) {
	var w recordingWriter
	writeDiagnostic(&w, "khsier: %v\n", errors.New("boom"))
	writes := w.snapshot()
	if len(writes) != 1 || string(writes[0]) != "khsier: boom\n" {
		t.Fatalf("writes = %q, want one write of the whole message", writes)
	}
}

func TestWriteDiagnosticIsSynchronousForNonBlockingWriters(t *testing.T) {
	var buffer bytes.Buffer
	var builder strings.Builder
	writeDiagnostic(&buffer, "a%d", 1)
	writeDiagnostic(&builder, "b%d", 2)
	writeDiagnostic(io.Discard, "c%d", 3)
	if buffer.String() != "a1" || builder.String() != "b2" {
		t.Fatalf("buffer=%q builder=%q", buffer.String(), builder.String())
	}
	for _, w := range []io.Writer{&buffer, &builder, io.Discard} {
		if !neverBlocks(w) {
			t.Fatalf("neverBlocks(%T) = false", w)
		}
	}
	for _, w := range []io.Writer{&recordingWriter{}, io.MultiWriter(&buffer), blockedWriter(t), nil} {
		if neverBlocks(w) {
			t.Fatalf("neverBlocks(%T) = true; only the allowlist is synchronous", w)
		}
	}
}

// gatedWriter reports entry on entered and holds each write until release is
// closed, so the test decides when the slow write finishes.
type gatedWriter struct {
	recordingWriter
	entered chan struct{}
	release chan struct{}
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	w.entered <- struct{}{}
	<-w.release
	return w.recordingWriter.Write(p)
}

// The writer is released only after it has been entered, so the write is
// observed in progress. A release that comes after diagnosticWaitLimit may
// find the diagnostic already abandoned, so the test asserts only that the call
// returns before failureDeadline and that any delivered write is the whole
// message, not that the message is delivered.
func TestWriteDiagnosticReturnsWhenGatedWriterIsReleased(t *testing.T) {
	w := &gatedWriter{entered: make(chan struct{}, 1), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		writeDiagnostic(w, "msg\n")
	}()
	select {
	case <-w.entered:
	case <-time.After(failureDeadline):
		t.Fatal("writer was not entered")
	}
	close(w.release)
	select {
	case <-done:
	case <-time.After(failureDeadline):
		t.Fatal("writeDiagnostic did not return after the writer was released")
	}
	for _, p := range w.snapshot() {
		if string(p) != "msg\n" {
			t.Fatalf("write = %q, want the whole message", p)
		}
	}
}

func TestWriteDiagnosticIsBoundedForBlockingWriter(t *testing.T) {
	w := blockedWriter(t)
	start := time.Now()
	runWithin(t, func() int { writeDiagnostic(w, "khsier: x\n"); return 0 })
	if elapsed := time.Since(start); elapsed < diagnosticWaitLimit/2 {
		t.Fatalf("returned after %v, before the bound was reached", elapsed)
	}
}

func TestWriteDiagnosticIgnoresWriteError(t *testing.T) {
	writer := writerFunc(func([]byte) (int, error) { return 0, errors.New("closed") })
	runWithin(t, func() int { writeDiagnostic(writer, "x"); return 0 })
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestPreStartErrorsExitTwoWithBlockedDiagnosticWriter(t *testing.T) {
	for _, args := range [][]string{
		{"--bogus"},
		{"positional"},
		{"--idle=0"},
		{"--events-fd=2"},
		{"--events-fd=2147483647"},
		{"--version", "--idle=1s"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			input := newTimedReader(readStep{data: []byte("data")})
			var output bytes.Buffer
			got := runWithin(t, func() int { return Run(args, input, &output, blockedWriter(t)) })
			if got != 2 {
				t.Fatalf("status = %d, want 2", got)
			}
			if input.readCount() != 0 || output.Len() != 0 {
				t.Fatalf("reads=%d stdout=%q", input.readCount(), output.Bytes())
			}
		})
	}
}

func TestMetaOutputWriteErrorExitsOneWithBlockedDiagnosticWriter(t *testing.T) {
	failing := writerFunc(func([]byte) (int, error) { return 0, errors.New("disk full") })
	for _, args := range [][]string{{"--help"}, {"--version"}, {"--describe"}} {
		t.Run(args[0], func(t *testing.T) {
			got := runWithin(t, func() int { return Run(args, strings.NewReader(""), failing, blockedWriter(t)) })
			if got != 1 {
				t.Fatalf("status = %d, want 1", got)
			}
		})
	}
}

func TestPreStartDiagnosticIsOneWrite(t *testing.T) {
	var w recordingWriter
	if got := Run([]string{"--bogus"}, strings.NewReader(""), io.Discard, &w); got != 2 {
		t.Fatalf("status = %d", got)
	}
	writes := w.snapshot()
	if len(writes) != 1 || !strings.HasPrefix(string(writes[0]), "khsier: ") || !strings.HasSuffix(string(writes[0]), "\n") {
		t.Fatalf("writes = %q", writes)
	}
}
