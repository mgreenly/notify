package diag_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"testing"

	"github.com/mgreenly/notify/internal/diag"
)

// typed returns v as a T; calling it with an explicit T checks at compile
// time that v has the declared type.
func typed[T any](v T) T { return v }

// R-RX1N-0C0H: Error has the fields Summary, Detail and Quoted, and *Error has
// the method Error() string.
func TestErrorType(t *testing.T) {
	e := &diag.Error{Summary: "s", Detail: "d", Quoted: true}
	f := typed[func() string](e.Error)
	var err error = e
	_ = f()
	var back *diag.Error
	if !errors.As(err, &back) || back != e {
		t.Fatal("*diag.Error is not recoverable as an error")
	}
	summary, detail := typed[string](e.Summary), typed[string](e.Detail)
	quoted := typed[bool](e.Quoted)
	if summary != "s" || detail != "d" || !quoted {
		t.Fatalf("fields not as constructed: %+v", *e)
	}
}

// R-RY9J-E3R6: (*Error).Error returns Summary.
func TestErrorReturnsSummary(t *testing.T) {
	for _, e := range []*diag.Error{
		{Summary: "config is missing"},
		{Summary: "x failed: exit status 1", Detail: "some detail", Quoted: true},
		{Summary: "", Detail: "detail only"},
	} {
		if got := e.Error(); got != e.Summary {
			t.Errorf("Error() = %q, want Summary %q", got, e.Summary)
		}
	}
}

// R-RZHF-RVHV: Write has the signature func(io.Writer, error).
func TestWriteSignature(t *testing.T) {
	f := typed[func(io.Writer, error)](diag.Write)
	var b bytes.Buffer
	f(&b, errors.New("x"))
	if b.Len() == 0 {
		t.Fatal("Write wrote nothing")
	}
}

// R-S1X8-JEZ9: an *Error (direct or wrapped) with empty Detail is written as
// "notify: " + Summary + "\n" and nothing else.
func TestWriteSummaryOnly(t *testing.T) {
	e := &diag.Error{Summary: "client_id printed nothing", Quoted: true}
	for name, err := range map[string]error{
		"direct":  e,
		"wrapped": fmt.Errorf("outer context: %w", e),
	} {
		var b bytes.Buffer
		diag.Write(&b, err)
		if want := "notify: client_id printed nothing\n"; b.String() != want {
			t.Errorf("%s: wrote %q, want %q", name, b.String(), want)
		}
	}
}

// R-S354-X6PY: an *Error with non-empty, unquoted Detail is written as
// "notify: " + Summary + "\n\n" + Detail, plus "\n" unless Detail ends in one.
func TestWriteUnquotedDetail(t *testing.T) {
	cases := []struct{ detail, want string }{
		{"see 'notify --help' for usage", "notify: bad\n\nsee 'notify --help' for usage\n"},
		{"line one\nline two\n", "notify: bad\n\nline one\nline two\n"},
		{"> not a quote\n\nx", "notify: bad\n\n> not a quote\n\nx\n"},
	}
	for _, c := range cases {
		e := &diag.Error{Summary: "bad", Detail: c.detail}
		for name, err := range map[string]error{"direct": e, "wrapped": fmt.Errorf("w: %w", e)} {
			var b bytes.Buffer
			diag.Write(&b, err)
			if b.String() != c.want {
				t.Errorf("%s detail %q: wrote %q, want %q", name, c.detail, b.String(), c.want)
			}
		}
	}
}

// R-S4D1-AYGN: an *Error with non-empty, quoted Detail is written as
// "notify: " + Summary + "\n\n" and then each line of Detail (split at "\n"
// after removing one trailing "\n") prefixed "> " and ended with "\n"; empty
// lines become "> \n".
func TestWriteQuotedDetail(t *testing.T) {
	cases := []struct{ detail, want string }{
		{"oops", "notify: k failed: exit status 1\n\n> oops\n"},
		{"oops\n", "notify: k failed: exit status 1\n\n> oops\n"},
		{"a\nb", "notify: k failed: exit status 1\n\n> a\n> b\n"},
		{"a\n\nb\n", "notify: k failed: exit status 1\n\n> a\n> \n> b\n"},
		{"a\n\n", "notify: k failed: exit status 1\n\n> a\n> \n"},
		{"\n", "notify: k failed: exit status 1\n\n> \n"},
	}
	for _, c := range cases {
		e := &diag.Error{Summary: "k failed: exit status 1", Detail: c.detail, Quoted: true}
		for name, err := range map[string]error{"direct": e, "wrapped": fmt.Errorf("w: %w", e)} {
			var b bytes.Buffer
			diag.Write(&b, err)
			if b.String() != c.want {
				t.Errorf("%s detail %q: wrote %q, want %q", name, c.detail, b.String(), c.want)
			}
		}
	}
}

// R-S5KX-OQ7C: an error that wraps no *Error is written as "notify: " +
// err.Error() + "\n".
func TestWritePlainError(t *testing.T) {
	for _, err := range []error{
		errors.New("connection refused"),
		fmt.Errorf("dial: %w", errors.New("timeout")),
	} {
		var b bytes.Buffer
		diag.Write(&b, err)
		if want := "notify: " + err.Error() + "\n"; b.String() != want {
			t.Errorf("wrote %q, want %q", b.String(), want)
		}
	}
}

// R-S6SU-2HY1: MaxQuoteBytes is 65536 and Head, ready as a zero value, has
// Write(p []byte) (int, error) and String() string.
func TestHeadAPI(t *testing.T) {
	const want = 65536
	if diag.MaxQuoteBytes != want {
		t.Fatalf("MaxQuoteBytes = %d, want %d", diag.MaxQuoteBytes, want)
	}
	var h diag.Head
	var w io.Writer = &h
	var s fmt.Stringer = &h
	write := typed[func([]byte) (int, error)](h.Write)
	str := typed[func() string](h.String)
	if _, err := w.Write([]byte("ab")); err != nil {
		t.Fatalf("zero Head Write: %v", err)
	}
	if _, err := write([]byte("c")); err != nil {
		t.Fatalf("zero Head Write: %v", err)
	}
	if s.String() != "abc" || str() != "abc" {
		t.Fatalf("zero Head String = %q, want %q", s.String(), "abc")
	}
}

// R-S80Q-G9OQ: Head.Write always returns len(p) and nil; String returns the
// first MaxQuoteBytes bytes written (or all, when fewer); bytes past the
// limit are not retained.
func TestHeadKeepsFirstBytes(t *testing.T) {
	var small diag.Head
	for _, p := range [][]byte{[]byte("hello "), nil, []byte("world")} {
		if n, err := small.Write(p); n != len(p) || err != nil {
			t.Fatalf("Write(%q) = %d, %v; want %d, nil", p, n, err, len(p))
		}
	}
	if small.String() != "hello world" {
		t.Fatalf("String = %q, want %q", small.String(), "hello world")
	}

	var full bytes.Buffer
	var h diag.Head
	chunk := make([]byte, 1000)
	for i := 0; full.Len() < 3*diag.MaxQuoteBytes; i++ {
		for j := range chunk {
			chunk[j] = byte('a' + (i+j)%26)
		}
		full.Write(chunk)
		if n, err := h.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("Write = %d, %v; want %d, nil", n, err, len(chunk))
		}
	}
	if got, want := h.String(), full.String()[:diag.MaxQuoteBytes]; got != want {
		t.Fatalf("String has %d bytes, want the first %d written", len(got), len(want))
	}

	// Bytes past the limit are not retained: after 64 MiB have been
	// written, the Head holds no more live memory than MaxQuoteBytes (plus
	// allocator rounding), and once full, a further write allocates nothing.
	const total = 64 << 20
	const slack = 16 << 10
	chunk = bytes.Repeat([]byte("x"), 1000)
	m := new(diag.Head)
	before := liveHeap()
	for written := 0; written < total; written += len(chunk) {
		if n, err := m.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	after := liveHeap()
	if got := len(m.String()); got != diag.MaxQuoteBytes {
		t.Fatalf("String has %d bytes, want %d", got, diag.MaxQuoteBytes)
	}
	if delta := after - min(before, after); delta > diag.MaxQuoteBytes+slack {
		t.Fatalf("after %d bytes written the Head holds %d live bytes; want at most %d", total, delta, diag.MaxQuoteBytes+slack)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		if _, err := m.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Fatalf("a write to a full Head allocated %v times; want 0", allocs)
	}
	runtime.KeepAlive(m)
}

// liveHeap collects garbage and returns the bytes of live heap objects.
func liveHeap() uint64 {
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}
