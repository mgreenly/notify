// Package credential turns a configured command's outcome into a credential,
// or into a diagnostic named after the config key that names the command.
package credential

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/proc"
)

// MaxBytes is the most a credential command may print.
const MaxBytes = 65536

// Read runs argv through r with an empty stdin and returns what it printed,
// less one trailing line break. key is the config key that names the command.
func Read(ctx context.Context, r proc.Runner, key string, argv []string) (string, error) {
	var out capped
	var errOut diag.Head
	if err := r.Run(ctx, argv, bytes.NewReader(nil), &out, &errOut); err != nil {
		return "", failure(key, err, &errOut)
	}
	if len(out.buf) > MaxBytes {
		return "", &diag.Error{Summary: key + " printed more than " + strconv.Itoa(MaxBytes) + " bytes"}
	}
	value := string(out.buf)
	if v, ok := strings.CutSuffix(value, "\r\n"); ok {
		value = v
	} else {
		value = strings.TrimSuffix(value, "\n")
	}
	if value == "" {
		return "", &diag.Error{Summary: key + " printed nothing"}
	}
	return value, nil
}

// Store runs argv through r with value, and nothing else, on its stdin, and
// discards what it prints. key is the config key that names the command.
func Store(ctx context.Context, r proc.Runner, key string, argv []string, value string) error {
	var errOut diag.Head
	if err := r.Run(ctx, argv, strings.NewReader(value), io.Discard, &errOut); err != nil {
		return failure(key, err, &errOut)
	}
	return nil
}

// failure turns a runner's error into the diagnostic for key.
func failure(key string, err error, stderr *diag.Head) error {
	var ee *proc.ExitError
	if errors.As(err, &ee) {
		return &diag.Error{Summary: key + " failed: " + ee.Status, Detail: stderr.String(), Quoted: true}
	}
	return &diag.Error{Summary: key + " could not start: " + err.Error()}
}

// capped keeps the first MaxBytes+1 bytes written to it, enough to tell that
// more than MaxBytes were written, and discards the rest.
type capped struct {
	buf []byte
}

func (c *capped) Write(p []byte) (int, error) {
	if room := MaxBytes + 1 - len(c.buf); room > 0 {
		keep := p[:min(room, len(p))]
		if need := len(c.buf) + len(keep); need > cap(c.buf) {
			grown := make([]byte, len(c.buf), min(MaxBytes+1, max(2*cap(c.buf), need)))
			copy(grown, c.buf)
			c.buf = grown
		}
		c.buf = append(c.buf, keep...)
	}
	return len(p), nil
}
