package message_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"mime"
	"net/mail"
	"net/textproto"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mgreenly/notify/internal/message"
)

func typed[T any](v T) T { return v }

var when = time.Date(2026, 12, 11, 9, 30, 15, 123456789, time.FixedZone("EST", -5*3600))

func baseHeader() message.Header {
	return message.Header{
		From:     "agent@example.com",
		FromName: "Agent",
		To:       "owner@example.org",
		Subject:  "Build finished",
		Date:     when,
	}
}

func write(t *testing.T, h message.Header, body io.Reader) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := message.Write(&b, h, body); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return b.Bytes()
}

func parse(t *testing.T, raw []byte) *mail.Message {
	t.Helper()
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ReadMessage: %v\n%q", err, raw)
	}
	return m
}

// split returns the header section, without its blank line, and the body.
func split(t *testing.T, raw []byte) (head, body []byte) {
	t.Helper()
	i := bytes.Index(raw, []byte("\r\n\r\n"))
	if i < 0 {
		t.Fatalf("no blank line after the header in %q", raw)
	}
	return raw[:i+2], raw[i+4:]
}

// splitmix is a seeded, deterministic generator (SplitMix64).
type splitmix struct{ state uint64 }

func (s *splitmix) next() uint64 {
	s.state += 0x9e3779b97f4a7c15
	z := s.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// IntN returns a number in [0, n).
func (s *splitmix) IntN(n int) int {
	return int(s.next()>>33) % n
}

// gen makes deterministic awkward strings.
type gen struct{ r *splitmix }

func newGen(seed uint64) *gen { return &gen{&splitmix{state: seed}} }

var pieces = []string{
	" ", "  ", "\t", "a", "Z", "0", "=", "?", "_", "\"", "\\", "<", ">", "(", ")", ",", ";", ":", "@", ".",
	"=?", "?=", "=?UTF-8?B?", "=?utf-8?q?", "=?UTF-8?B?SGk=?=", "=?iso-8859-1?q?caf=E9?=", "=?x?Q?_?=",
	"é", "ü", "日本語", " ", "　", "😀", "\x00", "\x01", "\x7f", "\xff", "\xe3\x80", "\xc0\xa0",
	"Subject: x", "word", "averyveryverylongwordwithoutanyspacesatallinsideit",
}

// string returns up to n pieces, never \r or \n.
func (g *gen) string(n int) string {
	var b strings.Builder
	for range g.r.IntN(n + 1) {
		b.WriteString(pieces[g.r.IntN(len(pieces))])
	}
	return b.String()
}

func (g *gen) long() string {
	switch g.r.IntN(4) {
	case 0:
		return strings.Repeat("x", 900+g.r.IntN(2000))
	case 1:
		return strings.Repeat("日", 300+g.r.IntN(1000))
	case 2:
		return " " + strings.Repeat("=?a?b?c?=", 100+g.r.IntN(200)) + " "
	default:
		return g.string(400)
	}
}

var tricky = []string{
	"",
	" ",
	"plain subject",
	" leading space",
	"trailing space ",
	"  both  ",
	"runs   of    spaces",
	"tab\there",
	"=?UTF-8?B?SGVsbG8=?=",
	"=?UTF-8?Q?Hello?= =?UTF-8?Q?World?=",
	"looks =?like?= an encoded word",
	"=?",
	"?=",
	"café ☕ 日本語 😀",
	" nbsp　ideographic",
	"invalid \xff bytes \xc0",
	"control \x00\x01\x1b\x7f",
	"quotes \" and \\ backslash",
	"<angle@brackets> (comment) , ; :",
	strings.Repeat("a", 997),
	strings.Repeat("a", 998),
	strings.Repeat("a", 5000),
	strings.Repeat("é", 3000),
	strings.Repeat(" ", 200),
	strings.Repeat("x ", 1000),
	strings.Repeat("=?UTF-8?B?QQ==?=", 300),
}

var addresses = []string{
	"a@b.c",
	"agent@example.com",
	"first.last+tag@sub.example.co.uk",
	strings.Repeat("l", 64) + "@" + strings.Repeat("d", 185) + ".com",
}

// R-U5J0-96YB
func TestAPI(t *testing.T) {
	h := message.Header{
		From:     typed[string]("a@b.c"),
		FromName: typed[string]("n"),
		To:       typed[string]("c@d.e"),
		Subject:  typed[string]("s"),
		Date:     typed[time.Time](when),
	}
	if message.LineLength != 76 {
		t.Fatalf("LineLength = %d, want 76", message.LineLength)
	}
	w := typed[func(io.Writer, message.Header, io.Reader) error](message.Write)
	if err := w(io.Discard, h, strings.NewReader("x")); err != nil {
		t.Fatalf("Write: %v", err)
	}
}

func checkLines(t *testing.T, raw []byte, bounded bool) {
	t.Helper()
	if len(raw) < 2 || !bytes.HasSuffix(raw, []byte("\r\n")) {
		t.Fatalf("message does not end with CRLF: %q", raw)
	}
	lines := bytes.Split(raw[:len(raw)-2], []byte("\r\n"))
	for i, l := range lines {
		if bytes.ContainsAny(l, "\r\n") {
			t.Fatalf("line %d holds a bare CR or LF: %q", i, l)
		}
		if bounded && len(l) > 998 {
			t.Fatalf("line %d is %d bytes long", i, len(l))
		}
	}
}

// R-U6QW-MYP0
func TestMessageShape(t *testing.T) {
	var hs []message.Header
	for _, s := range tricky {
		h := baseHeader()
		h.Subject, h.FromName = s, s
		hs = append(hs, h)
	}
	g := newGen(1)
	for range 500 {
		h := baseHeader()
		h.Subject, h.FromName = g.long(), g.string(60)
		h.From = addresses[g.r.IntN(len(addresses))]
		h.To = addresses[g.r.IntN(len(addresses))]
		hs = append(hs, h)
	}
	// Line breaks anywhere in the input still give well-formed lines.
	for _, s := range []string{"a\r\nb", "\n", "\r", "x\r\n\r\nInjected: yes", "end\r\n"} {
		h := baseHeader()
		h.Subject, h.FromName, h.From, h.To = s, s, "a@b.c"+s, s+"d@e.f"
		hs = append(hs, h)
	}
	bodies := []string{"", "x", "line\nwith\r\nbreaks\r", strings.Repeat("\xff\x00", 1000)}
	for i, h := range hs {
		raw := write(t, h, strings.NewReader(bodies[i%len(bodies)]))
		parse(t, raw)
		checkLines(t, raw, len(h.From) <= 254 && len(h.To) <= 254)
	}
	// Over-long addresses: still parsed, still CRLF lines.
	h := baseHeader()
	h.From, h.To = strings.Repeat("f", 2000)+"@x.y", strings.Repeat("t", 2000)+"@x.y"
	raw := write(t, h, strings.NewReader("x"))
	parse(t, raw)
	checkLines(t, raw, false)
}

// R-U7YT-0QFP
func TestExactlySevenASCIIFields(t *testing.T) {
	want := []string{"From", "To", "Subject", "Date", "MIME-Version", "Content-Type", "Content-Transfer-Encoding"}
	var hs []message.Header
	for _, s := range tricky {
		h := baseHeader()
		h.Subject, h.FromName = s, s
		hs = append(hs, h)
	}
	g := newGen(2)
	for range 300 {
		h := baseHeader()
		h.Subject, h.FromName = g.long(), g.long()
		h.From, h.To = g.string(5)+"@x.y", "\xff"+g.string(5)+"é@x.y"
		hs = append(hs, h)
	}
	h := baseHeader()
	h.FromName = ""
	hs = append(hs, h)
	for _, h := range hs {
		raw := write(t, h, strings.NewReader("body"))
		head, _ := split(t, raw)
		for i, c := range head {
			if c >= 0x80 {
				t.Fatalf("byte %d of the header section is not ASCII: %q", i, head)
			}
		}
		m := parse(t, raw)
		if len(m.Header) != len(want) {
			t.Fatalf("header has %d fields, want %d: %q", len(m.Header), len(want), head)
		}
		for _, k := range want {
			if n := len(m.Header[textproto.CanonicalMIMEHeaderKey(k)]); n != 1 {
				t.Fatalf("field %s appears %d times: %q", k, n, head)
			}
		}
	}
}

// R-U96P-EI6E
func TestMIMEFields(t *testing.T) {
	m := parse(t, write(t, baseHeader(), strings.NewReader("x")))
	for k, v := range map[string]string{
		"MIME-Version":              "1.0",
		"Content-Type":              "text/plain; charset=UTF-8",
		"Content-Transfer-Encoding": "base64",
	} {
		if got := m.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func names() []string {
	out := append([]string{}, tricky...)
	out = append(out, "a\r\nb", "\n", "Ann O'Neil", "Dr. Who", "Smith, John")
	g := newGen(3)
	for range 1000 {
		out = append(out, g.string(30))
	}
	for range 50 {
		out = append(out, g.long())
	}
	return out
}

// atext is every character RFC 5322 allows in an atom.
const atext = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!#$%&'*+-/=?^_`{|}~"

// bareAddresses are ASCII addresses of at most 254 bytes in the forms a bare
// address takes: dot-atoms with every atext character, domain literals, and
// the 254-byte bound.
var bareAddresses = []string{
	"a@b.c",
	"a@b",
	"agent@example.com",
	"first.last+tag@sub.example.co.uk",
	"a.b.c.d@e.f.g.h",
	"!#$%&'*+-/=?^_`{|}~@example.com",
	"user@x-y.example",
	"o'neil@example.ie",
	"x@[127.0.0.1]",
	"1234567890@123.456",
	strings.Repeat("l", 64) + "@" + strings.Repeat("d", 185) + ".com",
	strings.Repeat("a", 252) + "@b",
	"a@" + strings.Repeat("b.", 125) + "c",
	strings.Repeat("{|}~", 40) + "@" + strings.Repeat("=", 89),
}

// genBare makes n bare addresses from random atoms of atext.
func genBare(n int) []string {
	r := &splitmix{state: 7}
	atom := func() string {
		var b strings.Builder
		for range 1 + r.IntN(8) {
			b.WriteByte(atext[r.IntN(len(atext))])
		}
		return b.String()
	}
	dotAtom := func() string {
		parts := make([]string, 1+r.IntN(4))
		for i := range parts {
			parts[i] = atom()
		}
		return strings.Join(parts, ".")
	}
	out := make([]string, n)
	for i := range out {
		out[i] = dotAtom() + "@" + dotAtom()
	}
	return out
}

// checkBare fails unless every one of addrs is a bare address: ASCII, at
// most 254 bytes, and given back unchanged with no name by ParseAddress.
func checkBare(t *testing.T, addrs []string) {
	t.Helper()
	for _, s := range addrs {
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				t.Fatalf("fixture %q is not ASCII", s)
			}
		}
		if len(s) > 254 {
			t.Fatalf("fixture %q is %d bytes", s, len(s))
		}
		a, err := mail.ParseAddress(s)
		if err != nil || a.Address != s || a.Name != "" {
			t.Fatalf("fixture %q is not a bare address: %v, %+v", s, err, a)
		}
	}
}

// R-W24P-S58H
func TestFromRoundTrips(t *testing.T) {
	checkBare(t, bareAddresses)
	gen := genBare(300)
	checkBare(t, gen)
	if n := len(strings.Repeat("l", 64) + "@" + strings.Repeat("d", 185) + ".com"); n != 254 {
		t.Fatalf("bound fixture is %d bytes", n)
	}
	check := func(from, name string) {
		t.Helper()
		h := baseHeader()
		h.From, h.FromName = from, name
		m := parse(t, write(t, h, strings.NewReader("x")))
		a, err := mail.ParseAddress(m.Header.Get("From"))
		if err != nil {
			t.Fatalf("name %q, from %q: ParseAddress(%q): %v", name, from, m.Header.Get("From"), err)
		}
		if a.Address != from || a.Name != name {
			t.Fatalf("name %q, from %q: parsed name %q, address %q", name, from, a.Name, a.Address)
		}
	}
	all := names()
	for _, from := range bareAddresses {
		for _, name := range all {
			check(from, name)
		}
	}
	for i, from := range gen {
		check(from, "")
		check(from, all[i%len(all)])
	}
}

// R-W3CM-5WZ6
func TestToRoundTrips(t *testing.T) {
	gen := genBare(1000)
	checkBare(t, bareAddresses)
	checkBare(t, gen)
	for _, to := range append(append([]string{}, bareAddresses...), gen...) {
		h := baseHeader()
		h.To = to
		m := parse(t, write(t, h, strings.NewReader("x")))
		a, err := mail.ParseAddress(m.Header.Get("To"))
		if err != nil {
			t.Fatalf("ParseAddress(%q): %v", m.Header.Get("To"), err)
		}
		if a.Address != to || a.Name != "" {
			t.Errorf("to %q: parsed name %q, address %q", to, a.Name, a.Address)
		}
	}
}

// R-UCUE-JTEH
func TestSubjectRoundTrips(t *testing.T) {
	subjects := append([]string{}, tricky...)
	g := newGen(4)
	for range 2000 {
		subjects = append(subjects, g.string(40))
	}
	for range 200 {
		subjects = append(subjects, g.long())
	}
	var dec mime.WordDecoder
	for _, s := range subjects {
		h := baseHeader()
		h.Subject = s
		m := parse(t, write(t, h, strings.NewReader("x")))
		got, err := dec.DecodeHeader(m.Header.Get("Subject"))
		if err != nil {
			t.Fatalf("subject %q: DecodeHeader: %v", s, err)
		}
		if got != s {
			t.Fatalf("subject %q came back as %q", s, got)
		}
	}
}

// R-W4KI-JOPV
func TestDate(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		ny = time.FixedZone("EST", -5*3600)
	}
	first := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	zones := []*time.Location{
		time.UTC,
		time.FixedZone("", -12*3600),
		time.FixedZone("", 14*3600),
		time.FixedZone("", 5*3600+30*60),
		time.FixedZone("", -(3*3600 + 25*60 + 17)),
		time.FixedZone("", 30*3600),
		time.FixedZone("", -30*3600),
		ny,
	}
	dates := []time.Time{
		first,
		first.Add(999999999),
		time.Date(0, 2, 29, 12, 0, 0, 0, time.UTC),
		time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(99, 7, 4, 1, 2, 3, 4, time.UTC),
		time.Date(999, 12, 31, 23, 59, 59, 500, time.UTC),
		time.Date(1000, 1, 1, 0, 0, 0, 0, time.UTC),
		last,
		last.Truncate(time.Second),
	}
	r := &splitmix{state: 11}
	for range 2000 {
		dates = append(dates, time.Date(r.IntN(10000), time.Month(1+r.IntN(12)), 1+r.IntN(28),
			r.IntN(24), r.IntN(60), r.IntN(60), r.IntN(1e9), time.UTC))
	}
	var cases []time.Time
	for _, d := range dates {
		for _, z := range zones {
			cases = append(cases, d.In(z))
		}
	}
	cases = append(cases, []time.Time{
		when,
		time.Date(2026, 1, 2, 3, 4, 5, 999999999, time.UTC),
		time.Date(1999, 12, 31, 23, 59, 59, 0, time.FixedZone("", 5*3600+45*60)),
		time.Date(2030, 6, 1, 0, 0, 0, 1, time.FixedZone("odd", -(3*3600+25*60+17))),
		time.Date(1850, 6, 1, 12, 0, 0, 0, ny),
		time.Date(2026, 3, 8, 7, 30, 0, 0, ny),
		time.Unix(0, 0),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", 100*3600)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", 24*3600)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", 30*3600+30*60)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", -25*3600)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", -100*3600)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", 23*3600+59*60)),
		time.Date(2026, 5, 5, 5, 5, 5, 0, time.FixedZone("", -(23*3600+59*60))),
	}...)
	for _, d := range cases {
		if y := d.UTC().Year(); y < 0 || y > 9999 {
			t.Fatalf("fixture %v is outside the years 0 through 9999", d)
		}
		want := time.Unix(d.Unix(), 0)
		h := baseHeader()
		h.Date = d
		m := parse(t, write(t, h, strings.NewReader("x")))
		got, err := mail.ParseDate(m.Header.Get("Date"))
		if err != nil {
			t.Fatalf("%v: ParseDate(%q): %v", d, m.Header.Get("Date"), err)
		}
		if !got.Equal(want) {
			t.Fatalf("%v: Date %q parses as %v, want %v", d, m.Header.Get("Date"), got, want)
		}
	}
}

// R-UFA7-BCVV
func TestBodyIsBase64Lines(t *testing.T) {
	g := newGen(5)
	sizes := []int{0, 1, 2, 3, 56, 57, 58, 113, 114, 115, 3647, 3648, 3649, 100000}
	for _, size := range sizes {
		in := make([]byte, size+8)
		for i := 0; i < size; i += 8 {
			binary.LittleEndian.PutUint64(in[i:], g.r.next())
		}
		in = in[:size]
		for name, src := range map[string]io.Reader{
			"whole":    bytes.NewReader(in),
			"one byte": iotest.OneByteReader(bytes.NewReader(in)),
			"data+EOF": iotest.DataErrReader(bytes.NewReader(in)),
		} {
			_, b := split(t, write(t, baseHeader(), src))
			if size == 0 {
				if len(b) != 0 {
					t.Errorf("empty body gave %q", b)
				}
				continue
			}
			if !bytes.HasSuffix(b, []byte("\r\n")) {
				t.Fatalf("%d bytes, %s: body does not end its last line", size, name)
			}
			lines := strings.Split(string(b[:len(b)-2]), "\r\n")
			for i, l := range lines[:len(lines)-1] {
				if len(l) != message.LineLength {
					t.Fatalf("%d bytes, %s: line %d is %d characters", size, name, i, len(l))
				}
			}
			last := lines[len(lines)-1]
			if last == "" || len(last) > message.LineLength {
				t.Fatalf("%d bytes, %s: last line is %d characters", size, name, len(last))
			}
			joined := strings.Join(lines, "")
			if joined != base64.StdEncoding.EncodeToString(in) {
				t.Fatalf("%d bytes, %s: body is not the padded standard base64 of the input", size, name)
			}
		}
	}
}

var errBoom = errors.New("boom")

// failReader yields data, then fails with errBoom, and counts reads after.
type failReader struct {
	data   []byte
	after  int
	failed bool
}

func (f *failReader) Read(p []byte) (int, error) {
	if f.failed {
		f.after++
		return 0, errBoom
	}
	if len(f.data) > 0 {
		n := copy(p, f.data)
		f.data = f.data[n:]
		return n, nil
	}
	f.failed = true
	return 0, errBoom
}

// R-UGI3-P4MK
func TestBodyReadErrorStops(t *testing.T) {
	for _, size := range []int{0, 10, 57, 10000} {
		src := &failReader{data: bytes.Repeat([]byte("a"), size)}
		err := message.Write(io.Discard, baseHeader(), src)
		if !errors.Is(err, errBoom) {
			t.Errorf("%d bytes then failure: Write = %v, want one wrapping errBoom", size, err)
		}
		if src.after != 0 {
			t.Errorf("%d bytes then failure: Write read %d more times after the failure", size, src.after)
		}
	}
	// A failure in the middle of a large body.
	src := io.MultiReader(bytes.NewReader(make([]byte, 1<<20)), iotest.ErrReader(errBoom))
	var out bytes.Buffer
	if err := message.Write(bufio.NewWriter(&out), baseHeader(), src); !errors.Is(err, errBoom) {
		t.Errorf("failure after 1 MiB: Write = %v, want one wrapping errBoom", err)
	}
	// An error returned with the bytes of a read, followed by io.EOF.
	for _, size := range []int{1, 57, 3648, 100000} {
		src := &dataErrOnce{data: make([]byte, size), err: errBoom}
		if err := message.Write(io.Discard, baseHeader(), src); !errors.Is(err, errBoom) {
			t.Errorf("%d bytes with errBoom: Write = %v, want one wrapping errBoom", size, err)
		}
	}
	// io.ErrUnexpectedEOF from the body is a failure, not an end.
	for _, size := range []int{0, 10, 100000} {
		src := &dataErrOnce{data: make([]byte, size), err: io.ErrUnexpectedEOF}
		if err := message.Write(io.Discard, baseHeader(), src); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%d bytes with io.ErrUnexpectedEOF: Write = %v, want one wrapping it", size, err)
		}
	}
}

// dataErrOnce returns all its data with err in one read, then io.EOF.
type dataErrOnce struct {
	data []byte
	err  error
	done bool
}

func (d *dataErrOnce) Read(p []byte) (int, error) {
	if d.done {
		return 0, io.EOF
	}
	d.done = true
	return copy(p, d.data), d.err
}

const pattern = "\x00\x01\xfe\xffabc \r\n\u00e9"

// genReader yields size bytes of a cycling pattern without allocating.
type genReader struct{ pos, size int }

func (g *genReader) Read(p []byte) (int, error) {
	if g.pos >= g.size {
		return 0, io.EOF
	}
	n := min(len(p), g.size-g.pos)
	for i := range n {
		p[i] = pattern[(g.pos+i)%len(pattern)]
	}
	g.pos += n
	return n, nil
}

// countWriter counts bytes without keeping them.
type countWriter struct{ n int }

func (c *countWriter) Write(p []byte) (int, error) {
	c.n += len(p)
	return len(p), nil
}

// R-UHQ0-2WD9
func TestWriteMemoryStaysFixed(t *testing.T) {
	const size = 64 << 20
	src := &genReader{size: size}
	w := &countWriter{}
	h := baseHeader()
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	before := ms.TotalAlloc
	err := message.Write(w, h, src)
	runtime.ReadMemStats(&ms)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if alloc := ms.TotalAlloc - before; alloc >= 1<<20 {
		t.Errorf("allocated %d bytes, want under 1 MiB", alloc)
	}
	if w.n < size*4/3 {
		t.Errorf("wrote %d bytes, want the whole encoded body", w.n)
	}
}
