# notify

notify sends a person a message by email, from an account set aside for the agents that send it, so that the person can have their phone alert them to those messages and to nothing else. It sends and nothing more: it never reads mail.

It is a command-line program with stories, built with the spec-driven process. The contract is `specs/design/`; this file restates none of it.

## Layout

- `specs/` is the contract: `stories/` and `design/`.
- `cmd/notify` is the binary. `internal/` is everything else, one package per concern.
- The build run writes the Go source, the tests, `go.mod` and `go.sum`. `Makefile`, `.golangci.yml`, `.goreleaser.yaml`, `install.sh`, `.github/`, `README.md`, `LICENSE` and this file are its inputs and read-only to it. See the `spec` and `build-spec` skills.

## How work is done

The code is derived from `specs/`; a hand-written source file desynchronizes the tree from the design. All code work goes through the spec-driven process: a brief is carried by the `deliver` skill through stories, design, build and the finish line it declares. Only the user starts a build run, directly or through a delivery.

Stories and designs are working material, not a constraint. Only the build run and the audit treat them as read-only. Never cite a requirement as a reason something cannot be done: it is a decision that can be unmade, so argue for or against it on its merits. Changing one costs a re-minted id.

## Toolchain

- Go 1.26 or later.
- `golangci-lint` v2, configured by `.golangci.yml` here.
- GNU `make`, for the developer targets; no gate runs through it.
- The modules `go.mod` requires, in the module cache. Today it requires none: the program uses the standard library only, so there is no `go.sum`, and the gates run offline. A module added later brings a committed `go.sum`.

Prefer the standard library, then a widely used public module. Adding one is a decision: the user's, or a delivery's, recorded with its reason. The binary is built with `CGO_ENABLED=0`, so a module that needs cgo cannot be used.

## Test files

The test files are every `*_test.go` under `cmd/` and `internal/`. The canonical gap greps them for ids:

```
grep -rhoE 'R-[A-Z0-9]{4}-[A-Z0-9]{4}' --include='*_test.go' cmd internal | sort -u
```

## Test discipline

These rules govern everything `go test ./...` runs. Tests are offline (loopback only, no real credentials), deterministic (time, randomness and environment are injected; nothing sleeps to wait), bind no fixed port (`127.0.0.1:0` or a Unix socket in a temporary directory), and touch only their own temporary directory, never the developer's home, config or real state. Every external process the program starts comes in through a seam the design defines, and tests inject a fake.

## Live tests

A live test is the only kind that reaches an external service. It is a `*_live_test.go` file behind `//go:build live` with `TestLive*` functions, which `go test ./...` never runs and `make live` runs as `go test -tags live -count=1 -run '^TestLive' ./...`. It proves lightly that the whole is glued together, about one per external service, leaving behavior, edge cases and error paths to the unit tests; it carries the id it proves and the gap counts it; the code under test runs locally and only the external service is real; it reads credentials from the environment, fails rather than skips when one is missing, and no credential appears in the repository or in test output. It runs only as gate 5.

No live test exists today, by the design's choice (`specs/design/D1-command-line.md`): notify takes its credentials from the commands its config names, not from the environment a live test reads, so the one real end-to-end send is run by hand with the installed binary after a release (see Releasing). These rules stand for a live test a later change may add.

## Gates

Run from the repo root, in order; every command must exit 0. No skipped tests and no disabled linters. A per-finding suppression (`//nolint` and the like) is a skip the run never adds; a finding it cannot fix or believes wrong is filed as an issue.

1. `test -z "$(gofmt -l .)"` (fix with `make fmt`)
2. `go build ./...`
3. `go test -race ./...`
4. `GOLANGCI_LINT_CACHE="$(git rev-parse --absolute-git-dir)/golangci-lint" golangci-lint run` (`make lint` runs this form). `.golangci.yml` excludes gosec G204 (a command started from a variable) for `internal/proc/` only, since that package exists to run the commands the config names; anywhere else G204 is a finding.
5. `make live`, only when the phase's diff against the last phase commit adds or modifies a `*_live_test.go` file; otherwise it is not run and not counted. A missing credential is then a missing tool: file an issue, never pass or skip. With no live test today, this gate does not run.

## Commit conventions

```
<imperative summary of the phase, <=50 chars>

<optional: one or two lines on what changed and why>

Requirements: R-XXXX-XXXX, R-YYYY-YYYY
```

The `Requirements:` trailer lists the phase's ids so history stays greppable by id. Every agent commit ends with a `Co-Authored-By:` trailer naming the agent.

## Working rules

- Commit to `main`. Push `main` and release tags only when the task or the brief's finish line says to.
- Versions are data. No test, fixture or requirement names a release version; a test that needs it reads the value the source declares.
- Memory does not grow with the data: a file or a process's output is streamed through fixed buffers, never held whole.
- In `rm` commands use literal absolute paths or `"${VAR:?}"` guards, never globs, bare variables or command substitution.
- Work is not finished until `specs/`, this file and the README describe what was built. Never point from a committed file to a brief or a delivery log.

## Command-line conventions

- stdout carries the product; stderr carries diagnostics, including why a command failed.
- Findings are product, not diagnostics: a report goes to stdout whole, bad news included, and on failure stderr says why the command failed without repeating the findings.
- A diagnostic's first line begins `notify: `. Detail follows one empty line later; another program's output is quoted there, every line prefixed `> `, and the program's own detail is unprefixed. Usage text never goes to stderr.
- Exit 0 on success, non-zero on failure; what each non-zero code means is the program's own design.
- `notify --version` prints the version and a newline, nothing else; the release workflow checks it against the tag.

## Exercise

A delivery exercises the program by building it with `make build` and running `bin/notify` to drive each step's observable behavior. It runs against temporary state it creates and removes: a temporary directory for every file, database or setting the program reads or writes, never the machine's real ones. Anything the exercise starts is stopped before it reports.

## Build

`make build` (the default) builds the binary; `make fmt` formats; `make test` and `make lint` run those gates; `make install` installs from the checkout. The gates themselves call the Go tool directly.

## Releasing

Release machinery, the version bump, tags, `install.sh`, `.goreleaser.yaml` and `.github/workflows/release.yml`, is outside the spec system: the build run never reads, edits or tests it.

1. Set the version the program declares, where its design says, to `vX.Y.Z`. The binary reports it verbatim, and the release refuses a tag that does not match.
2. Commit on `main` and push `main`.
3. Tag the commit `vX.Y.Z` and push the tag. The workflow builds with GoReleaser and publishes Linux and macOS amd64 and arm64 archives and checksums; a prerelease tag (`vX.Y.Z-rc.1`) publishes a GitHub prerelease.
4. Once `gh release view vX.Y.Z` succeeds, install it from the checkout with `INSTALL_VERSION=vX.Y.Z sh install.sh`, which puts the binary in `~/.local/bin`. A release is not done until this step is. Plain `sh install.sh` installs the newest stable release.
5. With the installed binary and the machine's real config, send one message (`printf 'test\n' | notify send --subject 'notify vX.Y.Z'`) and confirm it arrives. This hand-run send is the only end-to-end proof against Google; no test reaches it.

`notify --version` then prints `vX.Y.Z`.
