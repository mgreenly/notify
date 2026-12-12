// Package cli runs notify's command line against an Env, through which
// everything the program touches outside itself comes in.
package cli

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/proc"
	"github.com/mgreenly/notify/internal/version"
)

// Env is the world a run sees: the standard streams, the environment, the
// runner that starts credential commands, the HTTP client, the clock and the
// source of randomness.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	Runner proc.Runner
	HTTP   *http.Client
	Now    func() time.Time
	Rand   io.Reader
}

// Exit statuses.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// commands maps each command name to the function that runs it with the
// arguments after the name.
var commands = map[string]func(context.Context, []string, Env) int{
	"send":  runSend,
	"login": runLogin,
}

// Run runs the command line args, the arguments after the program name,
// against env and returns the exit status.
func Run(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 {
		return fail(env.Stderr, usageError("no command given"), ExitUsage)
	}
	first := args[0]
	if first == "--help" || first == "--version" {
		if len(args) > 1 {
			return fail(env.Stderr, usageError("unexpected argument '"+args[1]+"'"), ExitUsage)
		}
		out := Usage
		if first == "--version" {
			out = version.Version + "\n"
		}
		if _, err := io.WriteString(env.Stdout, out); err != nil {
			return fail(env.Stderr, err, ExitFailure)
		}
		return ExitOK
	}
	if run, ok := commands[first]; ok {
		return run(ctx, args[1:], env)
	}
	if strings.HasPrefix(first, "-") {
		return fail(env.Stderr, usageError("unknown flag '"+first+"'"), ExitUsage)
	}
	return fail(env.Stderr, usageError("unknown command '"+first+"'"), ExitUsage)
}

// usageError is a usage failure: summary, then the pointer to the help.
func usageError(summary string) error {
	return &diag.Error{Summary: summary, Detail: "see 'notify --help' for usage"}
}

// fail writes err to stderr in the diagnostic form and returns code.
func fail(stderr io.Writer, err error, code int) int {
	diag.Write(stderr, err)
	return code
}

// loadConfig finds the config through env.Getenv, loads it and checks it with
// require, returning the first error.
func loadConfig(env Env, require func(config.Config) error) (config.Config, error) {
	path, err := config.Path(env.Getenv)
	if err != nil {
		return config.Config{}, err
	}
	c, err := config.Load(path)
	if err != nil {
		return config.Config{}, err
	}
	if err := require(c); err != nil {
		return config.Config{}, err
	}
	return c, nil
}
