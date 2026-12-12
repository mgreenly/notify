package proc_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mgreenly/notify/internal/proc"
)

// helperEnv selects helper mode when the test binary is started as a child.
const helperEnv = "NOTIFY_PROC_TEST_HELPER"

// probeEnv is an environment variable the helper reports back.
const probeEnv = "NOTIFY_PROC_TEST_PROBE"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		os.Exit(helper(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// helper is the child program: "echo ..." reports what it was given,
// "exit <n>" exits with n, "kill" ends itself with a kill signal.
func helper(args []string) int {
	if len(args) == 0 {
		return 100
	}
	switch args[0] {
	case "echo":
		in, err := io.ReadAll(os.Stdin)
		if err != nil {
			return 101
		}
		wd, err := os.Getwd()
		if err != nil {
			return 102
		}
		if _, err := fmt.Fprintf(os.Stdout, "args=%q\nprobe=%s\ncwd=%s\nstdin=%q\n", args[1:], os.Getenv(probeEnv), wd, in); err != nil {
			return 106
		}
		if _, err := fmt.Fprint(os.Stderr, "to stderr"); err != nil {
			return 107
		}
		return 0
	case "exit":
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return 103
		}
		return n
	case "kill":
		p, err := os.FindProcess(os.Getpid())
		if err != nil {
			return 104
		}
		_ = p.Signal(os.Kill)
		select {}
	}
	return 105
}

// installHelper puts the test binary on a fresh PATH under name, so that it
// is found only through PATH, and switches children into helper mode.
func installHelper(t *testing.T, name string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv(helperEnv, "1")
}

func typed[T any](v T) T { return v }

type fakeRunner struct{}

func (fakeRunner) Run(context.Context, []string, io.Reader, io.Writer, io.Writer) error {
	return nil
}

// R-T7DT-JM6V: Runner is an interface with the method
// Run(ctx, argv, stdin, stdout, stderr) error.
func TestRunnerInterface(t *testing.T) {
	var r proc.Runner = fakeRunner{}
	run := typed[func(proc.Runner, context.Context, []string, io.Reader, io.Writer, io.Writer) error](proc.Runner.Run)
	if err := run(r, t.Context(), []string{"x"}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatalf("Run through the interface = %v", err)
	}
}

// R-T8LP-XDXK: OSRunner implements Runner; NotFoundError{Program} and
// ExitError{Status} implement error with pointer receivers.
func TestOSRunnerAndErrorTypes(t *testing.T) {
	var r proc.Runner = proc.OSRunner{}
	_ = r
	nf := proc.NotFoundError{Program: typed[string]("p")}
	ex := proc.ExitError{Status: typed[string]("s")}
	for _, err := range []error{typed[error](&nf), typed[error](&ex)} {
		if err.Error() == "" {
			t.Errorf("%T has empty Error()", err)
		}
	}
	if _, ok := any(nf).(error); ok {
		t.Error("NotFoundError implements error with a value receiver")
	}
	if _, ok := any(ex).(error); ok {
		t.Error("ExitError implements error with a value receiver")
	}
}

// R-T9TM-B5O9: OSRunner.Run starts argv directly (no shell), resolves a bare
// name through PATH, passes the environment and working directory, connects
// the streams, and returns nil on exit status 0.
func TestOSRunnerRuns(t *testing.T) {
	installHelper(t, "notify-proc-helper")
	t.Setenv(probeEnv, "probe-value")
	wd := t.TempDir()
	t.Chdir(wd)
	args := []string{"$" + probeEnv, "a b", "*", "; echo hi", "`true`"}
	var stdout, stderr bytes.Buffer
	err := proc.OSRunner{}.Run(t.Context(), append([]string{"notify-proc-helper", "echo"}, args...),
		strings.NewReader("in\nput"), &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	realWD, err := filepath.EvalSymlinks(wd)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("args=%q\nprobe=probe-value\ncwd=%s\nstdin=%q\n", args, realWD, "in\nput")
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if stderr.String() != "to stderr" {
		t.Errorf("stderr = %q, want %q", stderr.String(), "to stderr")
	}
}

// R-TC9F-2P5N: a program that cannot be found yields *NotFoundError with
// Program argv[0], whether named bare or by path.
func TestOSRunnerNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, name := range []string{"notify-no-such-program", filepath.Join(t.TempDir(), "missing")} {
		err := proc.OSRunner{}.Run(t.Context(), []string{name, "arg"}, strings.NewReader(""), io.Discard, io.Discard)
		var nf *proc.NotFoundError
		if !errors.As(err, &nf) {
			t.Fatalf("Run(%q) = %v (%T), want *proc.NotFoundError", name, err, err)
		}
		if nf.Program != name {
			t.Errorf("Program = %q, want %q", nf.Program, name)
		}
	}
}

// R-TDHB-GGWC: a non-zero exit yields *ExitError "exit status <n>"; an end by
// signal yields *ExitError "signal: <name>".
func TestOSRunnerExitError(t *testing.T) {
	installHelper(t, "notify-proc-helper")
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"notify-proc-helper", "exit", "3"}, "exit status 3"},
		{[]string{"notify-proc-helper", "exit", "1"}, "exit status 1"},
		{[]string{"notify-proc-helper", "kill"}, "signal: killed"},
	}
	for _, c := range cases {
		err := proc.OSRunner{}.Run(t.Context(), c.argv, strings.NewReader(""), io.Discard, io.Discard)
		var ee *proc.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("Run(%q) = %v (%T), want *proc.ExitError", c.argv, err, err)
		}
		if ee.Status != c.want {
			t.Errorf("Run(%q) Status = %q, want %q", c.argv, ee.Status, c.want)
		}
	}
}

// R-TEP7-U8N1: (*NotFoundError).Error is `"<program>" not found`;
// (*ExitError).Error is Status.
func TestErrorTexts(t *testing.T) {
	if got, want := (&proc.NotFoundError{Program: "pass"}).Error(), `"pass" not found`; got != want {
		t.Errorf("NotFoundError.Error = %q, want %q", got, want)
	}
	if got, want := (&proc.NotFoundError{Program: "/usr/bin/x y"}).Error(), `"/usr/bin/x y" not found`; got != want {
		t.Errorf("NotFoundError.Error = %q, want %q", got, want)
	}
	for _, s := range []string{"exit status 2", "signal: terminated"} {
		if got := (&proc.ExitError{Status: s}).Error(); got != s {
			t.Errorf("ExitError.Error = %q, want %q", got, s)
		}
	}
}
