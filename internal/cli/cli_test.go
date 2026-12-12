package cli_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/proc"
	"github.com/mgreenly/notify/internal/version"
)

// envShape is the declared Env. Converting an Env to it compiles only when
// Env has exactly these fields, in this order, with these types.
type envShape struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	Runner proc.Runner
	HTTP   *http.Client
	Now    func() time.Time
	Rand   io.Reader
}

// R-R3S1-TU7T: Env has the declared fields with the declared types.
func TestEnvFields(t *testing.T) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	client := &http.Client{}
	env := cli.Env{
		Stdin:  strings.NewReader(""),
		Stdout: stdout,
		Stderr: stderr,
		Getenv: os.Getenv,
		Runner: proc.OSRunner{},
		HTTP:   client,
		Now:    time.Now,
		Rand:   rand.Reader,
	}
	shape := envShape(env)
	if shape.Stdout != stdout || shape.Stderr != stderr || shape.HTTP != client || shape.Rand != rand.Reader {
		t.Error("Env does not hold the values it was built with")
	}
}

// R-R4ZY-7LYI: Run has the declared signature and returns the exit status.
func TestRunSignature(t *testing.T) {
	run := typed[func(context.Context, []string, cli.Env) int](cli.Run)
	te := newTestEnv(t)
	if got := run(context.Background(), []string{"--version"}, te.Env()); got != cli.ExitOK {
		t.Errorf("Run(--version) = %d, want %d", got, cli.ExitOK)
	}
	if got := run(context.Background(), nil, newTestEnv(t).Env()); got != cli.ExitUsage {
		t.Errorf("Run() = %d, want %d", got, cli.ExitUsage)
	}
}

// R-R67U-LDP7: the exit statuses are constants 0, 1 and 2.
func TestExitConstants(t *testing.T) {
	const ok, failure, usage = cli.ExitOK, cli.ExitFailure, cli.ExitUsage
	if ok != 0 || failure != 1 || usage != 2 {
		t.Errorf("ExitOK, ExitFailure, ExitUsage = %d, %d, %d; want 0, 1, 2", ok, failure, usage)
	}
}

// R-R7FQ-Z5FW: Usage, SendUsage and LoginUsage are string constants.
func TestUsageConstants(t *testing.T) {
	const all string = cli.Usage + cli.SendUsage + cli.LoginUsage
	if len(all) != len(cli.Usage)+len(cli.SendUsage)+len(cli.LoginUsage) {
		t.Error("usage constants do not concatenate")
	}
}

// R-R9VJ-QOXA: DefaultEnv has the declared signature.
func TestDefaultEnvSignature(t *testing.T) {
	f := typed[func() cli.Env](cli.DefaultEnv)
	if f().Stdout == nil {
		t.Error("DefaultEnv returned no Stdout")
	}
}

// R-RCBC-I8EO: DefaultEnv returns the real streams, OSRunner, crypto/rand,
// non-nil Getenv and Now, and a client as NewHTTPClient(HTTPTimeout) builds.
func TestDefaultEnv(t *testing.T) {
	env := cli.DefaultEnv()
	if env.Stdin != io.Reader(os.Stdin) {
		t.Error("Stdin is not os.Stdin")
	}
	if env.Stdout != io.Writer(os.Stdout) {
		t.Error("Stdout is not os.Stdout")
	}
	if env.Stderr != io.Writer(os.Stderr) {
		t.Error("Stderr is not os.Stderr")
	}
	if _, ok := env.Runner.(proc.OSRunner); !ok {
		t.Errorf("Runner is %T, want proc.OSRunner", env.Runner)
	}
	if env.Rand != rand.Reader {
		t.Error("Rand is not crypto/rand.Reader")
	}
	if env.Getenv == nil {
		t.Error("Getenv is nil")
	}
	if env.Now == nil {
		t.Error("Now is nil")
	}
	want := cli.NewHTTPClient(cli.HTTPTimeout)
	got := env.HTTP
	if got == nil {
		t.Fatal("HTTP is nil")
	}
	if got.Timeout != want.Timeout {
		t.Errorf("HTTP.Timeout = %v, want %v", got.Timeout, want.Timeout)
	}
	gt, ok := got.Transport.(*cli.Transport)
	if !ok {
		t.Fatalf("HTTP.Transport is %T, want *cli.Transport", got.Transport)
	}
	wt, ok := want.Transport.(*cli.Transport)
	if !ok {
		t.Fatalf("NewHTTPClient's Transport is %T, want *cli.Transport", want.Transport)
	}
	if gt.Timeout != wt.Timeout {
		t.Errorf("Transport.Timeout = %v, want %v", gt.Timeout, wt.Timeout)
	}
	gb, ok := gt.Base.(*http.Transport)
	if !ok {
		t.Fatalf("Transport.Base is %T, want *http.Transport", gt.Base)
	}
	wb, ok := wt.Base.(*http.Transport)
	if !ok {
		t.Fatalf("NewHTTPClient's Base is %T, want *http.Transport", wt.Base)
	}
	if gb.TLSHandshakeTimeout != wb.TLSHandshakeTimeout || gb.ResponseHeaderTimeout != wb.ResponseHeaderTimeout {
		t.Errorf("Base timeouts = %v, %v; want %v, %v", gb.TLSHandshakeTimeout, gb.ResponseHeaderTimeout, wb.TLSHandshakeTimeout, wb.ResponseHeaderTimeout)
	}
}

// R-RER5-9RW2: --version prints the version and a newline, nothing else.
func TestVersion(t *testing.T) {
	te := newTestEnv(t)
	got := cli.Run(context.Background(), []string{"--version"}, te.Env())
	if got != cli.ExitOK {
		t.Errorf("status = %d, want %d", got, cli.ExitOK)
	}
	if out := te.Stdout.String(); out != version.Version+"\n" {
		t.Errorf("stdout = %q, want %q", out, version.Version+"\n")
	}
	if te.Stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", te.Stderr.String())
	}
}

// R-RFZ1-NJMR: --help prints Usage to stdout, nothing to stderr.
func TestHelp(t *testing.T) {
	te := newTestEnv(t)
	got := cli.Run(context.Background(), []string{"--help"}, te.Env())
	if got != cli.ExitOK {
		t.Errorf("status = %d, want %d", got, cli.ExitOK)
	}
	if out := te.Stdout.String(); out != cli.Usage {
		t.Errorf("stdout = %q, want Usage", out)
	}
	if te.Stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", te.Stderr.String())
	}
}

// R-RH6Y-1BDG: Usage names send, login, --help and --version.
func TestUsageNames(t *testing.T) {
	for _, s := range []string{"send", "login", "--help", "--version"} {
		if usage := cli.Usage; !strings.Contains(usage, s) {
			t.Errorf("Usage does not contain %q", s)
		}
	}
}

// usageCase is a command line and the usage error it must produce.
type usageCase struct {
	args   []string
	stderr string
}

// usageCases are the top-level usage errors.
var usageCases = map[string][]usageCase{
	// R-RIEU-F345
	"no command": {
		{nil, "notify: no command given\n\nsee 'notify --help' for usage\n"},
		{[]string{}, "notify: no command given\n\nsee 'notify --help' for usage\n"},
	},
	// R-RJMQ-SUUU
	"unknown command": {
		{[]string{"bogus"}, "notify: unknown command 'bogus'\n\nsee 'notify --help' for usage\n"},
		{[]string{"Send", "--subject", "x"}, "notify: unknown command 'Send'\n\nsee 'notify --help' for usage\n"},
		{[]string{""}, "notify: unknown command ''\n\nsee 'notify --help' for usage\n"},
		{[]string{"help"}, "notify: unknown command 'help'\n\nsee 'notify --help' for usage\n"},
	},
	// R-RKUN-6MLJ
	"unknown flag": {
		{[]string{"-h"}, "notify: unknown flag '-h'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--bogus", "send"}, "notify: unknown flag '--bogus'\n\nsee 'notify --help' for usage\n"},
		{[]string{"-"}, "notify: unknown flag '-'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--"}, "notify: unknown flag '--'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--help=1"}, "notify: unknown flag '--help=1'\n\nsee 'notify --help' for usage\n"},
		{[]string{"-version"}, "notify: unknown flag '-version'\n\nsee 'notify --help' for usage\n"},
	},
	// R-RM2J-KEC8
	"unexpected argument": {
		{[]string{"--help", "send"}, "notify: unexpected argument 'send'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--version", "x", "y"}, "notify: unexpected argument 'x'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--help", "--version"}, "notify: unexpected argument '--version'\n\nsee 'notify --help' for usage\n"},
		{[]string{"--version", ""}, "notify: unexpected argument ''\n\nsee 'notify --help' for usage\n"},
	},
}

// R-RIEU-F345, R-RJMQ-SUUU, R-RKUN-6MLJ, R-RM2J-KEC8: each usage error writes
// its exact diagnostic to stderr, nothing to stdout, and returns ExitUsage.
func TestUsageErrors(t *testing.T) {
	for name, cases := range usageCases {
		for _, c := range cases {
			t.Run(name+"/"+strings.Join(c.args, " "), func(t *testing.T) {
				te := newTestEnv(t)
				got := cli.Run(context.Background(), c.args, te.Env())
				if got != cli.ExitUsage {
					t.Errorf("status = %d, want %d", got, cli.ExitUsage)
				}
				if te.Stdout.Len() != 0 {
					t.Errorf("stdout = %q, want empty", te.Stdout.String())
				}
				if s := te.Stderr.String(); s != c.stderr {
					t.Errorf("stderr = %q, want %q", s, c.stderr)
				}
			})
		}
	}
}

// R-RNAF-Y62X: --version, --help and every usage error touch no environment
// variable, no stdin, no command and no HTTP.
func TestAnswersTouchNothing(t *testing.T) {
	lines := [][]string{{"--version"}, {"--help"}}
	for _, cases := range usageCases {
		for _, c := range cases {
			lines = append(lines, c.args)
		}
	}
	for _, args := range lines {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			te := newTestEnv(t)
			te.Stdin = newStdin("a message body\n")
			te.Vars.vars["HOME"] = t.TempDir()
			cli.Run(context.Background(), args, te.Env())
			te.assertUntouched(t)
		})
	}
}

// R-ROIC-BXTM: failures come out on stderr in diag.Write's form: a usage
// error with its detail, and a config failure without detail.
func TestFailuresUseDiagForm(t *testing.T) {
	t.Run("with detail", func(t *testing.T) {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"--nope"}, te.Env())
		var want bytes.Buffer
		diag.Write(&want, &diag.Error{Summary: "unknown flag '--nope'", Detail: "see 'notify --help' for usage"})
		if got != cli.ExitUsage {
			t.Errorf("status = %d, want %d", got, cli.ExitUsage)
		}
		if s := te.Stderr.String(); s != want.String() {
			t.Errorf("stderr = %q, want %q", s, want.String())
		}
	})
	t.Run("without detail", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "notify", "config.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
		te := newTestEnv(t)
		te.Vars.vars["XDG_CONFIG_HOME"] = dir
		got := cli.Run(context.Background(), []string{"send", "--subject", "hello"}, te.Env())
		if got != cli.ExitFailure {
			t.Errorf("status = %d, want %d", got, cli.ExitFailure)
		}
		want := "notify: config " + path + ": not valid JSON\n"
		if s := te.Stderr.String(); s != want {
			t.Errorf("stderr = %q, want %q", s, want)
		}
		if te.Stdout.Len() != 0 {
			t.Errorf("stdout = %q, want empty", te.Stdout.String())
		}
	})
}
