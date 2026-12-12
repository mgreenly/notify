// Package body decides whether stdin holds a message body at all, by looking
// ahead only as far as the first character that is not whitespace, and
// replays what it read in front of the rest.
package body

import (
	"io"
	"unicode"
	"unicode/utf8"

	"github.com/mgreenly/notify/internal/diag"
)

// PeekBytes is how many bytes of leading whitespace Check reads before it
// leaves the decision to the end of the stream.
const PeekBytes = 65536

// ErrEmpty reports a body that holds only whitespace.
var ErrEmpty = &diag.Error{Summary: "the message body on stdin is empty"}

// readChunk is the most Check asks of r in one read.
const readChunk = 4096

// scanner classifies a stream as all whitespace or not, carrying a rune's
// leading bytes across reads.
type scanner struct {
	pending [utf8.UTFMax]byte
	npend   int
	solid   bool // a rune that is not whitespace has been seen
}

// feed classifies p, which follows what was fed before. It returns true once
// a rune that is not whitespace has been seen, and stops scanning then.
func (s *scanner) feed(p []byte) bool {
	for len(p) > 0 && !s.solid {
		if s.npend > 0 {
			n := copy(s.pending[s.npend:], p)
			buf := s.pending[:s.npend+n]
			if !utf8.FullRune(buf) {
				s.npend += n
				return false
			}
			r, size := utf8.DecodeRune(buf)
			s.classify(r, size)
			if size <= s.npend {
				// The pending bytes do not begin a valid encoding: the
				// rest of them are classified again on their own.
				s.npend = copy(s.pending[:], s.pending[size:s.npend])
				continue
			}
			p = p[size-s.npend:]
			s.npend = 0
			continue
		}
		if !utf8.FullRune(p) {
			s.npend = copy(s.pending[:], p)
			return false
		}
		r, size := utf8.DecodeRune(p)
		s.classify(r, size)
		p = p[size:]
	}
	return s.solid
}

func (s *scanner) classify(r rune, size int) {
	if (r == utf8.RuneError && size == 1) || !unicode.IsSpace(r) {
		s.solid = true
	}
}

// end classifies the end of the stream: leading bytes of a rune left
// incomplete do not begin a valid encoding, so they are not whitespace.
func (s *scanner) end() bool {
	if s.npend > 0 {
		s.solid = true
	}
	return s.solid
}

// Check reads r until it sees a rune that is not whitespace, r ends, or it
// has read more than PeekBytes bytes. A body that ends all whitespace gives
// ErrEmpty. Otherwise it returns a reader that yields every byte of r.
func Check(r io.Reader) (io.Reader, error) {
	buf := make([]byte, 0, PeekBytes+readChunk)
	var s scanner
	for {
		n, err := r.Read(buf[len(buf):min(len(buf)+readChunk, cap(buf))])
		buf = buf[:len(buf)+n]
		if s.feed(buf[len(buf)-n:]) {
			if err == io.EOF {
				return &replay{head: buf, eof: true}, nil
			}
			if err != nil {
				return nil, err
			}
			return &replay{head: buf, r: r}, nil
		}
		if err == io.EOF {
			if s.end() {
				return &replay{head: buf, eof: true}, nil
			}
			return nil, ErrEmpty
		}
		if err != nil {
			return nil, err
		}
		if len(buf) > PeekBytes {
			return &replay{head: buf, r: r, watch: &s}, nil
		}
	}
}

// replay yields the bytes Check read, then the rest of r. When watch is set,
// the body has been all whitespace so far, and it ends in ErrEmpty unless a
// rune that is not whitespace turns up.
type replay struct {
	head  []byte
	r     io.Reader
	eof   bool
	err   error
	watch *scanner
}

func (p *replay) Read(b []byte) (int, error) {
	if len(p.head) > 0 {
		n := copy(b, p.head)
		p.head = p.head[n:]
		return n, nil
	}
	if p.err != nil {
		return 0, p.err
	}
	if p.eof {
		return 0, io.EOF
	}
	n, err := p.r.Read(b)
	if p.watch != nil && p.watch.feed(b[:n]) {
		p.watch = nil
	}
	if err == io.EOF {
		if p.watch != nil && !p.watch.end() {
			p.err = ErrEmpty
			return n, ErrEmpty
		}
		p.eof = true
	} else if err != nil {
		p.err = err
	}
	return n, err
}
