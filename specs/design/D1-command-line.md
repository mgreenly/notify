# D1-command-line

notify is one binary, `cmd/notify`, whose `main` hands its arguments and the real world to `internal/cli`. Everything the program touches outside itself comes in through `cli.Env`: the three standard streams, the environment, the runner that starts credential commands, the HTTP client, the clock and the source of randomness. Tests build an `Env` with fakes and call `cli.Run`; the binary builds one with `cli.DefaultEnv`. This document owns that frame: the env, the exit statuses, the top-level grammar (the bootstrap stories), the version, the help texts and the HTTP client's time bounds. The `send` and `login` commands are D7 and D8.

The version is a constant in `internal/version`. The release workflow builds `./cmd/notify` with no linker flags and compares `notify --version` with the tag, so the source constant is the only place the version lives; releasing sets it. No requirement names its value.

The help texts are copy: the source holds them, requirements say only when each is printed and which contract names it must mention.

HTTP calls are bounded in time without bounding the upload: the body of `send` is streamed from stdin, which may be a slow pipe, so the client has no whole-exchange timeout. Instead the TLS handshake, the wait for response headers once the request is written, and every stall while reading a response are each bounded by `HTTPTimeout`. The stall bound sits in `cli.Transport`, a round tripper that wraps each response body, because a read deadline on the connection would also fire while a slow upload is still being written.

There is no live test (`*_live_test.go`). The program takes its credentials from configured commands, not from the environment a live test reads, so the one real end-to-end send is run by hand with the installed binary after a release.

## REQUIREMENTS

- R-R2K5-G2H4: The package `internal/version` MUST export `const Version string`, the version the program declares. Its value is release data set when releasing, and no requirement or test names it.
- R-R3S1-TU7T: The package `internal/cli` MUST export `type Env struct { Stdin io.Reader; Stdout io.Writer; Stderr io.Writer; Getenv func(string) string; Runner proc.Runner; HTTP *http.Client; Now func() time.Time; Rand io.Reader }`, where `proc.Runner` is D4's.
- R-R4ZY-7LYI: The package `internal/cli` MUST export `func Run(ctx context.Context, args []string, env Env) int`, which runs the command line `args` (the arguments after the program name) against `env` and returns the exit status.
- R-R67U-LDP7: The package `internal/cli` MUST export `const ExitOK = 0`, `const ExitFailure = 1` and `const ExitUsage = 2`.
- R-R7FQ-Z5FW: The package `internal/cli` MUST export the copy constants `const Usage string`, `const SendUsage string` and `const LoginUsage string`, declared here without values.
- R-R8NN-CX6L: The package `internal/cli` MUST export `const HTTPTimeout time.Duration = 60 * time.Second`, `func NewHTTPClient(timeout time.Duration) *http.Client`, and `type Transport struct { Base http.RoundTripper; Timeout time.Duration }`, which implements `http.RoundTripper`.
- R-R9VJ-QOXA: The package `internal/cli` MUST export `func DefaultEnv() Env`.
- R-RCBC-I8EO: `DefaultEnv` MUST return an `Env` whose `Stdin`, `Stdout` and `Stderr` are `os.Stdin`, `os.Stdout` and `os.Stderr`, whose `Runner` is `proc.OSRunner{}`, whose `Rand` is `crypto/rand.Reader`, whose `Getenv` and `Now` are non-nil, and whose `HTTP` is a client as `NewHTTPClient(HTTPTimeout)` returns it.
- R-RDJ8-W05D: The binary built from `./cmd/notify` MUST exit with the status `cli.Run` returns for `os.Args[1:]` and `cli.DefaultEnv()`.
- R-RER5-9RW2: `Run` with the arguments `--version` MUST write `version.Version` followed by one `\n` to `Stdout` and nothing else, write nothing to `Stderr`, and return `ExitOK`.
- R-RFZ1-NJMR: `Run` with the arguments `--help` MUST write `Usage` to `Stdout`, write nothing to `Stderr`, and return `ExitOK`.
- R-RH6Y-1BDG: `Usage` MUST contain the strings `send`, `login`, `--help` and `--version`.
- R-RIEU-F345: `Run` with no arguments MUST write `notify: no command given\n\nsee 'notify --help' for usage\n` to `Stderr`, write nothing to `Stdout`, and return `ExitUsage`.
- R-RJMQ-SUUU: `Run` whose first argument does not begin with `-` and is neither `send` nor `login` MUST write `notify: unknown command '<arg>'\n\nsee 'notify --help' for usage\n` to `Stderr`, where `<arg>` is that argument, write nothing to `Stdout`, and return `ExitUsage`.
- R-RKUN-6MLJ: `Run` whose first argument begins with `-` and is neither `--help` nor `--version` MUST write `notify: unknown flag '<arg>'\n\nsee 'notify --help' for usage\n` to `Stderr`, where `<arg>` is that argument, write nothing to `Stdout`, and return `ExitUsage`.
- R-RM2J-KEC8: `Run` whose first argument is `--help` or `--version` and which has a second argument MUST write `notify: unexpected argument '<arg>'\n\nsee 'notify --help' for usage\n` to `Stderr`, where `<arg>` is the second argument, write nothing to `Stdout`, and return `ExitUsage`.
- R-RNAF-Y62X: `Run` MUST answer `--version`, `--help` and every usage error without calling `Getenv`, reading `Stdin`, starting a command through `Runner` or making an HTTP request.
- R-ROIC-BXTM: Every failure `Run` reports MUST be written to `Stderr` as a first line beginning `notify: `; when the failure has detail, the first line MUST be followed by one empty line and then the detail, in the form D2's `diag.Write` produces.
- R-RPQ8-PPKB: The client `NewHTTPClient(d)` returns MUST have a `Timeout` of zero and a `Transport` that is a `*Transport` whose `Timeout` is `d` and whose `Base` is an `*http.Transport` whose `TLSHandshakeTimeout` and `ResponseHeaderTimeout` are `d`.
- R-RQY5-3HB0: A request made through a `*Transport` with `Timeout` `d`, whose body stops for longer than `d` before it is complete, MUST still succeed when the server then reads the rest and answers.
- R-RS61-H91P: A response read through a `*Transport` with `Timeout` `d`, from a server that sends its headers and then stops sending the body without closing the connection, MUST fail with a read error once no body bytes have arrived for `d`.
- R-RULU-8SJ3: A request made with the client `NewHTTPClient(d)` returns, to a server that reads the whole request and never answers, MUST fail once the response headers have not arrived `d` after the request was written.
