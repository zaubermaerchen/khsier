// Package main is the thin khsier executable adapter.
package main

import (
	"os"

	"github.com/zaubermaerchen/khsier/internal/khsier"
)

func main() {
	// Before anything is written to stdout or stderr, so a closed reader
	// surfaces as EPIPE instead of killing the process (interface spec G3).
	khsier.SubscribeSIGPIPE()
	os.Exit(khsier.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
