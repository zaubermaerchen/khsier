package khsier

// This file writes pre-start diagnostics so that a closed or stalled stderr
// cannot keep the process from exiting with its status (SPEC §9; shared spec
// C3, G3). Event writes do not use it: they stay synchronous so that a slow
// reader applies backpressure (SPEC §6.4).

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"
)

// diagnosticWaitLimit bounds how long a diagnostic may delay the exit.
const diagnosticWaitLimit = 200 * time.Millisecond

// writeDiagnostic formats one message, writes it with a single write, and
// waits for that write for at most diagnosticWaitLimit. khsier exits right
// after a pre-start error, so a write still blocked at the bound (a full
// stderr pipe) is abandoned instead of holding the process, and the diagnostic
// may be lost. A closed reader surfaces as an ignored EPIPE error; SIGPIPE is
// already subscribed by main.
//
// In default mode stderr is also the event destination, but a diagnostic is
// written only on paths that exit before the first event, so the abandoned
// write has no concurrent event writer to interleave with.
//
// Only writers known never to block are written synchronously. Any other
// writer, including ones that merely wrap a pipe, can block, so it gets the
// bounded path.
func writeDiagnostic(w io.Writer, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if neverBlocks(w) {
		_, _ = io.WriteString(w, message)
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.WriteString(w, message)
	}()
	timer := time.NewTimer(diagnosticWaitLimit)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

// neverBlocks reports whether a write to w is known to return without waiting
// for another party. It is an allowlist: an unknown writer is assumed to block.
func neverBlocks(w io.Writer) bool {
	switch w.(type) {
	case *bytes.Buffer, *strings.Builder:
		return true
	}
	return w == io.Discard
}
