package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/credential"
	"github.com/mgreenly/notify/internal/oauth"
	"github.com/mgreenly/notify/internal/proc"
)

// R-WLBR-SOCB: MaxPasteBytes is a constant 65536.
func TestLoginMaxPasteBytes(t *testing.T) {
	const n int = cli.MaxPasteBytes
	if n != 65536 {
		t.Errorf("MaxPasteBytes = %d, want 65536", n)
	}
}

// R-WMJO-6G30: login --help, with no usage error before it, prints LoginUsage.
func TestLoginHelp(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"--help", "extra"},
		{"--help", "--bogus"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK)
			if got := r.run(args...); got != cli.ExitOK {
				t.Errorf("status = %d, want %d", got, cli.ExitOK)
			}
			if s := r.te.Stdout.String(); s != cli.LoginUsage {
				t.Errorf("stdout = %q, want LoginUsage", s)
			}
			if s := r.te.Stderr.String(); s != "" {
				t.Errorf("stderr = %q, want empty", s)
			}
		})
	}
}

// R-WNRK-K7TP: the first argument that begins with - and is not --help is an
// unknown flag.
func TestLoginUnknownFlag(t *testing.T) {
	for _, tc := range []struct {
		args []string
		flag string
	}{
		{[]string{"-x"}, "-x"},
		{[]string{"--subject", "hi"}, "--subject"},
		{[]string{"-"}, "-"},
		{[]string{"--help=yes"}, "--help=yes"},
		{[]string{"-x", "--help"}, "-x"},
		{[]string{"--nope", "stray"}, "--nope"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK)
			if got := r.run(tc.args...); got != cli.ExitUsage {
				t.Errorf("status = %d, want %d", got, cli.ExitUsage)
			}
			want := "notify: unknown flag '" + tc.flag + "'\n\nsee 'notify --help' for usage\n"
			if s := r.te.Stderr.String(); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if s := r.te.Stdout.String(); s != "" {
				t.Errorf("stdout = %q, want empty", s)
			}
		})
	}
}

// R-WOZG-XZKE: the first argument that does not begin with - is unexpected.
func TestLoginUnexpectedArgument(t *testing.T) {
	for _, tc := range []struct {
		args []string
		arg  string
	}{
		{[]string{"now"}, "now"},
		{[]string{"now", "--help"}, "now"},
		{[]string{"now", "-x"}, "now"},
		{[]string{""}, ""},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK)
			if got := r.run(tc.args...); got != cli.ExitUsage {
				t.Errorf("status = %d, want %d", got, cli.ExitUsage)
			}
			want := "notify: unexpected argument '" + tc.arg + "'\n\nsee 'notify --help' for usage\n"
			if s := r.te.Stderr.String(); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if s := r.te.Stdout.String(); s != "" {
				t.Errorf("stdout = %q, want empty", s)
			}
		})
	}
}

// R-WQ7D-BRB3: login settles its usage checks before it touches the
// environment, stdin, the runner or the network, even with a working config.
func TestLoginUsageChecksFirst(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-x"},
		{"stray"},
		{"stray", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
			stdin := newStdin(loginPaste(loginCode, "whatever") + "\n")
			r.te.Stdin = stdin
			r.run(args...)
			if asked := r.te.Vars.Asked(); len(asked) > 0 {
				t.Errorf("Getenv was called for %q", asked)
			}
			if stdin.WasRead() {
				t.Error("Stdin was read")
			}
			if calls := r.te.Runner.Calls(); len(calls) > 0 {
				t.Errorf("Runner ran %v", calls)
			}
			if urls := r.transport.URLs(); len(urls) > 0 {
				t.Errorf("HTTP requests were made: %q", urls)
			}
		})
	}
}

// R-WRF9-PJ1S: a config that cannot be found, loaded or used for login fails
// with the first error, before anything else is touched.
func TestLoginConfigFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, vars map[string]string)
	}{
		{"no home", func(*testing.T, map[string]string) {}},
		{"missing file", func(t *testing.T, vars map[string]string) {
			vars["XDG_CONFIG_HOME"] = t.TempDir()
		}},
		{"invalid file", func(t *testing.T, vars map[string]string) {
			dir := t.TempDir()
			loginWriteConfig(t, dir, map[string]any{"consent_endpoint": "ftp://nope"})
			vars["XDG_CONFIG_HOME"] = dir
		}},
		{"lacks a login key", func(t *testing.T, vars map[string]string) {
			dir := t.TempDir()
			loginWriteConfig(t, dir, map[string]any{
				"client_id_command":     loginIDCommand,
				"client_secret_command": loginSecretCommand,
			})
			vars["HOME"] = filepath.Join(dir, "home")
			vars["XDG_CONFIG_HOME"] = dir
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			te := newTestEnv(t)
			tc.setup(t, te.Vars.vars)
			want := loginRender(loginConfigError(te.Vars.vars))
			got := cli.Run(context.Background(), []string{"login"}, te.Env())
			if got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s := te.Stderr.String(); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if s := te.Stdout.String(); s != "" {
				t.Errorf("stdout = %q, want empty", s)
			}
			if te.Stdin.WasRead() {
				t.Error("Stdin was read")
			}
			if calls := te.Runner.Calls(); len(calls) > 0 {
				t.Errorf("Runner ran %v", calls)
			}
			if reqs := te.NoHTTP.Requests(); len(reqs) > 0 {
				t.Errorf("HTTP requests were made: %q", reqs)
			}
		})
	}
}

// loginConfigError is the first error config.Path, config.Load and
// RequireLogin give for vars.
func loginConfigError(vars map[string]string) error {
	getenv := func(k string) string { return vars[k] }
	path, err := config.Path(getenv)
	if err != nil {
		return err
	}
	c, err := config.Load(path)
	if err != nil {
		return err
	}
	return c.RequireLogin()
}

// R-WSN6-3ASH: login reads the client id and then the client secret, once
// each and as credential.Read runs them, before writing to stdout; a failing
// one ends the run with credential.Read's error.
func TestLoginCredentials(t *testing.T) {
	t.Run("read in order before stdout", func(t *testing.T) {
		r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
		probe := &loginProbeRunner{fakeRunner: r.te.Runner, stdout: r.te.Stdout}
		env := r.te.Env()
		env.Runner = probe
		cli.Run(context.Background(), []string{"login"}, env)
		calls := r.te.Runner.Calls()
		if len(calls) < 2 {
			t.Fatalf("runner calls = %v, want at least 2", calls)
		}
		if !reflect.DeepEqual(calls[0].Argv, loginIDCommand) || len(calls[0].Stdin) != 0 {
			t.Errorf("first command = %q with stdin %q, want %q with empty stdin", calls[0].Argv, calls[0].Stdin, loginIDCommand)
		}
		if !reflect.DeepEqual(calls[1].Argv, loginSecretCommand) || len(calls[1].Stdin) != 0 {
			t.Errorf("second command = %q with stdin %q, want %q with empty stdin", calls[1].Argv, calls[1].Stdin, loginSecretCommand)
		}
		for _, c := range calls[2:] {
			if reflect.DeepEqual(c.Argv, loginIDCommand) || reflect.DeepEqual(c.Argv, loginSecretCommand) {
				t.Errorf("credential command %q ran again", c.Argv)
			}
		}
		if probe.seen[0] != 0 || probe.seen[1] != 0 {
			t.Errorf("stdout held %d and %d bytes when the credentials were read, want 0", probe.seen[0], probe.seen[1])
		}
	})
	for _, tc := range []struct {
		name     string
		outcomes []outcome
		key      string
		argv     []string
	}{
		{"client id fails", []outcome{{Stderr: "vault locked\n", Err: &proc.ExitError{Status: "exit status 3"}}},
			"client_id_command", loginIDCommand},
		{"client id not found", []outcome{{Err: &proc.NotFoundError{Program: "id-cmd"}}},
			"client_id_command", loginIDCommand},
		{"client id empty", []outcome{{Stdout: "\n"}},
			"client_id_command", loginIDCommand},
		{"client secret fails", []outcome{{Stdout: loginClientID + "\n"}, {Stderr: "no such entry\n", Err: &proc.ExitError{Status: "exit status 1"}}},
			"client_secret_command", loginSecretCommand},
		{"client secret empty", []outcome{{Stdout: loginClientID + "\n"}, {}},
			"client_secret_command", loginSecretCommand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, tc.outcomes...)
			last := tc.outcomes[len(tc.outcomes)-1]
			_, wantErr := credential.Read(context.Background(), newFakeRunner(t, last), tc.key, tc.argv)
			if wantErr == nil {
				t.Fatal("credential.Read succeeded for the failing outcome")
			}
			if got := r.run(); got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stderr.String(), loginRender(wantErr); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if s := r.te.Stdout.String(); s != "" {
				t.Errorf("stdout = %q, want empty", s)
			}
			if n := len(r.te.Runner.Calls()); n != len(tc.outcomes) {
				t.Errorf("runner ran %d commands, want %d", n, len(tc.outcomes))
			}
			if urls := r.transport.URLs(); len(urls) > 0 {
				t.Errorf("HTTP requests were made: %q", urls)
			}
		})
	}
}

// R-WV2Y-UU9V: failing randomness for the state or the verifier ends the run
// with the oauth error and nothing on stdout.
func TestLoginRandomnessFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		good int
		want func() error
	}{
		{"state", 0, func() error {
			_, err := oauth.NewState(&loginFailingRand{})
			return err
		}},
		{"verifier", 32, func() error {
			_, err := oauth.NewVerifier(&loginFailingRand{})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginCreds()...)
			env := r.te.Env()
			env.Rand = &loginFailingRand{n: tc.good}
			got := cli.Run(context.Background(), []string{"login"}, env)
			if got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stderr.String(), loginRender(tc.want()); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if s := r.te.Stdout.String(); s != "" {
				t.Errorf("stdout = %q, want empty", s)
			}
		})
	}
}

// R-WWAV-8M0K: before reading stdin, login writes exactly the instruction,
// the consent URL on its own line, and the prompt.
func TestLoginPromptBeforeRead(t *testing.T) {
	r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
	state, _ := loginExpected(t)
	probe := &loginProbeStdin{r: strings.NewReader(loginPaste(loginCode, state) + "\n"), stdout: r.te.Stdout}
	env := r.te.Env()
	env.Stdin = probe
	cli.Run(context.Background(), []string{"login"}, env)
	if !probe.wasRead {
		t.Fatal("Stdin was never read")
	}
	rest, ok := strings.CutPrefix(probe.seen, loginLine1)
	if !ok {
		t.Fatalf("stdout before the read = %q, want it to begin %q", probe.seen, loginLine1)
	}
	consent, ok := strings.CutSuffix(rest, "\n"+loginLine3)
	if !ok {
		t.Fatalf("stdout before the read = %q, want it to end %q", probe.seen, "\n"+loginLine3)
	}
	if u, err := url.Parse(consent); err != nil || !u.IsAbs() || strings.Contains(consent, "\n") {
		t.Errorf("second line = %q, want one absolute URL", consent)
	}
}

// R-WXIR-MDR9: the printed consent URL is oauth.ConsentURL's for the
// configured endpoint, the client id, the state from the first 32 random
// bytes and the challenge of the verifier from the next 32.
func TestLoginConsentURL(t *testing.T) {
	r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
	r.te.Stdin = newStdin("")
	r.run()
	lines := strings.SplitAfter(r.te.Stdout.String(), "\n")
	if len(lines) < 2 {
		t.Fatalf("stdout = %q, want at least two lines", r.te.Stdout.String())
	}
	if got, want := lines[1], loginConsentURL(t)+"\n"; got != want {
		t.Errorf("consent line = %q, want %q", got, want)
	}
}

// R-WYQO-05HY: login reads one line: the bytes before the first \n or end of
// input, less one trailing \r; end of input at once is an empty line.
func TestLoginReadsOneLine(t *testing.T) {
	state, _ := loginExpected(t)
	paste := loginPaste(loginCode, state)
	// padded is a paste exactly MaxPasteBytes long.
	padded := paste + "&pad=" + strings.Repeat("a", cli.MaxPasteBytes-len(paste)-len("&pad="))
	for _, tc := range []struct {
		name  string
		stdin string
	}{
		{"line feed", paste + "\n"},
		{"carriage return and line feed", paste + "\r\n"},
		{"end of input", paste},
		{"carriage return at end of input", paste + "\r"},
		{"only the first line", paste + "\n" + loginPaste("code-other", state) + "\n"},
		{"MaxPasteBytes then carriage return", padded + "\r\n"},
		{"MaxPasteBytes then carriage return at end", padded + "\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
			r.te.Stdin = newStdin(tc.stdin)
			r.run()
			reqs := r.server.Requests()
			if len(reqs) != 1 || reqs[0].Form.Get("code") != loginCode {
				t.Errorf("exchanged %v, want one exchange of code %q; stderr %q", reqs, loginCode, r.te.Stderr.String())
			}
		})
	}
	t.Run("empty input is an empty line", func(t *testing.T) {
		r := newLoginRig(t, http.StatusOK, loginTokenOK, loginCreds()...)
		r.te.Stdin = newStdin("")
		r.run()
		_, err := oauth.ParseRedirect("", state)
		if s, want := r.te.Stderr.String(), loginRender(err); s != want {
			t.Errorf("stderr = %q, want %q", s, want)
		}
	})
}

// R-WZYK-DX8N: a stdin read error other than end of input fails the run with
// the read error's text and no HTTP request.
func TestLoginReadError(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
	}{
		{"at once", ""},
		{"mid line", "http://127.0.0.1/?code="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginCreds()...)
			env := r.te.Env()
			env.Stdin = &loginErrReader{data: strings.NewReader(tc.data), err: errors.New("input/output error")}
			got := cli.Run(context.Background(), []string{"login"}, env)
			if got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			want := "notify: cannot read the pasted address: input/output error\n"
			if s := r.te.Stderr.String(); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if urls := r.transport.URLs(); len(urls) > 0 {
				t.Errorf("HTTP requests were made: %q", urls)
			}
		})
	}
}

// R-W5SE-XGGK: a line longer than MaxPasteBytes fails, having read no more
// than MaxPasteBytes+2 bytes of Stdin and made no HTTP request.
func TestLoginPasteTooLong(t *testing.T) {
	state, _ := loginExpected(t)
	paste := loginPaste(loginCode, state)
	// line returns a paste n bytes long that would otherwise be accepted.
	line := func(n int) string {
		return paste + "&pad=" + strings.Repeat("a", n-len(paste)-len("&pad="))
	}
	for _, tc := range []struct {
		name    string
		data    string
		endless bool
	}{
		{"endless line", "", true},
		{"endless paste", paste + "&pad=", true},
		{"one byte over then line feed", line(cli.MaxPasteBytes+1) + "\n" + paste + "\n", false},
		{"one byte over at end of input", line(cli.MaxPasteBytes + 1), false},
		{"one byte over then carriage return and line feed", line(cli.MaxPasteBytes+1) + "\r\n", false},
		{"one byte over then carriage return at end", line(cli.MaxPasteBytes+1) + "\r", false},
		{"two carriage returns", line(cli.MaxPasteBytes) + "\r\r\n", false},
		{"carriage return mid line", line(cli.MaxPasteBytes) + "\ra", true},
		{"far over then line feed", line(4*cli.MaxPasteBytes) + "\n", false},
		{"far over then carriage return and line feed", line(4*cli.MaxPasteBytes) + "\r\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginCreds()...)
			stdin := &loginCountingReader{data: []byte(tc.data), fill: 'a', endless: tc.endless}
			env := r.te.Env()
			env.Stdin = stdin
			got := cli.Run(context.Background(), []string{"login"}, env)
			loginAssertTooLong(t, r, got)
			if n := stdin.Served(); n > cli.MaxPasteBytes+2 {
				t.Errorf("read %d bytes of Stdin, want at most %d", n, cli.MaxPasteBytes+2)
			}
		})
	}
}

func loginAssertTooLong(t *testing.T, r *loginRig, got int) {
	t.Helper()
	if got != cli.ExitFailure {
		t.Errorf("status = %d, want %d", got, cli.ExitFailure)
	}
	if s, want := r.te.Stderr.String(), "notify: the pasted address is too long\n"; s != want {
		t.Errorf("stderr = %q, want %q", s, want)
	}
	if urls := r.transport.URLs(); len(urls) > 0 {
		t.Errorf("HTTP requests were made: %q", urls)
	}
}

// R-X2ED-5GQ1: a pasted address oauth.ParseRedirect rejects fails the run
// with its error, no HTTP request and no store.
func TestLoginBadPaste(t *testing.T) {
	state, _ := loginExpected(t)
	for _, tc := range []struct {
		name  string
		paste string
	}{
		{"other sign-in", loginPaste(loginCode, "not-the-state")},
		{"no code", oauth.RedirectURI + "/?state=" + url.QueryEscape(state)},
		{"refused", oauth.RedirectURI + "/?error=access_denied&state=" + url.QueryEscape(state)},
		{"not an address", "hello there"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginCreds()...)
			r.te.Stdin = newStdin(tc.paste + "\n")
			_, wantErr := oauth.ParseRedirect(tc.paste, state)
			if wantErr == nil {
				t.Fatal("ParseRedirect accepted the paste")
			}
			if got := r.run(); got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stderr.String(), loginRender(wantErr); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if urls := r.transport.URLs(); len(urls) > 0 {
				t.Errorf("HTTP requests were made: %q", urls)
			}
			if n := len(r.te.Runner.Calls()); n != 2 {
				t.Errorf("runner ran %d commands, want only the 2 credential commands", n)
			}
		})
	}
}

// R-X3M9-J8GQ: the token endpoint receives one exchange as oauth.Exchange
// makes it, with the verifier whose challenge the consent URL carried; a
// failing exchange ends the run with its error and no store.
func TestLoginExchange(t *testing.T) {
	t.Run("one exchange", func(t *testing.T) {
		r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
		r.run()
		reqs := r.server.Requests()
		if len(reqs) != 1 {
			t.Fatalf("token endpoint got %d requests, want 1", len(reqs))
		}
		got := reqs[0]

		consent, err := url.Parse(strings.Split(r.te.Stdout.String(), "\n")[1])
		if err != nil {
			t.Fatal(err)
		}
		verifier := got.Form.Get("code_verifier")
		if c := consent.Query().Get("code_challenge"); c == "" || oauth.Challenge(verifier) != c {
			t.Errorf("verifier %q does not match the printed challenge %q", verifier, c)
		}
		if got.Form.Get("client_id") != loginClientID || got.Form.Get("client_secret") != loginClientPrivate || got.Form.Get("code") != loginCode {
			t.Errorf("exchange form = %v, want the client id, secret and code", got.Form)
		}

		ref := newLoginTokenServer(t, http.StatusOK, loginTokenOK)
		if _, err := oauth.Exchange(context.Background(), ref.Client(), ref.TokenURL(), loginClientID, loginClientPrivate, loginCode, verifier); err != nil {
			t.Fatal(err)
		}
		if want := ref.Requests()[0]; !reflect.DeepEqual(got, want) {
			t.Errorf("exchange = %+v, want as oauth.Exchange makes it: %+v", got, want)
		}
	})
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"refused", http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Bad Request"}`},
		{"no refresh token", http.StatusOK, `{"access_token":"` + loginAccessValue + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, tc.status, tc.body, loginCreds()...)
			_, verifier := loginExpected(t)
			got := r.run()
			_, wantErr := oauth.Exchange(context.Background(), r.server.Client(), r.server.TokenURL(), loginClientID, loginClientPrivate, loginCode, verifier)
			if wantErr == nil {
				t.Fatal("oauth.Exchange succeeded")
			}
			if got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stderr.String(), loginRender(wantErr); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if n := len(r.te.Runner.Calls()); n != 2 {
				t.Errorf("runner ran %d commands, want only the 2 credential commands", n)
			}
		})
	}
}

// R-X4U5-X07F: the refresh token goes to store_refresh_token_command once,
// as credential.Store runs it; a failing store ends the run with its error.
func TestLoginStore(t *testing.T) {
	t.Run("stored", func(t *testing.T) {
		r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{Stdout: "ignored output\n"})...)
		r.run()
		ref := newFakeRunner(t, outcome{})
		if err := credential.Store(context.Background(), ref, "store_refresh_token_command", loginStoreCommand, loginRefreshValue); err != nil {
			t.Fatal(err)
		}
		calls := r.te.Runner.Calls()
		if len(calls) != 3 {
			t.Fatalf("runner calls = %v, want 3", calls)
		}
		if want := ref.Calls()[0]; !reflect.DeepEqual(calls[2], want) {
			t.Errorf("store call = %+v, want %+v", calls[2], want)
		}
	})
	for _, tc := range []struct {
		name string
		out  outcome
	}{
		{"fails", outcome{Stderr: "keyring is read-only\n", Err: &proc.ExitError{Status: "exit status 2"}}},
		{"not found", outcome{Err: &proc.NotFoundError{Program: "store-cmd"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(tc.out)...)
			wantErr := credential.Store(context.Background(), newFakeRunner(t, tc.out), "store_refresh_token_command", loginStoreCommand, loginRefreshValue)
			if wantErr == nil {
				t.Fatal("credential.Store succeeded")
			}
			if got := r.run(); got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stderr.String(), loginRender(wantErr); s != want {
				t.Errorf("stderr = %q, want %q", s, want)
			}
			if n := len(r.te.Runner.Calls()); n != 3 {
				t.Errorf("runner ran %d commands, want 3", n)
			}
		})
	}
}

// R-X622-ARY4: a successful store prints the confirmation and nothing on
// stderr, and exits 0.
func TestLoginSuccess(t *testing.T) {
	r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
	if got := r.run(); got != cli.ExitOK {
		t.Errorf("status = %d, want %d", got, cli.ExitOK)
	}
	if s := r.te.Stdout.String(); !strings.HasSuffix(s, "\n"+loginDone) || strings.Count(s, loginDone) != 1 {
		t.Errorf("stdout = %q, want it to end with the line %q", s, loginDone)
	}
	if s := r.te.Stderr.String(); s != "" {
		t.Errorf("stderr = %q, want empty", s)
	}
}

// R-X79Y-OJOT: a failure after the prompt leaves stdout holding exactly the
// three lines written before reading stdin.
func TestLoginFailureKeepsPrompt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		stdin    io.Reader
		status   int
		body     string
		outcomes []outcome
	}{
		{"read error", &loginErrReader{data: strings.NewReader(""), err: errors.New("broken pipe")},
			http.StatusOK, loginTokenOK, loginCreds()},
		{"too long", strings.NewReader(strings.Repeat("a", cli.MaxPasteBytes+1) + "\n"),
			http.StatusOK, loginTokenOK, loginCreds()},
		{"bad paste", strings.NewReader("no address\n"),
			http.StatusOK, loginTokenOK, loginCreds()},
		{"exchange refused", nil, http.StatusUnauthorized, `{"error":"invalid_client"}`, loginCreds()},
		{"store fails", nil, http.StatusOK, loginTokenOK,
			loginOutcomes(outcome{Err: &proc.ExitError{Status: "exit status 1"}})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, tc.status, tc.body, tc.outcomes...)
			env := r.te.Env()
			if tc.stdin != nil {
				env.Stdin = tc.stdin
			}
			if got := cli.Run(context.Background(), []string{"login"}, env); got != cli.ExitFailure {
				t.Errorf("status = %d, want %d", got, cli.ExitFailure)
			}
			if s, want := r.te.Stdout.String(), loginPrompt(t); s != want {
				t.Errorf("stdout = %q, want %q", s, want)
			}
		})
	}
}

// R-X8HV-2BFI: no outcome writes the client secret, the code, the refresh
// token or an access token, and the client id appears only inside the
// consent URL.
func TestLoginKeepsSecrets(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		outcomes []outcome
	}{
		{"success", http.StatusOK, loginTokenOK, loginOutcomes(outcome{})},
		{"store fails", http.StatusOK, loginTokenOK,
			loginOutcomes(outcome{Stderr: "denied\n", Err: &proc.ExitError{Status: "exit status 1"}})},
		{"exchange refused", http.StatusBadRequest, `{"error":"invalid_grant"}`, loginCreds()},
		{"no refresh token", http.StatusOK, `{"access_token":"` + loginAccessValue + `"}`, loginCreds()},
		{"secret fails", http.StatusOK, loginTokenOK,
			[]outcome{{Stdout: loginClientID + "\n"}, {Err: &proc.ExitError{Status: "exit status 1"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newLoginRig(t, tc.status, tc.body, tc.outcomes...)
			r.run()
			out, errOut := r.te.Stdout.String(), r.te.Stderr.String()
			for _, secret := range []string{loginClientPrivate, loginCode, loginRefreshValue, loginAccessValue} {
				if strings.Contains(out, secret) || strings.Contains(errOut, secret) {
					t.Errorf("%q was written: stdout %q, stderr %q", secret, out, errOut)
				}
			}
			outside := strings.Replace(out, loginConsentURL(t), "", 1) + errOut
			if strings.Contains(outside, loginClientID) {
				t.Errorf("client id written outside the consent URL: stdout %q, stderr %q", out, errOut)
			}
		})
	}
}

// R-X9PR-G367: a login makes only the one exchange and changes no file.
func TestLoginTouchesNothingElse(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	r := newLoginRig(t, http.StatusOK, loginTokenOK, loginOutcomes(outcome{})...)
	r.te.Vars.vars["HOME"] = home
	loginWriteConfig(t, home, map[string]any{"to": "nobody@example.test"})
	t.Chdir(root)
	before := loginSnapshot(t, root, r.dir)
	if got := r.run(); got != cli.ExitOK {
		t.Fatalf("status = %d, want %d; stderr %q", got, cli.ExitOK, r.te.Stderr.String())
	}
	if after := loginSnapshot(t, root, r.dir); !reflect.DeepEqual(before, after) {
		t.Errorf("files changed:\nbefore %v\nafter  %v", before, after)
	}
	want := []string{http.MethodPost + " " + r.server.TokenURL()}
	if urls := r.transport.URLs(); !reflect.DeepEqual(urls, want) {
		t.Errorf("HTTP requests = %q, want %q", urls, want)
	}
}

// loginSnapshot records every entry under the roots: its mode, size,
// modification time and content.
func loginSnapshot(t *testing.T, roots ...string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	for _, root := range roots {
		fsys := os.DirFS(root)
		err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			var content []byte
			if d.Type().IsRegular() {
				if content, err = fs.ReadFile(fsys, p); err != nil {
					return err
				}
			}
			var b bytes.Buffer
			b.WriteString(info.Mode().String() + " " + info.ModTime().String() + " ")
			b.Write(content)
			snap[filepath.Join(root, p)] = b.String()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return snap
}
