package cli_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mgreenly/notify/internal/body"
	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/credential"
	"github.com/mgreenly/notify/internal/gmail"
	"github.com/mgreenly/notify/internal/oauth"
	"github.com/mgreenly/notify/internal/proc"
)

// sendDelivered runs a send with args that must succeed and returns the
// message the Gmail endpoint received, decoded.
func sendDelivered(t *testing.T, args ...string) []byte {
	t.Helper()
	f := newSendFixture(t)
	if got := f.run(t, args...); got != cli.ExitOK {
		t.Fatalf("send %q = %d, want %d; stderr %q", args, got, cli.ExitOK, f.te.Stderr.String())
	}
	reqs := f.gmail.Requests()
	if len(reqs) != 1 {
		t.Fatalf("Gmail endpoint received %d requests, want 1", len(reqs))
	}
	return sendRaw(t, reqs[0].Body)
}

// R-VPMD-UN29: send reads its arguments left to right: --help prints
// SendUsage, --subject takes the next argument whatever it is,
// --subject=TEXT takes TEXT, a later subject replaces an earlier one, and the
// first other argument ends the reading with a usage error.
func TestSendReadsArguments(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"send", "--help"}, te.Env())
		if got != cli.ExitOK || te.Stdout.String() != cli.SendUsage || te.Stderr.Len() != 0 {
			t.Errorf("send --help = %d, stdout %q, stderr %q; want %d, SendUsage, nothing", got, te.Stdout, te.Stderr, cli.ExitOK)
		}
	})
	t.Run("help after a subject", func(t *testing.T) {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"send", "--subject", "hi", "--help"}, te.Env())
		if got != cli.ExitOK || te.Stdout.String() != cli.SendUsage || te.Stderr.Len() != 0 {
			t.Errorf("send --subject hi --help = %d, stdout %q, stderr %q; want %d, SendUsage, nothing", got, te.Stdout, te.Stderr, cli.ExitOK)
		}
	})
	subjects := []struct {
		name string
		args []string
		want string
	}{
		{"separate value", []string{"--subject", "Build done"}, "Build done"},
		{"value that looks like a flag", []string{"--subject", "--help"}, "--help"},
		{"value that is --subject", []string{"--subject", "--subject"}, "--subject"},
		{"equals form", []string{"--subject=Build done"}, "Build done"},
		{"equals form with equals in it", []string{"--subject=a=b"}, "a=b"},
		{"later replaces earlier", []string{"--subject", "first", "--subject=second"}, "second"},
		{"later separate replaces equals", []string{"--subject=first", "--subject", "second"}, "second"},
	}
	for _, c := range subjects {
		t.Run(c.name, func(t *testing.T) {
			raw := sendDelivered(t, c.args...)
			want := sendMessage(t, sendHeader(c.want), []byte("Build finished.\n"))
			if !bytes.Equal(raw, want) {
				t.Errorf("send %q sent\n%q\nwant the message with subject %q:\n%q", c.args, raw, c.want, want)
			}
		})
	}
	ends := []struct {
		name string
		args []string
		want string
	}{
		{"argument before help", []string{"stray", "--help"}, "notify: unexpected argument 'stray'\n\nsee 'notify --help' for usage\n"},
		{"flag before help", []string{"--subject", "a", "-v", "--help"}, "notify: unknown flag '-v'\n\nsee 'notify --help' for usage\n"},
		{"argument before subject", []string{"stray", "--subject", "a"}, "notify: unexpected argument 'stray'\n\nsee 'notify --help' for usage\n"},
	}
	for _, c := range ends {
		t.Run(c.name, func(t *testing.T) {
			te := newTestEnv(t)
			got := cli.Run(context.Background(), append([]string{"send"}, c.args...), te.Env())
			if got != cli.ExitUsage || te.Stderr.String() != c.want || te.Stdout.Len() != 0 {
				t.Errorf("send %q = %d, stdout %q, stderr %q; want %d, nothing, %q", c.args, got, te.Stdout, te.Stderr, cli.ExitUsage, c.want)
			}
		})
	}
}

// R-VQUA-8ESY: SendUsage names --subject.
func TestSendUsageNamesSubject(t *testing.T) {
	if !strings.Contains(cli.SendUsage, "--subject") {
		t.Errorf("SendUsage does not contain --subject:\n%s", cli.SendUsage)
	}
}

// sendUsageCase runs send with args against an env of fakes and checks the
// exit status and stderr.
func sendUsageCase(t *testing.T, args []string, want string) {
	t.Helper()
	te := newTestEnv(t)
	got := cli.Run(context.Background(), append([]string{"send"}, args...), te.Env())
	if got != cli.ExitUsage || te.Stderr.String() != want {
		t.Errorf("send %q = %d, stderr %q; want %d, %q", args, got, te.Stderr, cli.ExitUsage, want)
	}
}

// R-VS26-M6JN: an argument beginning with - that is none of send's flags is
// an unknown flag.
func TestSendUnknownFlag(t *testing.T) {
	for _, args := range [][]string{
		{"-s"},
		{"-"},
		{"--subjects"},
		{"--help=yes"},
		{"--subject", "a", "--verbose"},
		{"--subject=a", "-x", "b"},
	} {
		bad := args[slices.IndexFunc(args, func(a string) bool {
			return strings.HasPrefix(a, "-") && a != "--subject" && !strings.HasPrefix(a, "--subject=")
		})]
		sendUsageCase(t, args, "notify: unknown flag '"+bad+"'\n\nsee 'notify --help' for usage\n")
	}
}

// R-VUHZ-DQ11: a last --subject that is not itself a value needs a value.
func TestSendSubjectNeedsValue(t *testing.T) {
	const want = "notify: flag '--subject' needs a value\n\nsee 'notify --help' for usage\n"
	for _, args := range [][]string{
		{"--subject"},
		{"--subject", "a", "--subject"},
		{"--subject=a", "--subject"},
		{"--subject", "--subject", "--subject"},
	} {
		sendUsageCase(t, args, want)
	}
	t.Run("a --subject that is a value", func(t *testing.T) {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"send", "--subject", "--subject"}, te.Env())
		if got == cli.ExitUsage || te.Stderr.String() == want {
			t.Errorf("send --subject --subject = %d, stderr %q; the last --subject is a value", got, te.Stderr)
		}
	})
}

// R-VVPV-RHRQ: an argument not beginning with - that is not a subject is
// unexpected.
func TestSendUnexpectedArgument(t *testing.T) {
	for _, c := range []struct {
		args []string
		bad  string
	}{
		{[]string{"hello"}, "hello"},
		{[]string{"--subject", "a", "b"}, "b"},
		{[]string{"--subject=a", "b", "c"}, "b"},
		{[]string{""}, ""},
	} {
		sendUsageCase(t, c.args, "notify: unexpected argument '"+c.bad+"'\n\nsee 'notify --help' for usage\n")
	}
}

// R-VWXS-59IF: arguments with no subject and no usage error need --subject.
func TestSendNeedsSubject(t *testing.T) {
	sendUsageCase(t, nil, "notify: send needs --subject\n\nsee 'notify --help' for usage\n")
}

// R-VY5O-J194: a subject that is empty after trimming space is refused.
func TestSendEmptySubject(t *testing.T) {
	for _, subject := range []string{"", " ", "\t \u00a0", "\n", "\r\n "} {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"send", "--subject", subject}, te.Env())
		if got != cli.ExitFailure || te.Stderr.String() != "notify: the subject is empty\n" {
			t.Errorf("send --subject %q = %d, stderr %q; want %d, the subject is empty", subject, got, te.Stderr, cli.ExitFailure)
		}
	}
}

// R-VZDK-WSZT: a subject with text and a line break is refused.
func TestSendSubjectLineBreak(t *testing.T) {
	for _, subject := range []string{"a\nb", "a\rb", "done\r\n", "\nx"} {
		te := newTestEnv(t)
		got := cli.Run(context.Background(), []string{"send", "--subject=" + subject}, te.Env())
		if got != cli.ExitFailure || te.Stderr.String() != "notify: the subject contains a line break\n" {
			t.Errorf("send --subject=%q = %d, stderr %q; want %d, the subject contains a line break", subject, got, te.Stderr, cli.ExitFailure)
		}
	}
}

// R-W0LH-AKQI: the usage and subject checks touch nothing and come out the
// same whether or not a config exists.
func TestSendChecksBeforeConfig(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"--bogus"},
		{"stray"},
		{"--subject"},
		{},
		{"--subject", " "},
		{"--subject", "a\nb"},
	} {
		var outs [2]string
		var codes [2]int
		for i, withConfig := range []bool{false, true} {
			te := newTestEnv(t)
			if withConfig {
				sendWriteConfig(t, te.Vars, t.TempDir(), sendConfig("http://127.0.0.1:9/token", "http://127.0.0.1:9/send"))
			}
			codes[i] = cli.Run(context.Background(), append([]string{"send"}, args...), te.Env())
			outs[i] = te.Stdout.String() + "|" + te.Stderr.String()
			te.assertUntouched(t)
		}
		if codes[0] != codes[1] || outs[0] != outs[1] {
			t.Errorf("send %q: without config %d %q, with config %d %q; want the same", args, codes[0], outs[0], codes[1], outs[1])
		}
	}
}

// R-W1TD-OCH7: a config that cannot be found, loaded or used for send is
// reported as its error, before stdin, commands or HTTP.
func TestSendConfigFailure(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, f *sendFixture)
	}{
		{"no HOME", func(*testing.T, *sendFixture) {}},
		{"no file", func(t *testing.T, f *sendFixture) { f.te.Vars.vars["XDG_CONFIG_HOME"] = t.TempDir() }},
		{"bad file", func(t *testing.T, f *sendFixture) {
			f.cfg["gmail_endpoint"] = "ftp://example.com"
			f.writeConfig(t)
		}},
		{"lacks refresh_token_command", func(t *testing.T, f *sendFixture) {
			delete(f.cfg, "refresh_token_command")
			f.writeConfig(t)
		}},
		{"lacks to", func(t *testing.T, f *sendFixture) {
			delete(f.cfg, "to")
			f.writeConfig(t)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSendFixture(t)
			f.te.Runner = newFakeRunner(t)
			c.setup(t, f)
			want := sendRender(sendConfigError(f.te.Vars.vars))
			got := f.runOnly("--subject", "hi")
			if got != cli.ExitFailure || f.te.Stderr.String() != want {
				t.Errorf("send = %d, stderr %q; want %d, %q", got, f.te.Stderr, cli.ExitFailure, want)
			}
			if f.te.Stdin.WasRead() {
				t.Error("Stdin was read")
			}
			if calls := f.te.Runner.Calls(); len(calls) > 0 {
				t.Errorf("commands ran: %v", calls)
			}
			if urls := f.rec.URLs(); len(urls) > 0 {
				t.Errorf("HTTP requests were made: %q", urls)
			}
		})
	}
}

// sendConfigError returns the first error of config.Path, config.Load and
// RequireSend for the environment vars.
func sendConfigError(vars map[string]string) error {
	path, err := config.Path(func(k string) string { return vars[k] })
	if err != nil {
		return err
	}
	c, err := config.Load(path)
	if err != nil {
		return err
	}
	return c.RequireSend()
}

// R-W31A-247W: a short all-whitespace body is refused before any command or
// request.
func TestSendEmptyBody(t *testing.T) {
	for _, in := range []string{"", " ", " \t\r\n\u00a0\u2003", strings.Repeat(" ", body.PeekBytes), strings.Repeat("\n", body.PeekBytes-2) + "\u00a0"} {
		f := newSendFixture(t)
		f.te.Runner = newFakeRunner(t)
		f.te.Stdin = newStdin(in)
		got := f.run(t, "--subject", "hi")
		if got != cli.ExitFailure || f.te.Stderr.String() != "notify: the message body on stdin is empty\n" {
			t.Errorf("send with %d bytes of whitespace = %d, stderr %q; want %d, the body is empty", len(in), got, f.te.Stderr, cli.ExitFailure)
		}
		if calls := f.te.Runner.Calls(); len(calls) > 0 {
			t.Errorf("commands ran: %v", calls)
		}
		if urls := f.rec.URLs(); len(urls) > 0 {
			t.Errorf("HTTP requests were made: %q", urls)
		}
	}
}

// R-W496-FVYL: a long all-whitespace body is refused, and the Gmail
// endpoint never gets a whole request.
func TestSendLongEmptyBody(t *testing.T) {
	for _, n := range []int{body.PeekBytes + 1, 3*body.PeekBytes + 17} {
		f := newSendFixture(t)
		f.te.Stdin = newStdin(strings.Repeat(" \t\n", n/3) + strings.Repeat(" ", n%3))
		got := f.run(t, "--subject", "hi")
		if got != cli.ExitFailure || f.te.Stderr.String() != "notify: the message body on stdin is empty\n" {
			t.Errorf("send with %d bytes of whitespace = %d, stderr %q; want %d, the body is empty", n, got, f.te.Stderr, cli.ExitFailure)
		}
		if c := f.gmail.Complete(); c != 0 {
			t.Errorf("Gmail endpoint received %d complete requests, want 0", c)
		}
	}
}

// R-W5H2-TNPA: a failure reading stdin is reported as such, whether it comes
// before or after the body check, and the Gmail endpoint never gets a whole
// request.
func TestSendStdinFailure(t *testing.T) {
	readErr := errors.New("input/output error on fd 0")
	const want = "notify: cannot read the message body: input/output error on fd 0\n"
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"at once", nil},
		{"after whitespace", []byte("  \n")},
		{"after a short body", []byte("Build finished.\n")},
		{"after a long body", bytes.Repeat([]byte("Café build: 12 tests passed ✓\n"), 20000)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newSendFixture(t)
			f.te.Stdin = sendFailingStdin(c.data, readErr)
			if len(c.data) <= len("  \n") {
				f.te.Runner = newFakeRunner(t)
			}
			got := f.run(t, "--subject", "hi")
			if got != cli.ExitFailure || f.te.Stderr.String() != want {
				t.Errorf("send = %d, stderr %q; want %d, %q", got, f.te.Stderr, cli.ExitFailure, want)
			}
			if n := f.gmail.Complete(); n != 0 {
				t.Errorf("Gmail endpoint received %d complete requests, want 0", n)
			}
		})
	}
}

// R-W6OZ-7FFZ: the three credential commands run in order, each once and as
// credential.Read runs it; the first that fails is reported and stops the
// rest and every request.
func TestSendCredentialCommands(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		f := newSendFixture(t)
		if got := f.run(t, "--subject", "hi"); got != cli.ExitOK {
			t.Fatalf("send = %d, stderr %q", got, f.te.Stderr)
		}
		ref := newFakeRunner(t, sendCredsOK()...)
		for i, key := range sendCommandKeys {
			if _, err := credential.Read(context.Background(), ref, key, sendCommands[i]); err != nil {
				t.Fatal(err)
			}
		}
		calls, want := f.te.Runner.Calls(), ref.Calls()
		if len(calls) != len(want) {
			t.Fatalf("ran %v, want %v", calls, want)
		}
		for i := range want {
			if !slices.Equal(calls[i].Argv, want[i].Argv) || !bytes.Equal(calls[i].Stdin, want[i].Stdin) {
				t.Errorf("call %d ran %q with stdin %q, want %q with %q", i, calls[i].Argv, calls[i].Stdin, want[i].Argv, want[i].Stdin)
			}
		}
	})
	failures := []outcome{
		{Stderr: "vault is locked\nrun unlock first\n", Err: &proc.ExitError{Status: "exit status 3"}},
		{Err: &proc.NotFoundError{Program: "secret-cmd"}},
		{Stdout: "\n"},
	}
	for i := range sendCommandKeys {
		for _, bad := range failures {
			f := newSendFixture(t)
			script := slices.Concat(sendCredsOK()[:i], []outcome{bad})
			f.te.Runner = newFakeRunner(t, script...)
			_, wantErr := credential.Read(context.Background(), newFakeRunner(t, bad), sendCommandKeys[i], sendCommands[i])
			if wantErr == nil {
				t.Fatalf("reference outcome %+v did not fail", bad)
			}
			want := sendRender(wantErr)
			got := f.run(t, "--subject", "hi")
			if got != cli.ExitFailure || f.te.Stderr.String() != want {
				t.Errorf("%s failing: send = %d, stderr %q; want %d, %q", sendCommandKeys[i], got, f.te.Stderr, cli.ExitFailure, want)
			}
			if n := len(f.te.Runner.Calls()); n != i+1 {
				t.Errorf("%s failing: %d commands ran, want %d", sendCommandKeys[i], n, i+1)
			}
			if urls := f.rec.URLs(); len(urls) > 0 {
				t.Errorf("%s failing: HTTP requests were made: %q", sendCommandKeys[i], urls)
			}
		}
	}
}

// R-W7WV-L76O: the token endpoint receives one refresh grant as
// oauth.Refresh makes it with the three credentials; a refusal is reported
// and nothing goes to Gmail.
func TestSendRefreshGrant(t *testing.T) {
	t.Run("grant", func(t *testing.T) {
		f := newSendFixture(t)
		if got := f.run(t, "--subject", "hi"); got != cli.ExitOK {
			t.Fatalf("send = %d, stderr %q", got, f.te.Stderr)
		}
		ref := newSendServer(t, http.StatusOK, sendTokenAnswer)
		if _, err := oauth.Refresh(context.Background(), sendClient(t), ref.URL(sendTokenPath), sendClientID, sendClientSecret, sendRefreshToken); err != nil {
			t.Fatal(err)
		}
		got, want := f.token.Requests(), ref.Requests()
		if len(got) != 1 {
			t.Fatalf("token endpoint received %d requests, want 1", len(got))
		}
		g, w := got[0], want[0]
		if g.Method != w.Method || g.Path != w.Path || g.Header.Get("Content-Type") != w.Header.Get("Content-Type") || !bytes.Equal(g.Body, w.Body) {
			t.Errorf("token request %s %s %q %q, want %s %s %q %q", g.Method, g.Path, g.Header.Get("Content-Type"), g.Body, w.Method, w.Path, w.Header.Get("Content-Type"), w.Body)
		}
	})
	for _, c := range []struct {
		name   string
		status int
		answer string
	}{
		{"refused", http.StatusBadRequest, "{\n  \"error\": \"invalid_grant\",\n  \"error_description\": \"Token has been expired or revoked.\"\n}"},
		{"no token", http.StatusOK, `{"token_type":"Bearer"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newSendFixture(t)
			f.token.Status, f.token.Answer = c.status, c.answer
			ref := newSendServer(t, c.status, c.answer)
			_, wantErr := oauth.Refresh(context.Background(), sendClient(t), ref.URL(sendTokenPath), sendClientID, sendClientSecret, sendRefreshToken)
			if wantErr == nil {
				t.Fatal("reference refresh did not fail")
			}
			ref.srv.Close()
			// The diagnostic may name the endpoint; the run's endpoint is
			// another server, so render against its URL.
			want := strings.ReplaceAll(sendRender(wantErr), ref.srv.URL, f.token.srv.URL)
			got := f.run(t, "--subject", "hi")
			if got != cli.ExitFailure || f.te.Stderr.String() != want {
				t.Errorf("send = %d, stderr %q; want %d, %q", got, f.te.Stderr, cli.ExitFailure, want)
			}
			if reqs := f.gmail.Requests(); len(reqs) > 0 {
				t.Errorf("Gmail endpoint received %d requests, want 0", len(reqs))
			}
		})
	}
}

// R-W94R-YYXD: the Gmail endpoint receives one request as gmail.Send makes
// it, bearing the access token, carrying the message message.Write writes
// for the subject as given, the clock and exactly the bytes on stdin.
func TestSendGmailRequest(t *testing.T) {
	long := strings.Repeat("Café build: 12 tests passed ✓, 0 failed — résumé attached to ticket №42.\r\n", 4000)
	for _, c := range []struct {
		name     string
		subject  string
		fromName bool
		in       string
	}{
		{"short", "Build done", true, "Build finished.\n"},
		{"no sender name", "Build done", false, "Build finished.\n"},
		{"non-ASCII, long", "Build done — café ✓", true, long},
		{"leading whitespace past the peek", "  spaced  ", true, strings.Repeat(" ", body.PeekBytes+10) + "x\n\n"},
		{"no final line break", "x", true, "\x00binary\xffbytes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newSendFixture(t)
			h := sendHeader(c.subject)
			if !c.fromName {
				delete(f.cfg, "from_name")
				h.FromName = ""
			}
			f.te.Stdin = newStdin(c.in)
			if got := f.run(t, "--subject", c.subject); got != cli.ExitOK {
				t.Fatalf("send = %d, stderr %q", got, f.te.Stderr)
			}
			msg := sendMessage(t, h, []byte(c.in))
			ref := newSendServer(t, http.StatusOK, "{}")
			if err := gmail.Send(context.Background(), sendClient(t), ref.URL(sendGmailPath), sendAccessToken, bytes.NewReader(msg)); err != nil {
				t.Fatal(err)
			}
			got, want := f.gmail.Requests(), ref.Requests()
			if len(got) != 1 {
				t.Fatalf("Gmail endpoint received %d requests, want 1", len(got))
			}
			g, w := got[0], want[0]
			if g.Method != w.Method || g.Path != w.Path || g.Header.Get("Content-Type") != w.Header.Get("Content-Type") {
				t.Errorf("Gmail request %s %s %q, want %s %s %q", g.Method, g.Path, g.Header.Get("Content-Type"), w.Method, w.Path, w.Header.Get("Content-Type"))
			}
			if auth := g.Header.Get("Authorization"); auth != "Bearer "+sendAccessToken || auth != w.Header.Get("Authorization") {
				t.Errorf("Authorization %q, want the access token as gmail.Send bears it", auth)
			}
			if !bytes.Equal(sendRaw(t, g.Body), msg) {
				t.Errorf("message sent differs from message.Write's for the header and stdin")
			}
			if !bytes.Equal(g.Body, w.Body) {
				t.Errorf("request body differs from gmail.Send's")
			}
		})
	}
}

// R-WACO-CQO2: a Gmail refusal, or a failure to reach Gmail, is reported as
// gmail.Send's error.
func TestSendGmailFailure(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		answer string
	}{
		{"forbidden", http.StatusForbidden, "{\n  \"error\": {\n    \"code\": 403,\n    \"message\": \"Insufficient Permission\"\n  }\n}\n"},
		{"server error", http.StatusInternalServerError, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newSendFixture(t)
			f.gmail.Status, f.gmail.Answer = c.status, c.answer
			ref := newSendServer(t, c.status, c.answer)
			wantErr := gmail.Send(context.Background(), sendClient(t), ref.URL(sendGmailPath), sendAccessToken, strings.NewReader("m"))
			if wantErr == nil {
				t.Fatal("reference send did not fail")
			}
			want := strings.ReplaceAll(sendRender(wantErr), ref.srv.URL, f.gmail.srv.URL)
			got := f.run(t, "--subject", "hi")
			if got != cli.ExitFailure || f.te.Stderr.String() != want {
				t.Errorf("send = %d, stderr %q; want %d, %q", got, f.te.Stderr, cli.ExitFailure, want)
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		f := newSendFixture(t)
		down := newSendServer(t, http.StatusOK, "")
		url := down.URL(sendGmailPath)
		down.srv.Close()
		f.cfg["gmail_endpoint"] = url
		wantErr := gmail.Send(context.Background(), sendClient(t), url, sendAccessToken, strings.NewReader("m"))
		if wantErr == nil {
			t.Fatal("reference send did not fail")
		}
		want := sendRender(wantErr)
		got := f.run(t, "--subject", "hi")
		if got != cli.ExitFailure || f.te.Stderr.String() != want {
			t.Errorf("send = %d, stderr %q; want %d, %q", got, f.te.Stderr, cli.ExitFailure, want)
		}
	})
}

// R-WBKK-QIER: a 2xx answer from Gmail is success, silently.
func TestSendSuccess(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusAccepted, http.StatusNoContent} {
		f := newSendFixture(t)
		f.gmail.Status = status
		got := f.run(t, "--subject", "hi")
		if got != cli.ExitOK || f.te.Stdout.Len() != 0 || f.te.Stderr.Len() != 0 {
			t.Errorf("Gmail answering %d: send = %d, stdout %q, stderr %q; want %d and nothing", status, got, f.te.Stdout, f.te.Stderr, cli.ExitOK)
		}
	}
}

// R-WE0D-I1W5: a successful send makes one request to the token endpoint,
// one to the Gmail endpoint and no other.
func TestSendRequestsOnSuccess(t *testing.T) {
	f := newSendFixture(t)
	if got := f.run(t, "--subject", "hi"); got != cli.ExitOK {
		t.Fatalf("send = %d, stderr %q", got, f.te.Stderr)
	}
	got := f.rec.URLs()
	slices.Sort(got)
	want := []string{f.token.URL(sendTokenPath), f.gmail.URL(sendGmailPath)}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("requests made to %q, want %q", got, want)
	}
}

// sendOutcomes are send runs ending every way it can: each sets up the
// fixture and returns the arguments.
var sendOutcomes = []struct {
	name  string
	setup func(t *testing.T, f *sendFixture) []string
}{
	{"success", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		return []string{"--subject", "hi"}
	}},
	{"help", func(*testing.T, *sendFixture) []string { return []string{"--help"} }},
	{"unknown flag", func(*testing.T, *sendFixture) []string { return []string{"--bogus"} }},
	{"unexpected argument", func(*testing.T, *sendFixture) []string { return []string{"stray"} }},
	{"subject needs a value", func(*testing.T, *sendFixture) []string { return []string{"--subject"} }},
	{"no subject", func(*testing.T, *sendFixture) []string { return nil }},
	{"empty subject", func(*testing.T, *sendFixture) []string { return []string{"--subject", " "} }},
	{"subject with a line break", func(*testing.T, *sendFixture) []string { return []string{"--subject", "a\nb"} }},
	{"no config", func(*testing.T, *sendFixture) []string { return []string{"--subject", "hi"} }},
	{"empty body", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.te.Stdin = newStdin(" \n")
		return []string{"--subject", "hi"}
	}},
	{"long empty body", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.te.Stdin = newStdin(strings.Repeat(" ", body.PeekBytes+1))
		return []string{"--subject", "hi"}
	}},
	{"stdin fails", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.te.Stdin = sendFailingStdin([]byte("partial body"), errors.New("broken pipe"))
		return []string{"--subject", "hi"}
	}},
	{"credential command fails", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.te.Runner = newFakeRunner(t, outcome{Stdout: sendClientID + "\n"}, outcome{Stderr: "locked\n", Err: &proc.ExitError{Status: "exit status 1"}})
		return []string{"--subject", "hi"}
	}},
	{"token refused", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.token.Status, f.token.Answer = http.StatusUnauthorized, `{"error":"invalid_client"}`
		return []string{"--subject", "hi"}
	}},
	{"Gmail refuses", func(t *testing.T, f *sendFixture) []string {
		f.writeConfig(t)
		f.gmail.Status, f.gmail.Answer = http.StatusForbidden, "denied\n"
		return []string{"--subject", "hi"}
	}},
	{"Gmail unreachable", func(t *testing.T, f *sendFixture) []string {
		f.gmail.srv.Close()
		f.writeConfig(t)
		return []string{"--subject", "hi"}
	}},
}

// R-WF89-VTMU: every failed or misused send leaves stdout empty.
func TestSendFailureStdoutEmpty(t *testing.T) {
	for _, o := range sendOutcomes {
		t.Run(o.name, func(t *testing.T) {
			f := newSendFixture(t)
			got := f.runOnly(o.setup(t, f)...)
			if got != cli.ExitFailure && got != cli.ExitUsage {
				return
			}
			if f.te.Stdout.Len() != 0 {
				t.Errorf("send = %d with stdout %q, want nothing on stdout", got, f.te.Stdout)
			}
		})
	}
}

// R-WGG6-9LDJ: no outcome of send prints a credential or the access token.
func TestSendPrintsNoSecret(t *testing.T) {
	for _, o := range sendOutcomes {
		t.Run(o.name, func(t *testing.T) {
			f := newSendFixture(t)
			f.runOnly(o.setup(t, f)...)
			out := f.te.Stdout.String() + f.te.Stderr.String()
			for _, secret := range []string{sendClientID, sendClientSecret, sendRefreshToken, sendAccessToken} {
				if strings.Contains(out, secret) {
					t.Errorf("output holds %q:\n%s", secret, out)
				}
			}
		})
	}
}

// sendSnapshot returns every entry under root with its mode, and a hash of
// each file's contents.
func sendSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := info.Mode().String() + " " + info.ModTime().String()
		if d.Type().IsRegular() {
			data, err := fs.ReadFile(fsys, path)
			if err != nil {
				return err
			}
			entry += fmt.Sprintf(" %x", sha256.Sum256(data))
		}
		snap[path] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// R-WHO2-ND48: send creates and changes no file, in its home, its config
// directory or its working directory.
func TestSendWritesNoFile(t *testing.T) {
	for _, o := range sendOutcomes {
		t.Run(o.name, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "home")
			work := filepath.Join(root, "work")
			for _, d := range []string{home, work} {
				if err := os.MkdirAll(d, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(work)
			f := newSendFixture(t)
			args := o.setup(t, f)
			if _, ok := f.te.Vars.vars["XDG_CONFIG_HOME"]; ok {
				// Move the config under root, where the snapshot sees it.
				sendWriteConfig(t, f.te.Vars, filepath.Join(root, "xdg"), f.cfg)
			}
			f.te.Vars.vars["HOME"] = home
			before := sendSnapshot(t, root)
			f.runOnly(args...)
			after := sendSnapshot(t, root)
			if len(before) != len(after) {
				t.Errorf("entries before %d, after %d", len(before), len(after))
			}
			for path, b := range before {
				if after[path] != b {
					t.Errorf("%s changed", path)
				}
			}
			for path := range after {
				if _, ok := before[path]; !ok {
					t.Errorf("%s was created", path)
				}
			}
		})
	}
}
