//go:build unix

package app

import (
	"os"
	"syscall"
)

// defaultSignals returns the default set of signals that trigger graceful
// shutdown. Override with WithSignals.
func defaultSignals() []os.Signal {
	return []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT}
}
