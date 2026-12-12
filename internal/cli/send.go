package cli

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/mgreenly/notify/internal/body"
	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/credential"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/gmail"
	"github.com/mgreenly/notify/internal/message"
	"github.com/mgreenly/notify/internal/oauth"
)

// runSend runs the send command: it checks the arguments, the subject, the
// config and the body, reads the three credentials, trades the refresh token
// for an access token and streams the message from stdin into the Gmail
// request.
func runSend(ctx context.Context, args []string, env Env) int {
	subject, given, code, done := sendArgs(args, env)
	if done {
		return code
	}
	if !given {
		return fail(env.Stderr, usageError("send needs --subject"), ExitUsage)
	}
	if strings.TrimSpace(subject) == "" {
		return fail(env.Stderr, &diag.Error{Summary: "the subject is empty"}, ExitFailure)
	}
	if strings.ContainsAny(subject, "\r\n") {
		return fail(env.Stderr, &diag.Error{Summary: "the subject contains a line break"}, ExitFailure)
	}

	c, err := loadConfig(env, config.Config.RequireSend)
	if err != nil {
		return fail(env.Stderr, err, ExitFailure)
	}

	content, err := body.Check(sendStdin{r: env.Stdin})
	if err != nil {
		return fail(env.Stderr, sendBodyFailure(err), ExitFailure)
	}

	creds := make([]string, 0, 3)
	for _, cmd := range []struct {
		key  string
		argv []string
	}{
		{"client_id_command", c.ClientIDCommand},
		{"client_secret_command", c.ClientSecretCommand},
		{"refresh_token_command", c.RefreshTokenCommand},
	} {
		v, err := credential.Read(ctx, env.Runner, cmd.key, cmd.argv)
		if err != nil {
			return fail(env.Stderr, err, ExitFailure)
		}
		creds = append(creds, v)
	}

	token, err := oauth.Refresh(ctx, env.HTTP, c.TokenEndpoint, creds[0], creds[1], creds[2])
	if err != nil {
		return fail(env.Stderr, err, ExitFailure)
	}

	h := message.Header{From: c.From, FromName: c.FromName, To: c.To, Subject: subject, Date: env.Now()}
	pr, pw := io.Pipe()
	written := make(chan struct{})
	go func() {
		defer close(written)
		_ = pw.CloseWithError(message.Write(pw, h, content))
	}()
	err = gmail.Send(ctx, env.HTTP, c.GmailEndpoint, token, pr)
	_ = pr.CloseWithError(io.ErrClosedPipe)
	<-written
	if err != nil {
		return fail(env.Stderr, sendBodyFailure(err), ExitFailure)
	}
	return ExitOK
}

// sendArgs reads send's arguments left to right. It returns the subject and
// whether one was given; when done is true the run is over with code.
func sendArgs(args []string, env Env) (subject string, given bool, code int, done bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help":
			if _, err := io.WriteString(env.Stdout, SendUsage); err != nil {
				return "", false, fail(env.Stderr, err, ExitFailure), true
			}
			return "", false, ExitOK, true
		case arg == "--subject":
			if i+1 == len(args) {
				return "", false, fail(env.Stderr, usageError("flag '--subject' needs a value"), ExitUsage), true
			}
			i++
			subject, given = args[i], true
		case strings.HasPrefix(arg, "--subject="):
			subject, given = strings.TrimPrefix(arg, "--subject="), true
		case strings.HasPrefix(arg, "-"):
			return "", false, fail(env.Stderr, usageError("unknown flag '"+arg+"'"), ExitUsage), true
		default:
			return "", false, fail(env.Stderr, usageError("unexpected argument '"+arg+"'"), ExitUsage), true
		}
	}
	return subject, given, ExitOK, false
}

// sendBodyFailure turns a failure that may have come from reading stdin into
// the diagnostic send reports: an empty body, a stdin read failure, or err
// itself.
func sendBodyFailure(err error) error {
	if errors.Is(err, body.ErrEmpty) {
		return body.ErrEmpty
	}
	var se *sendStdinError
	if errors.As(err, &se) {
		return &diag.Error{Summary: "cannot read the message body: " + se.err.Error()}
	}
	return err
}

// sendStdin wraps stdin so that a failure reading it can be told apart from a
// transport failure after body, message and gmail have wrapped it.
type sendStdin struct {
	r io.Reader
}

func (s sendStdin) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, &sendStdinError{err: err}
	}
	return n, err
}

// sendStdinError is a failure reading stdin.
type sendStdinError struct {
	err error
}

func (e *sendStdinError) Error() string { return e.err.Error() }

func (e *sendStdinError) Unwrap() error { return e.err }
