# login's paste read bound contradicts its line definition

Filed by the build-spec run of 2026-12-11, while verifying the D8 (`login`) leaf at HEAD 07c2939 with `internal/cli/login.go` uncommitted. Found by the login verifier, confirmed by an independent validator.

## Requirements

- R-WYQO-05HY: login reads one line, "the bytes before the first `\n` or before end of input, with one trailing `\r` removed".
- R-X16G-ROZC: when that line is longer than `MaxPasteBytes` bytes, login fails with `notify: the pasted address is too long`, "having read no more than `MaxPasteBytes + 1` bytes of the line".

## Friction

Let M = `MaxPasteBytes` (65536).

- Input A: M bytes of `a`, then `\r\n`. The line is M bytes (the trailing `\r` is removed), so login must accept it.
- Input B: M bytes of `a`, then `\r`, then `b`. The `\r` is not trailing, so the line is at least M+2 bytes and login must reject it, having read at most M+1 bytes of it.

After M+1 bytes, A and B are identical. Rejecting there breaks R-WYQO-05HY for A. Accepting there breaks R-X16G-ROZC for B. Reading one more byte, which is the only way to tell them apart, reads M+2 bytes of B's line. An `io.Reader` cannot peek. No implementation satisfies both.

## Why it cannot be resolved in-role

Both texts are read-only to the build run, and either fix changes one of them.

## Current state

`internal/cli/login.go` reads the one extra byte. It accepts A, rejects B, and reads M+2 bytes of Stdin in B. Both ids are tagged and their tests pass, because no test feeds input B and checks the bound. The code meets R-WYQO-05HY exactly, and meets R-X16G-ROZC except in this one case.

## Suggested resolution

Choose one, and re-mint the changed id:

1. Reword R-X16G-ROZC's bound to "no more than `MaxPasteBytes + 2` bytes of Stdin". This matches the current code.
2. Count the line's length before the trailing `\r` is removed. The bound then stays M+1, and input A becomes too long.
