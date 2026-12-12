# Stories — send

An agent sends the owner one plain-text email. `notify send --subject TEXT` reads the body from stdin; the sender address, the sender's display name and the recipient come from the config file (see the config group), and every story here uses its fixture: from `agents@example.com`, named `Example Agents`, to `owner@example.com`. The access token comes from a refresh-token grant against the token endpoint, and the message is sent through the Gmail API's `users.messages.send` at the Gmail endpoint. It uses no SMTP, caches nothing and writes nothing to disk. Usage errors are found first, then the subject is checked, then the config is read; the body and the credentials come after that. A failure exits 1 with a diagnostic on stderr, leaves stdout empty, and sends no message; a usage error exits 2. When Google refuses, its response body is quoted in the diagnostic, each line prefixed `> `. send prints no credential, not even the client id, and no access token on either stream.

## An agent sends the owner a message

The body is read from stdin whole, however long, and is sent exactly as read, non-ASCII text included. The subject may be non-ASCII too.

Command:

```
$ notify send --subject 'Build done — café ✓' < report.txt
```

Options:

- `--subject TEXT`: the message's subject.

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- The three credential commands print their credentials, each followed by a line break, and exit 0.
- `report.txt` is a long UTF-8 text of many lines, among them `Café build: 12 tests passed ✓, 0 failed — résumé attached to ticket №42.`
- The endpoints are Google's, or a fake that answers as Google does on success.

Postconditions:

- The token endpoint received one refresh-token grant carrying the client id, the client secret and the refresh token, each as its command printed it less the trailing line break.
- The Gmail endpoint received one plain-text message, From `Example Agents <agents@example.com>`, To `owner@example.com`, with the subject `Build done — café ✓` and the contents of `report.txt` exactly as read as its body.
- Nothing was written to disk.
- No credential appears on stdout or stderr.

## An agent sends a message with no sender name configured

Without `from_name`, the message is From the bare address.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture without the `from_name` key.
- The three credential commands print their credentials and exit 0.
- The endpoints are Google's, or a fake that answers as Google does on success.

Postconditions:

- The Gmail endpoint received one plain-text message, From `agents@example.com`, To `owner@example.com`, with the subject `Build done` and the body `Build finished.` followed by a line break.
- Nothing was written to disk.
- No credential appears on stdout or stderr.

## An agent asks how to use send

Command:

```
$ notify send --help
```

Output: the usage text for `send`, which names the `--subject` flag.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## An agent sends a message with an empty subject

A subject of only whitespace counts as empty. The subject is checked before the config is read, so this holds whether or not a config file exists.

Command:

```
$ printf 'Build finished.\n' | notify send --subject ''
```

```
$ printf 'Build finished.\n' | notify send --subject '   '
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: the subject is empty
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.

Postconditions:

- No message was sent.

## An agent sends a message whose subject has a line break

The subject is checked before the config is read, so this holds whether or not a config file exists.

Command:

```
$ printf 'Build finished.\n' | notify send --subject $'Build\ndone'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: the subject contains a line break
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.

Postconditions:

- No message was sent.

## An agent sends a message with an empty body

A body of only whitespace counts as empty.

Command:

```
$ notify send --subject 'Build done' < /dev/null
```

```
$ printf '  \n\t\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: the message body on stdin is empty
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- The three credential commands print their credentials and exit 0.

Postconditions:

- No message was sent.

## An agent sends a message and Google refuses the refresh token

Google's response body is quoted as Google sent it.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: Google refused the refresh token: HTTP 400

> {
>   "error": "invalid_grant",
>   "error_description": "Token has been expired or revoked."
> }
```

Exits 1. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- The three credential commands print their credentials and exit 0.
- The token endpoint, Google's or a fake, answers the grant with HTTP 400 and the body quoted above.

Postconditions:

- No request was made to the Gmail endpoint; no message was sent.
- No credential appears on stdout or stderr.

## An agent sends a message and Gmail refuses it

Gmail's response body is quoted as Gmail sent it.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: Gmail refused the message: HTTP 403

> {
>   "error": {
>     "code": 403,
>     "message": "Request had insufficient authentication scopes.",
>     "status": "PERMISSION_DENIED"
>   }
> }
```

Exits 1. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- The three credential commands print their credentials and exit 0.
- The token endpoint grants an access token.
- The Gmail endpoint, Google's or a fake, answers the send with HTTP 403 and the body quoted above.

Postconditions:

- No message was sent.
- No credential appears on stdout or stderr.

## An agent sends a message and Google cannot be reached

The first line names the URL that could not be reached. The detail line after it is notify's own, unprefixed, and its text varies with the cause (a name that does not resolve, a refused connection, a timeout).

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: cannot reach https://oauth2.googleapis.com/token

<detail>
```

Exits 1. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture, so the endpoints are Google's.
- The three credential commands print their credentials and exit 0.
- The machine has no network route to `oauth2.googleapis.com`.

Postconditions:

- No message was sent.
- No credential appears on stdout or stderr.

## An agent sends a message without a subject

A usage error is found before the config is read, so this holds whether or not a config file exists.

Command:

```
$ printf 'Build finished.\n' | notify send
```

Output:

```
notify: send needs --subject

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- No message was sent.

## An agent gives send a flag it does not have

A usage error is found before the config is read, so this holds whether or not a config file exists.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done' --bogus
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: unknown flag '--bogus'

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- No message was sent.

## An agent gives the subject flag no value

A usage error is found before the config is read, so this holds whether or not a config file exists.

Command:

```
$ printf 'Build finished.\n' | notify send --subject
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: flag '--subject' needs a value

see 'notify --help' for usage
```

Exits 2. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- No message was sent.
