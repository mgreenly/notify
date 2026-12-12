# D4-credentials

notify holds no secret itself. The client id, the client secret and the refresh token each come from a command the config names, and a new refresh token goes to another. Two packages carry this. `internal/proc` is the seam through which every external process starts: `Runner` runs an argv directly, with no shell, and tells three outcomes apart (it ran and exited 0, it could not be found, it exited otherwise). `proc.OSRunner` is the real one; tests inject a fake. `internal/credential` turns a runner's outcome into a credential or a diagnostic named after the config key, in the form the stories show.

A credential is the command's stdout less one trailing line break. Its stdout is read through a bound, `MaxBytes`; its stderr is kept only for quoting, through `diag.Head`; its stdout is never quoted. A credential command gets an empty stdin, so it never consumes the message body. The store command gets exactly the refresh token on its stdin, nothing added, and its stdout is discarded.

## REQUIREMENTS

- R-T7DT-JM6V: The package `internal/proc` MUST export `type Runner interface { Run(ctx context.Context, argv []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error }`.
- R-T8LP-XDXK: The package `internal/proc` MUST export `type OSRunner struct{}`, which implements `Runner`, `type NotFoundError struct { Program string }` and `type ExitError struct { Status string }`, each of the two error types implementing `error` with a pointer receiver.
- R-T9TM-B5O9: `OSRunner.Run` MUST start `argv[0]` with the arguments `argv[1:]` directly, without a shell, resolving a name without a slash through the process's `PATH`, with the process's environment and working directory, connecting the given `stdin`, `stdout` and `stderr`, and MUST return nil once it exits with status 0.
- R-TC9F-2P5N: When `argv[0]` cannot be found, `OSRunner.Run` MUST return a `*NotFoundError` whose `Program` is `argv[0]`.
- R-TDHB-GGWC: When the program exits with a non-zero status or is ended by a signal, `OSRunner.Run` MUST return an `*ExitError` whose `Status` is the exit's description in the form `exit status <n>` or `signal: <name>`.
- R-TEP7-U8N1: `(*NotFoundError).Error` MUST return `"<program>" not found`, the program in double quotes, and `(*ExitError).Error` MUST return `Status`.
- R-TFX4-80DQ: The package `internal/credential` MUST export `const MaxBytes = 65536`, `func Read(ctx context.Context, r proc.Runner, key string, argv []string) (string, error)` and `func Store(ctx context.Context, r proc.Runner, key string, argv []string, value string) error`, where `key` is the config key that names the command.
- R-TH50-LS4F: `Read` MUST run `argv` once through `r` with a stdin that yields no bytes, and on success MUST return the bytes the command wrote to stdout with one trailing `\n` or `\r\n` removed and nothing else removed.
- R-TICW-ZJV4: When the command exits 0 and the value after trimming is empty, `Read` MUST return a `*diag.Error` whose `Summary` is `<key> printed nothing` and whose `Detail` is empty.
- R-TJKT-DBLT: When the command exits 0 having written more than `MaxBytes` bytes to stdout, `Read` MUST return a `*diag.Error` whose `Summary` is `<key> printed more than 65536 bytes` and whose `Detail` is empty, and MUST NOT retain more than `MaxBytes + 1` bytes of that stdout.
- R-TKSP-R3CI: `Store` MUST run `argv` once through `r` with a stdin that yields exactly `value` and nothing else, MUST discard what the command writes to stdout, and MUST return nil when the command exits 0.
- R-TM0M-4V37: When the runner returns a `*proc.NotFoundError`, `Read` and `Store` MUST return a `*diag.Error` whose `Summary` is `<key> could not start: ` followed by that error's text, and whose `Detail` is empty.
- R-TN8I-IMTW: When the runner returns an error that is neither a `*proc.NotFoundError` nor a `*proc.ExitError`, `Read` and `Store` MUST return a `*diag.Error` whose `Summary` is `<key> could not start: ` followed by that error's text, and whose `Detail` is empty.
- R-TOGE-WEKL: When the runner returns a `*proc.ExitError`, `Read` and `Store` MUST return a `*diag.Error` whose `Summary` is `<key> failed: ` followed by its `Status`, whose `Detail` is what the command wrote to stderr as kept by a `diag.Head`, and whose `Quoted` is true.
- R-TPOB-A6BA: An error `Read` or `Store` returns MUST NOT include, in its `Summary` or its `Detail`, what the command wrote to stdout or the `value` given to `Store`, except where the command itself wrote those bytes to stderr.
- R-TQW7-NY1Z: In every outcome, `Read` and `Store` MUST NOT retain more than `diag.MaxQuoteBytes` bytes of what the command writes to stderr, `Read` MUST NOT retain more than `MaxBytes + 1` bytes of its stdout, and `Store` MUST NOT retain its stdout.
