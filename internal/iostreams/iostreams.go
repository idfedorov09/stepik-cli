// Package iostreams provides the standard input/output streams used by commands.
//
// Commands never write to os.Stdout directly; they receive an IOStreams value,
// which makes them trivial to test.
package iostreams

import (
	"bytes"
	"io"
	"os"
)

// IOStreams holds the standard streams a command reads from and writes to.
type IOStreams struct {
	// In is the stream to read user input from.
	In io.Reader
	// Out is the stream for command results.
	Out io.Writer
	// ErrOut is the stream for diagnostics, progress and prompts.
	ErrOut io.Writer
}

// System returns IOStreams bound to the process standard streams.
func System() IOStreams {
	return IOStreams{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}
}

// NewTest returns IOStreams backed by in-memory buffers, together with the
// buffers themselves, for use in tests.
func NewTest() (streams IOStreams, in, out, errOut *bytes.Buffer) {
	in, out, errOut = &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{}
	return IOStreams{In: in, Out: out, ErrOut: errOut}, in, out, errOut
}
