package body_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"unicode"
	"unicode/utf8"

	"github.com/mgreenly/notify/internal/body"
	"github.com/mgreenly/notify/internal/diag"
)

func typed[T any](v T) T { return v }

// segReader hands out one segment per Read, then io.EOF, and counts reads.
type segReader struct {
	segs  [][]byte
	calls int
	eof   int // reads that returned io.EOF
}

func (s *segReader) Read(p []byte) (int, error) {
	s.calls++
	if len(s.segs) == 0 {
		s.eof++
		return 0, io.EOF
	}
	n := copy(p, s.segs[0])
	s.segs[0] = s.segs[0][n:]
	if len(s.segs[0]) == 0 {
		s.segs = s.segs[1:]
	}
	return n, nil
}

func segs(parts ...string) *segReader {
	r := &segReader{}
	for _, p := range parts {
		r.segs = append(r.segs, []byte(p))
	}
	return r
}

// R-TUJW-T9A2
func TestAPI(t *testing.T) {
	if body.PeekBytes != 65536 {
		t.Fatalf("PeekBytes = %d, want 65536", body.PeekBytes)
	}
	e := typed[*diag.Error](body.ErrEmpty)
	if e.Summary != "the message body on stdin is empty" {
		t.Fatalf("ErrEmpty.Summary = %q", e.Summary)
	}
	if e.Detail != "" {
		t.Fatalf("ErrEmpty.Detail = %q, want empty", e.Detail)
	}
	check := typed[func(io.Reader) (io.Reader, error)](body.Check)
	if _, err := check(strings.NewReader("x")); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

// R-TVRT-710R
func TestWhitespaceIsUnicodeSpaceReadAsUTF8(t *testing.T) {
	cases := []struct {
		name  string
		parts []string
		empty bool
	}{
		{"ascii spaces", []string{" \t\n\v\f\r"}, true},
		{"NEL as UTF-8", []string{"\u0085"}, true},
		{"NBSP whole", []string{" "}, true},
		{"NBSP split", []string{"\xc2", "\xa0"}, true},
		{"ideographic space split 1+2", []string{"\xe3", "\x80\x80"}, true},
		{"ideographic space split 2+1", []string{" \xe3\x80", "\x80 "}, true},
		{"ideographic space byte by byte", []string{"\xe3", "\x80", "\x80"}, true},
		{"line separator", []string{"  "}, true},
		{"lone NEL byte is invalid", []string{"\x85"}, false},
		{"invalid byte", []string{"  \xff  "}, false},
		{"truncated rune at end", []string{" \xe3\x80"}, false},
		{"truncated rune split at end", []string{"\xe3", "\x80"}, false},
		{"overlong encoding of space", []string{"\xc0\xa0"}, false},
		{"letter", []string{"  a"}, false},
		{"zero width space is not space", []string{"\u200b"}, false},
		{"CJK split", []string{"\xe4", "\xb8", "\x80"}, false},
	}
	for _, c := range cases {
		r, err := body.Check(segs(c.parts...))
		if c.empty {
			if !errors.Is(err, body.ErrEmpty) || r != nil {
				t.Errorf("%s: Check = %v, %v; want nil, ErrEmpty", c.name, r, err)
			}
		} else if err != nil || r == nil {
			t.Errorf("%s: Check = %v, %v; want a reader", c.name, r, err)
		}
	}
	// Past the look-ahead the same rules decide at the end of the stream.
	pad := strings.Repeat(" ", body.PeekBytes+1)
	for _, c := range cases {
		parts := append([]string{pad}, c.parts...)
		r, err := body.Check(segs(parts...))
		if err != nil {
			t.Fatalf("%s after padding: Check: %v", c.name, err)
		}
		_, err = io.ReadAll(r)
		if c.empty != errors.Is(err, body.ErrEmpty) {
			t.Errorf("%s after padding: read error %v, empty %v", c.name, err, c.empty)
		}
	}
	// Every combination of awkward pieces split at every position; pairs of
	// pieces also at every pair of positions and past the look-ahead.
	var pairs, triples []string
	for _, a := range splitPieces {
		pairs = append(pairs, a)
		for _, b := range splitPieces {
			pairs = append(pairs, a+b)
			for _, c := range splitPieces {
				triples = append(triples, a+b+c)
			}
		}
	}
	empty := func(name string, want bool, err error) {
		t.Helper()
		if want != errors.Is(err, body.ErrEmpty) || (err != nil && !want) {
			t.Fatalf("%s: error %v, want empty %v", name, err, want)
		}
	}
	for _, in := range triples {
		for i := 0; i <= len(in); i++ {
			_, err := body.Check(segs(in[:i], in[i:]))
			empty(fmt.Sprintf("%q split at %d", in, i), allSpace(in), err)
		}
	}
	for _, in := range pairs {
		want := allSpace(in)
		for i := 0; i <= len(in); i++ {
			for j := i; j <= len(in); j++ {
				_, err := body.Check(segs(in[:i], in[i:j], in[j:]))
				empty(fmt.Sprintf("%q split at %d,%d", in, i, j), want, err)
			}
			r, err := body.Check(segs(pad, in[:i], in[i:]))
			if err != nil {
				t.Fatalf("%q split at %d after padding: Check: %v", in, i, err)
			}
			_, err = io.ReadAll(r)
			empty(fmt.Sprintf("%q split at %d after padding", in, i), want, err)
		}
	}
}

var splitPieces = []string{
	" ", "A", "\xff", "\xc2", "\xa0", "\xc2\xa0", "\xe3", "\xe3\x80", "\u3000",
	"\xf0\x9f\x98", "\U0001F600", "\u0085", "\x85", "\xc0\xa0",
}

// allSpace is the reference: every rune decodes validly and is a space.
func allSpace(s string) bool {
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if (r == utf8.RuneError && size == 1) || !unicode.IsSpace(r) {
			return false
		}
		s = s[size:]
	}
	return true
}

// R-TWZP-KSRG
func TestCheckStopsReading(t *testing.T) {
	// A rune that is not whitespace ends the reading at the read that
	// completes it.
	for _, c := range []struct {
		parts []string
		reads int
	}{
		{[]string{"  ", " x", "more", "more"}, 2},
		{[]string{"x", "more"}, 1},
		{[]string{" ", "\xe4", "\xb8", "\x80", "more"}, 4},
		{[]string{" ", "\xff", "more"}, 2},
	} {
		src := segs(c.parts...)
		if _, err := body.Check(src); err != nil {
			t.Fatalf("%q: Check: %v", c.parts, err)
		}
		if src.calls != c.reads {
			t.Errorf("%q: Check made %d reads, want %d", c.parts, src.calls, c.reads)
		}
	}
	// io.EOF ends the reading; nothing is read after it.
	for _, parts := range [][]string{{}, {"  ", "\n"}, {" ", "\xe3\x80"}} {
		src := segs(parts...)
		_, _ = body.Check(src)
		if src.eof != 1 || src.calls != len(parts)+1 {
			t.Errorf("%q: %d reads, %d at EOF; want %d and 1", parts, src.calls, src.eof, len(parts)+1)
		}
	}
	// More than PeekBytes bytes of whitespace end the reading at the read
	// that passes the limit.
	for _, chunk := range []int{1, 1000, 4096, 65536, 65537} {
		src := &countReader{chunk: chunk}
		if _, err := body.Check(src); err != nil {
			t.Fatalf("chunk %d: Check: %v", chunk, err)
		}
		if src.total <= body.PeekBytes || src.total-src.last > body.PeekBytes {
			t.Errorf("chunk %d: read %d bytes, the last read %d; want to stop at the read passing %d",
				chunk, src.total, src.last, body.PeekBytes)
		}
	}
}

// countReader yields endless spaces, at most chunk per read.
type countReader struct {
	chunk, total, last int
}

func (c *countReader) Read(p []byte) (int, error) {
	n := min(len(p), c.chunk)
	for i := range n {
		p[i] = ' '
	}
	c.total += n
	c.last = n
	return n, nil
}

// R-TY7L-YKI5
func TestCheckEmpty(t *testing.T) {
	ws := []string{
		"",
		" ",
		"\n",
		" \t\r\n 　",
		strings.Repeat(" ", body.PeekBytes),
		strings.Repeat("　", body.PeekBytes/3),
	}
	for _, in := range ws {
		for name, src := range map[string]io.Reader{
			"whole":    strings.NewReader(in),
			"one byte": iotest.OneByteReader(strings.NewReader(in)),
			"data+EOF": iotest.DataErrReader(strings.NewReader(in)),
		} {
			r, err := body.Check(src)
			if r != nil || !errors.Is(err, body.ErrEmpty) {
				t.Errorf("%d bytes, %s: Check = %v, %v; want nil, ErrEmpty", len(in), name, r, err)
			}
		}
	}
	// A read that passes PeekBytes and reports io.EOF with it ends Check.
	in := strings.Repeat(" ", body.PeekBytes+10)
	r, err := body.Check(iotest.DataErrReader(strings.NewReader(in)))
	if r != nil || !errors.Is(err, body.ErrEmpty) {
		t.Errorf("EOF with the passing read: Check = %v, %v; want nil, ErrEmpty", r, err)
	}
}

// R-TZFI-CC8U
func TestReaderReplaysEverything(t *testing.T) {
	big := strings.Repeat("　 \n", body.PeekBytes)
	inputs := []string{
		"x",
		"  hello\n",
		"\xff",
		" \xe3\x80",
		strings.Repeat(" ", body.PeekBytes-1) + "x" + strings.Repeat("y", 100000),
		strings.Repeat(" ", body.PeekBytes) + "x",
		strings.Repeat(" ", body.PeekBytes+1) + "x",
		big + "z" + big,
		big + "\xe3\x80",
		"a" + strings.Repeat("b", 3*body.PeekBytes),
	}
	for i, in := range inputs {
		for name, mk := range map[string]func() io.Reader{
			"whole":    func() io.Reader { return strings.NewReader(in) },
			"one byte": func() io.Reader { return iotest.OneByteReader(strings.NewReader(in)) },
			"half":     func() io.Reader { return iotest.HalfReader(strings.NewReader(in)) },
			"data+EOF": func() io.Reader { return iotest.DataErrReader(strings.NewReader(in)) },
		} {
			r, err := body.Check(mk())
			if err != nil {
				t.Fatalf("input %d, %s: Check: %v", i, name, err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("input %d, %s: read: %v", i, name, err)
			}
			if !bytes.Equal(got, []byte(in)) {
				t.Errorf("input %d, %s: read %d bytes, want the %d of the input", i, name, len(got), len(in))
			}
			if n, err := r.Read(make([]byte, 8)); n != 0 || !errors.Is(err, io.EOF) {
				t.Errorf("input %d, %s: read after the end = %d, %v; want 0, io.EOF", i, name, n, err)
			}
		}
	}
	if err := iotest.TestReader(mustCheck(t, "  some body text\n"), []byte("  some body text\n")); err != nil {
		t.Errorf("TestReader: %v", err)
	}
}

func mustCheck(t *testing.T, in string) io.Reader {
	t.Helper()
	r, err := body.Check(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// R-U0NE-Q3ZJ
func TestLongWhitespaceEndsInErrEmpty(t *testing.T) {
	inputs := []string{
		strings.Repeat(" ", body.PeekBytes+1),
		strings.Repeat("\n", 5*body.PeekBytes),
		strings.Repeat(" ", body.PeekBytes) + strings.Repeat("　 ", 1000),
	}
	for i, in := range inputs {
		for name, src := range map[string]io.Reader{
			"whole":    strings.NewReader(in),
			"one byte": iotest.OneByteReader(strings.NewReader(in)),
			"data+EOF": iotest.DataErrReader(strings.NewReader(strings.Repeat(" ", body.PeekBytes+1) + in)),
		} {
			r, err := body.Check(src)
			if err != nil || r == nil {
				t.Fatalf("input %d, %s: Check = %v, %v; want a reader", i, name, r, err)
			}
			_, err = io.ReadAll(r)
			if !errors.Is(err, body.ErrEmpty) {
				t.Errorf("input %d, %s: read ended with %v, want ErrEmpty", i, name, err)
			}
		}
	}
}

var errBoom = errors.New("boom")

// R-U1VB-3VQ8
func TestReadErrorsAreWrapped(t *testing.T) {
	// During Check.
	for _, src := range []io.Reader{
		iotest.ErrReader(errBoom),
		io.MultiReader(strings.NewReader("   "), iotest.ErrReader(errBoom)),
		io.MultiReader(strings.NewReader(strings.Repeat(" ", body.PeekBytes)), iotest.ErrReader(errBoom)),
	} {
		if _, err := body.Check(src); !errors.Is(err, errBoom) {
			t.Errorf("Check error = %v, want one wrapping errBoom", err)
		}
	}
	// After Check, through the reader it returned.
	for _, prefix := range []string{"x", "  hi", strings.Repeat(" ", body.PeekBytes+1)} {
		r, err := body.Check(io.MultiReader(strings.NewReader(prefix), iotest.ErrReader(errBoom)))
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if _, err := io.ReadAll(r); !errors.Is(err, errBoom) {
			t.Errorf("prefix of %d bytes: read error = %v, want one wrapping errBoom", len(prefix), err)
		}
	}
}

// genReader yields size bytes: first then fill, without allocating.
type genReader struct {
	first     byte
	fill      byte
	pos, size int
}

func (g *genReader) Read(p []byte) (int, error) {
	if g.pos >= g.size {
		return 0, io.EOF
	}
	n := min(len(p), g.size-g.pos)
	for i := range n {
		p[i] = g.fill
	}
	if g.pos == 0 && n > 0 {
		p[0] = g.first
	}
	g.pos += n
	return n, nil
}

// R-U4B3-VF7M
func TestMemoryStaysFixed(t *testing.T) {
	const size = 64 << 20
	for _, c := range []struct {
		name        string
		first, fill byte
	}{
		{"starts with text", 'x', 'y'},
		{"all whitespace", ' ', ' '},
		{"whitespace then text", ' ', ' '},
	} {
		src := &genReader{first: c.first, fill: c.fill, size: size}
		buf := make([]byte, 32<<10)
		var total int
		var ms runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&ms)
		before := ms.TotalAlloc
		var tail io.Reader = src
		if c.name == "whitespace then text" {
			tail = io.MultiReader(src, strings.NewReader("z"))
		}
		r, err := body.Check(tail)
		if err != nil {
			t.Fatalf("%s: Check: %v", c.name, err)
		}
		for {
			n, err := r.Read(buf)
			total += n
			if err != nil {
				break
			}
		}
		runtime.ReadMemStats(&ms)
		if alloc := ms.TotalAlloc - before; alloc >= 1<<20 {
			t.Errorf("%s: allocated %d bytes, want under 1 MiB", c.name, alloc)
		}
		if total < size {
			t.Errorf("%s: read %d bytes, want %d", c.name, total, size)
		}
	}
}
