//go:build windows

package khsier

// This file subscribes to SIGPIPE (a no-op on Windows) and classifies broken-pipe errors.

import (
	"errors"
	"syscall"
)

const windowsErrorNoData = syscall.Errno(0xe8) // ERROR_NO_DATA (232): the pipe is being closed.

// SubscribeSIGPIPE does nothing: Windows has no SIGPIPE.
func SubscribeSIGPIPE() {}

func isBrokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ERROR_BROKEN_PIPE) ||
		errors.Is(err, windowsErrorNoData)
}
