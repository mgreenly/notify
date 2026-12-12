package credential_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mgreenly/notify/internal/credential"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/proc"
)

// fake is a proc.Runner whose behavior is a function; it records each call.
type fake struct {
	calls []call
	do    func(stdin io.Reader, stdout, stderr io.Writer) error
}

type call struct {
	argv  []string
	stdin []byte
}

func (f *fake) Run(_ context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer) error {
	in, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	f.calls = append(f.calls, call{argv: slices.Clone(argv), stdin: in})
	if f.do == nil {
		return nil
	}
	return f.do(bytes.NewReader(in), stdout, stderr)
}

// prints returns a behavior that writes out to stdout, errOut to stderr and
// returns err.
func prints(out, errOut string, err error) func(io.Reader, io.Writer, io.Writer) error {
	return func(_ io.Reader, stdout, stderr io.Writer) error {
		if _, werr := io.WriteString(stdout, out); werr != nil {
			return werr
		}
		if _, werr := io.WriteString(stderr, errOut); werr != nil {
			return werr
		}
		return err
	}
}

func typed[T any](v T) T { return v }

// asDiag fails the test unless err is a *diag.Error.
func asDiag(t *testing.T, err error) *diag.Error {
	t.Helper()
	var de *diag.Error
	if !errors.As(err, &de) {
		t.Fatalf("error = %v (%T), want *diag.Error", err, err)
	}
	return de
}

// operations runs Read or Store against r with key "refresh_token".
var operations = map[string]func(r proc.Runner) error{
	"Read": func(r proc.Runner) error {
		_, err := credential.Read(context.Background(), r, "refresh_token", []string{"pass", "show", "x"})
		return err
	},
	"Store": func(r proc.Runner) error {
		return credential.Store(context.Background(), r, "refresh_token", []string{"pass", "insert", "x"}, "new-token")
	},
}

// R-TFX4-80DQ: MaxBytes is 65536; Read and Store have the declared signatures.
func TestAPI(t *testing.T) {
	const want = 65536
	if credential.MaxBytes != want {
		t.Fatalf("MaxBytes = %d, want %d", credential.MaxBytes, want)
	}
	read := typed[func(context.Context, proc.Runner, string, []string) (string, error)](credential.Read)
	store := typed[func(context.Context, proc.Runner, string, []string, string) error](credential.Store)
	f := &fake{do: prints("v\n", "", nil)}
	if got, err := read(t.Context(), f, "client_id", []string{"c"}); err != nil || got != "v" {
		t.Fatalf("Read = %q, %v", got, err)
	}
	if err := store(t.Context(), f, "refresh_token_store", []string{"c"}, "v"); err != nil {
		t.Fatalf("Store = %v", err)
	}
}

// R-TH50-LS4F: Read runs argv once with an empty stdin and returns stdout less
// one trailing "\n" or "\r\n", nothing else removed.
func TestReadValue(t *testing.T) {
	cases := []struct{ out, want string }{
		{"secret", "secret"},
		{"secret\n", "secret"},
		{"secret\r\n", "secret"},
		{"secret\n\n", "secret\n"},
		{"secret\r\n\r\n", "secret\r\n"},
		{"secret\r", "secret\r"},
		{"  sec ret\t\n", "  sec ret\t"},
		{"a\nb\n", "a\nb"},
	}
	for _, c := range cases {
		f := &fake{do: prints(c.out, "", nil)}
		argv := []string{"pass", "show", "google/client-secret"}
		got, err := credential.Read(t.Context(), f, "client_secret", argv)
		if err != nil {
			t.Fatalf("Read(stdout %q) error = %v", c.out, err)
		}
		if got != c.want {
			t.Errorf("Read(stdout %q) = %q, want %q", c.out, got, c.want)
		}
		if len(f.calls) != 1 {
			t.Fatalf("runner called %d times, want 1", len(f.calls))
		}
		if !slices.Equal(f.calls[0].argv, argv) {
			t.Errorf("argv = %q, want %q", f.calls[0].argv, argv)
		}
		if len(f.calls[0].stdin) != 0 {
			t.Errorf("stdin yielded %q, want no bytes", f.calls[0].stdin)
		}
	}
}

// R-TICW-ZJV4: exit 0 with nothing left after trimming gives
// "<key> printed nothing" with empty Detail.
func TestReadPrintedNothing(t *testing.T) {
	for _, out := range []string{"", "\n", "\r\n"} {
		_, err := credential.Read(t.Context(), &fake{do: prints(out, "warning\n", nil)}, "client_id", []string{"c"})
		de := asDiag(t, err)
		if de.Summary != "client_id printed nothing" || de.Detail != "" {
			t.Errorf("stdout %q: error = %+v, want Summary %q and empty Detail", out, *de, "client_id printed nothing")
		}
	}
}

// R-TJKT-DBLT: exit 0 with more than MaxBytes on stdout gives
// "<key> printed more than 65536 bytes" with empty Detail, retaining at most
// MaxBytes+1 bytes of that stdout; exactly MaxBytes is accepted.
func TestReadTooLarge(t *testing.T) {
	exact := strings.Repeat("a", credential.MaxBytes)
	got, err := credential.Read(t.Context(), &fake{do: prints(exact, "", nil)}, "client_id", []string{"c"})
	if err != nil || got != exact {
		t.Fatalf("Read of exactly MaxBytes: %d bytes, %v", len(got), err)
	}

	for _, n := range []int{credential.MaxBytes + 1, 4 * credential.MaxBytes} {
		_, err := credential.Read(t.Context(), &fake{do: prints(strings.Repeat("a", n), "", nil)}, "client_id", []string{"c"})
		de := asDiag(t, err)
		if want := "client_id printed more than 65536 bytes"; de.Summary != want || de.Detail != "" {
			t.Errorf("%d bytes: error = %+v, want Summary %q and empty Detail", n, *de, want)
		}
	}

	// Streaming 64 MiB leaves at most MaxBytes+1 bytes of it live.
	pr := newProbe()
	f := &fake{do: pr.stream(64<<20, 0, nil)}
	pr.start()
	_, err = credential.Read(t.Context(), f, "client_id", []string{"c"})
	if de := asDiag(t, err); de.Summary != "client_id printed more than 65536 bytes" {
		t.Errorf("Summary = %q", de.Summary)
	}
	if limit := uint64(credential.MaxBytes+1) + slack; pr.live > limit {
		t.Fatalf("with 64 MiB streamed to stdout, %d bytes were live; want at most %d", pr.live, limit)
	}
}

// R-TKSP-R3CI: Store runs argv once with exactly value on stdin, discards
// stdout, and returns nil on exit 0.
func TestStore(t *testing.T) {
	f := &fake{do: prints("stored ok\nmore output\n", "", nil)}
	argv := []string{"pass", "insert", "-m", "google/refresh"}
	if err := credential.Store(t.Context(), f, "refresh_token_store", argv, "1//tok\nen"); err != nil {
		t.Fatalf("Store = %v, want nil", err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("runner called %d times, want 1", len(f.calls))
	}
	if !slices.Equal(f.calls[0].argv, argv) {
		t.Errorf("argv = %q, want %q", f.calls[0].argv, argv)
	}
	if string(f.calls[0].stdin) != "1//tok\nen" {
		t.Errorf("stdin = %q, want %q", f.calls[0].stdin, "1//tok\nen")
	}

	// Stdout is discarded: every write is accepted and none of it stays live.
	pr := newProbe()
	big := &fake{do: pr.stream(64<<20, 0, nil)}
	pr.start()
	if err := credential.Store(t.Context(), big, "refresh_token_store", argv, "tok"); err != nil {
		t.Fatalf("Store with 64 MiB of stdout = %v, want nil", err)
	}
	if pr.live > slack {
		t.Fatalf("with 64 MiB streamed to stdout, %d bytes were live; want at most %d", pr.live, slack)
	}
}

// R-TM0M-4V37: a *proc.NotFoundError gives "<key> could not start: <err>"
// with empty Detail, from Read and Store.
func TestNotFound(t *testing.T) {
	nf := &proc.NotFoundError{Program: "pass"}
	for name, op := range operations {
		de := asDiag(t, op(&fake{do: prints("", "noise\n", nf)}))
		if want := "refresh_token could not start: " + nf.Error(); de.Summary != want || de.Detail != "" {
			t.Errorf("%s: error = %+v, want Summary %q and empty Detail", name, *de, want)
		}
	}
}

// R-TN8I-IMTW: any other runner error gives "<key> could not start: <err>"
// with empty Detail, from Read and Store.
func TestOtherError(t *testing.T) {
	other := errors.New("fork/exec /bin/pass: permission denied")
	for name, op := range operations {
		de := asDiag(t, op(&fake{do: prints("", "noise\n", other)}))
		if want := "refresh_token could not start: " + other.Error(); de.Summary != want || de.Detail != "" {
			t.Errorf("%s: error = %+v, want Summary %q and empty Detail", name, *de, want)
		}
	}
}

// R-TOGE-WEKL: a *proc.ExitError gives "<key> failed: <Status>" with Detail
// the stderr as a diag.Head keeps it, and Quoted true, from Read and Store.
func TestExitError(t *testing.T) {
	big := strings.Repeat("e", diag.MaxQuoteBytes+100)
	for _, errOut := range []string{"gpg: decryption failed\n\nno key\n", "", big} {
		var head diag.Head
		if _, err := head.Write([]byte(errOut)); err != nil {
			t.Fatal(err)
		}
		for name, op := range operations {
			de := asDiag(t, op(&fake{do: prints("", errOut, &proc.ExitError{Status: "exit status 2"})}))
			if de.Summary != "refresh_token failed: exit status 2" {
				t.Errorf("%s: Summary = %q", name, de.Summary)
			}
			if de.Detail != head.String() {
				t.Errorf("%s: Detail has %d bytes, want the %d a Head keeps", name, len(de.Detail), len(head.String()))
			}
			if !de.Quoted {
				t.Errorf("%s: Quoted = false, want true", name)
			}
		}
	}
}

// R-TPOB-A6BA: no error from Read or Store carries the command's stdout or
// Store's value in its Summary or Detail.
func TestErrorsOmitSecrets(t *testing.T) {
	const secret = "s3cr3t-credential"
	errs := []error{nil, &proc.ExitError{Status: "exit status 1"}, &proc.NotFoundError{Program: "pass"}, errors.New("boom")}
	for _, rerr := range errs {
		var got []error
		_, err := credential.Read(t.Context(), &fake{do: prints(secret+strings.Repeat("x", credential.MaxBytes), "stderr text\n", rerr)}, "client_secret", []string{"c"})
		got = append(got, err)
		got = append(got, credential.Store(t.Context(), &fake{do: prints(secret, "stderr text\n", rerr)}, "refresh_token_store", []string{"c"}, secret))
		for _, err := range got {
			if err == nil {
				continue
			}
			de := asDiag(t, err)
			if strings.Contains(de.Summary, secret) || strings.Contains(de.Detail, secret) {
				t.Errorf("runner error %v: diagnostic %+v carries the secret", rerr, *de)
			}
		}
	}
}

// R-TQW7-NY1Z: whatever the outcome, Read and Store keep at most
// diag.MaxQuoteBytes of stderr, Read at most MaxBytes+1 of stdout, and Store
// none of its stdout.
func TestBoundedRetention(t *testing.T) {
	const total = 64 << 20
	outcomes := map[string]error{
		"exit 0":    nil,
		"exit 1":    &proc.ExitError{Status: "exit status 1"},
		"not found": &proc.NotFoundError{Program: "pass"},
		"other":     errors.New("boom"),
	}
	limits := map[string]uint64{
		"Read":  uint64(credential.MaxBytes+1) + diag.MaxQuoteBytes + slack,
		"Store": diag.MaxQuoteBytes + slack,
	}
	for oname, rerr := range outcomes {
		for name, op := range operations {
			pr := newProbe()
			f := &fake{do: pr.stream(total, total, rerr)}
			pr.start()
			_ = op(f)
			if pr.live > limits[name] {
				t.Errorf("%s, %s: with %d bytes streamed to stdout and stderr, %d bytes were live; want at most %d",
					name, oname, total, pr.live, limits[name])
			}
		}
	}
}

// slack covers allocator rounding and the test's own small allocations.
const slack = 24 << 10

// probe streams output through one fixed buffer and measures the live heap
// growth since start at the moment the command finishes, while Read or Store
// still holds whatever it kept.
type probe struct {
	buf  []byte
	base uint64
	live uint64
}

func newProbe() *probe {
	return &probe{buf: bytes.Repeat([]byte("z"), 1000)}
}

func (p *probe) start() { p.base = liveHeap() }

// stream returns a behavior that writes outN bytes to stdout and errN bytes
// to stderr, records the live heap growth, then returns err.
func (p *probe) stream(outN, errN int, err error) func(io.Reader, io.Writer, io.Writer) error {
	return func(_ io.Reader, stdout, stderr io.Writer) error {
		for _, s := range []struct {
			w io.Writer
			n int
		}{{stdout, outN}, {stderr, errN}} {
			for done := 0; done < s.n; done += len(p.buf) {
				if _, werr := s.w.Write(p.buf); werr != nil {
					return werr
				}
			}
		}
		if now := liveHeap(); now > p.base {
			p.live = now - p.base
		}
		// The streams stay open, and so reachable, until the command ends.
		runtime.KeepAlive(stdout)
		runtime.KeepAlive(stderr)
		return err
	}
}

// liveHeap collects garbage and returns the bytes of live heap objects.
func liveHeap() uint64 {
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}
