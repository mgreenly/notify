# D2-diagnostics

Every failure notify reports has the same shape on stderr: a first line beginning `notify: `, then, when there is detail, one empty line and the detail. Detail is either another program's output, quoted with every line prefixed `> ` (a credential command's stderr, Google's response body, the error Google put in a redirect), or notify's own words, unprefixed (the pointer to `notify --help`, a transport error). `internal/diag` owns that shape so every package fails the same way: a package returns a `*diag.Error`, and `cli` writes it with `diag.Write`.

Quoted output is bounded. `diag.Head` keeps the first `MaxQuoteBytes` bytes written to it and silently discards the rest, so a chatty command or a large error body costs fixed memory and the writer never fails the program that writes to it.

## REQUIREMENTS

- R-RX1N-0C0H: The package `internal/diag` MUST export `type Error struct { Summary string; Detail string; Quoted bool }` with the method `func (e *Error) Error() string`.
- R-RY9J-E3R6: `(*Error).Error` MUST return `Summary`.
- R-RZHF-RVHV: The package `internal/diag` MUST export `func Write(w io.Writer, err error)`.
- R-S1X8-JEZ9: When `err` is or wraps an `*Error` (by `errors.As`) whose `Detail` is empty, `Write` MUST write `notify: ` followed by its `Summary` and `\n`, and nothing else.
- R-S354-X6PY: When `err` is or wraps an `*Error` whose `Detail` is not empty and whose `Quoted` is false, `Write` MUST write `notify: `, the `Summary`, `\n\n`, the `Detail`, and a `\n` unless the `Detail` already ends with one.
- R-S4D1-AYGN: When `err` is or wraps an `*Error` whose `Detail` is not empty and whose `Quoted` is true, `Write` MUST write `notify: `, the `Summary`, `\n\n`, and then each line of the `Detail` prefixed `> ` and ended with `\n`, where the lines are the `Detail` split at `\n` after removing one trailing `\n`; an empty line is written as `> ` and `\n` like any other.
- R-S5KX-OQ7C: When `err` wraps no `*Error`, `Write` MUST write `notify: ` followed by `err.Error()` and `\n`.
- R-S6SU-2HY1: The package `internal/diag` MUST export `const MaxQuoteBytes = 65536` and `type Head struct` with the methods `func (h *Head) Write(p []byte) (int, error)` and `func (h *Head) String() string`, whose zero value is ready to use.
- R-S80Q-G9OQ: `(*Head).Write` MUST always return `len(p)` and a nil error, and `(*Head).String` MUST return the first `MaxQuoteBytes` bytes written to the `Head`, or all of them when fewer were written; bytes past that limit MUST NOT be retained.
