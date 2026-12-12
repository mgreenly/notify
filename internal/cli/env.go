package cli

import (
	"crypto/rand"
	"os"
	"time"

	"github.com/mgreenly/notify/internal/proc"
)

// DefaultEnv returns the real world: the process's standard streams and
// environment, real processes, an HTTP client bounded by HTTPTimeout, the
// system clock and crypto/rand.
func DefaultEnv() Env {
	return Env{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getenv: os.Getenv,
		Runner: proc.OSRunner{},
		HTTP:   NewHTTPClient(HTTPTimeout),
		Now:    time.Now,
		Rand:   rand.Reader,
	}
}
