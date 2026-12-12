package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/proc"
)

// runMainVar, when set to 1, makes the test binary run main instead of the
// tests, so a test can run the program as a process.
const runMainVar = "NOTIFY_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainVar) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// R-RDJ8-W05D: the binary exits with the status cli.Run returns for its
// arguments and cli.DefaultEnv().
func TestExitStatusIsRunStatus(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--version"},
		{"--help"},
		{},
		{"bogus"},
		{"--version", "extra"},
		{"send", "--subject", "hello"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", home)
			t.Chdir(home)

			env := cli.DefaultEnv()
			env.Stdin = strings.NewReader("")
			env.Stdout = &bytes.Buffer{}
			env.Stderr = &bytes.Buffer{}
			want := cli.Run(context.Background(), args, env)

			t.Setenv(runMainVar, "1")
			err := proc.OSRunner{}.Run(context.Background(), append([]string{self}, args...), strings.NewReader(""), io.Discard, io.Discard)
			var ee *proc.ExitError
			switch {
			case err == nil:
				if want != cli.ExitOK {
					t.Errorf("binary exited 0, cli.Run returned %d", want)
				}
			case errors.As(err, &ee):
				if ee.Status != "exit status "+strconv.Itoa(want) {
					t.Errorf("binary ended with %q, cli.Run returned %d", ee.Status, want)
				}
			default:
				t.Fatalf("running the binary: %v", err)
			}
		})
	}
}
