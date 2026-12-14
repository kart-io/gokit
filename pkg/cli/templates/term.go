package templates

import "io"

const defaultWordWrapperLimit = 80

// newResponsiveWriter returns w unchanged. The upstream term.NewResponsiveWriter
// installs terminal-resize handling; a passthrough writer is used here to avoid
// pulling the k8s.io/kubectl dependency into this module.
func newResponsiveWriter(w io.Writer) io.Writer { return w }

// getWordWrapperLimit returns a fixed wrap limit in columns. The upstream term
// reads the terminal width dynamically; a fixed 80 keeps long flag help lines
// readable without terminal-size dependencies.
func getWordWrapperLimit() (uint, error) { return defaultWordWrapperLimit, nil }