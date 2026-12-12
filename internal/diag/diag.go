// Package diag owns the shape of every failure notify reports on stderr: a
// first line beginning "notify: ", then, when there is detail, one empty line
// and the detail, quoted or not.
package diag

import (
	"errors"
	"io"
	"strings"
)

// Error is a failure with a one-line summary and optional detail. When Quoted
// is true the detail is another program's output and is written with every
// line prefixed "> ".
type Error struct {
	Summary string
	Detail  string
	Quoted  bool
}

// Error returns the summary.
func (e *Error) Error() string {
	return e.Summary
}

const prefix = "notify: "

// Write writes err to w in the diagnostic form. Write errors are ignored: a
// diagnostic is the last thing the program says.
func Write(w io.Writer, err error) {
	var b strings.Builder
	b.WriteString(prefix)
	var de *Error
	if !errors.As(err, &de) {
		b.WriteString(err.Error())
		b.WriteString("\n")
		_, _ = io.WriteString(w, b.String())
		return
	}
	b.WriteString(de.Summary)
	b.WriteString("\n")
	if de.Detail != "" {
		b.WriteString("\n")
		if de.Quoted {
			for line := range strings.SplitSeq(strings.TrimSuffix(de.Detail, "\n"), "\n") {
				b.WriteString("> ")
				b.WriteString(line)
				b.WriteString("\n")
			}
		} else {
			b.WriteString(de.Detail)
			if !strings.HasSuffix(de.Detail, "\n") {
				b.WriteString("\n")
			}
		}
	}
	_, _ = io.WriteString(w, b.String())
}

// MaxQuoteBytes is the most a Head keeps.
const MaxQuoteBytes = 65536

// Head keeps the first MaxQuoteBytes bytes written to it and discards the
// rest. Its zero value is ready to use.
type Head struct {
	buf []byte
}

// Write keeps what fits under MaxQuoteBytes and always reports success.
func (h *Head) Write(p []byte) (int, error) {
	if room := MaxQuoteBytes - len(h.buf); room > 0 {
		keep := p[:min(room, len(p))]
		if need := len(h.buf) + len(keep); need > cap(h.buf) {
			grown := make([]byte, len(h.buf), min(MaxQuoteBytes, max(2*cap(h.buf), need)))
			copy(grown, h.buf)
			h.buf = grown
		}
		h.buf = append(h.buf, keep...)
	}
	return len(p), nil
}

// String returns the bytes kept.
func (h *Head) String() string {
	return string(h.buf)
}
