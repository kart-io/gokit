//go:build windows

package app

import (
	"os"
)

// defaultSignals returns the default set of signals that trigger graceful
// shutdown. Windows only supports os.Interrupt (SIGTERM/SIGQUIT are not
// available). Override with WithSignals.
func defaultSignals() []os.Signal {
	return []os.Signal{os.Interrupt}
}
