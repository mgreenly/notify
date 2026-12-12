// Package proc is the seam through which notify starts every external
// process. A Runner runs an argv directly, with no shell, and tells three
// outcomes apart: it ran and exited 0 (nil), it could not be found
// (*NotFoundError), or it exited otherwise (*ExitError).
package proc

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"strconv"
	"syscall"
)

// Runner runs argv with the given standard streams and reports its outcome.
type Runner interface {
	Run(ctx context.Context, argv []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error
}

// OSRunner runs real processes.
type OSRunner struct{}

// NotFoundError reports that the program could not be found.
type NotFoundError struct {
	Program string
}

// Error returns the program, double quoted, followed by " not found".
func (e *NotFoundError) Error() string {
	return `"` + e.Program + `" not found`
}

// ExitError reports that the program exited with a non-zero status or was
// ended by a signal. Status is "exit status <n>" or "signal: <name>".
type ExitError struct {
	Status string
}

// Error returns Status.
func (e *ExitError) Error() string {
	return e.Status
}

var errEmptyArgv = errors.New("no command given")

// Run starts argv[0] with the arguments argv[1:], without a shell, resolving a
// name without a slash through PATH, with the process's environment and
// working directory, and waits for it to exit.
func (OSRunner) Run(ctx context.Context, argv []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	if len(argv) == 0 {
		return errEmptyArgv
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return &NotFoundError{Program: argv[0]}
		}
		return err
	}
	err := cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return &ExitError{Status: exitStatus(ee)}
	}
	return err
}

// signaled is the part of a platform's wait status that reports a signal.
type signaled interface {
	Signaled() bool
	Signal() syscall.Signal
}

func exitStatus(ee *exec.ExitError) string {
	if ws, ok := ee.Sys().(signaled); ok && ws.Signaled() {
		return "signal: " + ws.Signal().String()
	}
	return "exit status " + strconv.Itoa(ee.ExitCode())
}
