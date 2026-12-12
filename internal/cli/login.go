package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/credential"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/oauth"
)

// MaxPasteBytes is the longest pasted address login accepts.
const MaxPasteBytes = 65536

// The lines login prints.
const (
	loginInstruction = "Open this address in a browser and sign in as the sending account:\n"
	loginPrompt      = "Paste the address the browser ended on:\n"
	loginStored      = "The new refresh token was stored.\n"
)

// runLogin runs the login command: it signs the sending account in through
// the browser and stores the new refresh token.
func runLogin(ctx context.Context, args []string, env Env) int {
	for _, a := range args {
		switch {
		case a == "--help":
			if _, err := io.WriteString(env.Stdout, LoginUsage); err != nil {
				return fail(env.Stderr, err, ExitFailure)
			}
			return ExitOK
		case strings.HasPrefix(a, "-"):
			return fail(env.Stderr, usageError("unknown flag '"+a+"'"), ExitUsage)
		default:
			return fail(env.Stderr, usageError("unexpected argument '"+a+"'"), ExitUsage)
		}
	}
	if err := login(ctx, env); err != nil {
		return fail(env.Stderr, err, ExitFailure)
	}
	return ExitOK
}

// login runs the sign-in once the arguments are settled.
func login(ctx context.Context, env Env) error {
	c, err := loadConfig(env, config.Config.RequireLogin)
	if err != nil {
		return err
	}
	clientID, err := credential.Read(ctx, env.Runner, "client_id_command", c.ClientIDCommand)
	if err != nil {
		return err
	}
	clientSecret, err := credential.Read(ctx, env.Runner, "client_secret_command", c.ClientSecretCommand)
	if err != nil {
		return err
	}
	state, err := oauth.NewState(env.Rand)
	if err != nil {
		return err
	}
	verifier, err := oauth.NewVerifier(env.Rand)
	if err != nil {
		return err
	}
	consent, err := oauth.ConsentURL(c.ConsentEndpoint, clientID, state, oauth.Challenge(verifier))
	if err != nil {
		return err
	}
	if _, err := io.WriteString(env.Stdout, loginInstruction+consent+"\n"+loginPrompt); err != nil {
		return err
	}
	pasted, err := loginReadLine(env.Stdin)
	if err != nil {
		return err
	}
	code, err := oauth.ParseRedirect(pasted, state)
	if err != nil {
		return err
	}
	token, err := oauth.Exchange(ctx, env.HTTP, c.TokenEndpoint, clientID, clientSecret, code, verifier)
	if err != nil {
		return err
	}
	if err := credential.Store(ctx, env.Runner, "store_refresh_token_command", c.StoreRefreshTokenCommand, token); err != nil {
		return err
	}
	_, err = io.WriteString(env.Stdout, loginStored)
	return err
}

// loginReadLine reads one line from r: the bytes before the first "\n" or
// before end of input, less one trailing "\r". It reads no more than
// MaxPasteBytes+2 bytes of r, with no buffering beyond them.
func loginReadLine(r io.Reader) (string, error) {
	tooLong := &diag.Error{Summary: "the pasted address is too long"}
	buf := make([]byte, MaxPasteBytes+1)
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		if i := bytes.IndexByte(buf[n:n+m], '\n'); i >= 0 {
			return loginLine(buf[:n+i])
		}
		n += m
		if errors.Is(err, io.EOF) {
			return loginLine(buf[:n])
		}
		if err != nil {
			return "", &diag.Error{Summary: "cannot read the pasted address: " + err.Error()}
		}
	}
	// The buffer is full with no line break. Only a line of MaxPasteBytes
	// bytes followed by "\r" and then "\n" or end of input still fits.
	if buf[n-1] != '\r' {
		return "", tooLong
	}
	var one [1]byte
	for {
		m, err := r.Read(one[:])
		if m == 1 {
			if one[0] == '\n' {
				return loginLine(buf[:n])
			}
			return "", tooLong
		}
		if errors.Is(err, io.EOF) {
			return loginLine(buf[:n])
		}
		if err != nil {
			return "", &diag.Error{Summary: "cannot read the pasted address: " + err.Error()}
		}
	}
}

// loginLine returns raw less one trailing "\r", or the too-long failure.
func loginLine(raw []byte) (string, error) {
	line := bytes.TrimSuffix(raw, []byte("\r"))
	if len(line) > MaxPasteBytes {
		return "", &diag.Error{Summary: "the pasted address is too long"}
	}
	return string(line), nil
}
