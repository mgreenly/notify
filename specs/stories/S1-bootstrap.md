# Stories — bootstrap

Running the program at all: version, help, and usage errors. Every later group adds to this frame. A usage error exits 2 and says so on stderr, with a pointer to `notify --help`; stdout is empty.

## A person asks which notify they have

The version printed is the one the program declares, verbatim, followed by a newline and nothing else.

Command:

```
$ notify --version
```

Output:

```
<version>
```

Exits 0. The line is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## A person asks how to use notify

Command:

```
$ notify --help
```

Output: the usage text, which names the `send` and `login` commands and the `--help` and `--version` flags.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## A person runs notify with no command

Command:

```
$ notify
```

Output:

```
notify: no command given

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## A person mistypes a command

Command:

```
$ notify bogus
```

Output:

```
notify: unknown command 'bogus'

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## A person gives notify a flag it does not have

Command:

```
$ notify --bogus
```

Output:

```
notify: unknown flag '--bogus'

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.
