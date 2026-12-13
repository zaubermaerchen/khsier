//go:build !windows

package khsier

// This file subscribes to SIGPIPE and classifies Unix downstream broken-pipe errors.

import (
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// SubscribeSIGPIPE must run first in main, before anything is written to
// stdout or stderr. Go raises SIGPIPE for an EPIPE on fd 1 and fd 2 unless it
// is subscribed, so a closed reader would otherwise kill the process before
// its exit status could be chosen (interface spec C5, G3). Once Notify has
// been called the runtime no longer terminates the process on SIGPIPE, and
// nothing needs to read the channel because Notify drops signals when it is
// full. The subscription is never undone on the process path. signal.Ignore is
// not used: SIG_IGN would be inherited by exec'd children.
func SubscribeSIGPIPE() {
	signal.Notify(sigpipeSignals, syscall.SIGPIPE)
}

var sigpipeSignals = make(chan os.Signal, 1)

func isBrokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE)
}
