# Stories — config

Where notify finds its settings and how it fails when they are missing or wrong. The settings are one JSON file, `$XDG_CONFIG_HOME/notify/config.json`, or `~/.config/notify/config.json` when `XDG_CONFIG_HOME` is unset; `send` and `login` read it. It names the sender address (`from`), the sender's display name (`from_name`) and the recipient (`to`), and gives each of the three credentials, the client id (`client_id_command`), the client secret (`client_secret_command`) and the refresh token (`refresh_token_command`), as a command to run: an argv array run directly, without a shell, whose stdout is the credential, less one trailing line break (`\n` or `\r\n`); nothing else is trimmed. `store_refresh_token_command`, an argv array of the same kind, is the command that stores a new refresh token, given the value on its stdin. Each command requires only the keys it uses: `send` requires `from`, `to`, `client_id_command`, `client_secret_command` and `refresh_token_command`, and `from_name` is optional; `login` requires `client_id_command`, `client_secret_command` and `store_refresh_token_command`. A key the program does not know is an error. Three optional keys name the full URL of each Google endpoint: `token_endpoint` (default `https://oauth2.googleapis.com/token`), `consent_endpoint` (default `https://accounts.google.com/o/oauth2/v2/auth`) and `gmail_endpoint` (default `https://gmail.googleapis.com/gmail/v1/users/me/messages/send`); they exist so the program can be exercised against a local fake. Every story here uses this file, the fixture, unless it says otherwise:

```json
{
  "from": "agents@example.com",
  "from_name": "Example Agents",
  "to": "owner@example.com",
  "client_id_command": ["pass", "show", "notify/client-id"],
  "client_secret_command": ["pass", "show", "notify/client-secret"],
  "refresh_token_command": ["pass", "show", "notify/refresh-token"],
  "store_refresh_token_command": ["pass", "insert", "--multiline", "--force", "notify/refresh-token"]
}
```

Every story here runs `send`. A failure in this group exits 1 with a diagnostic on stderr, leaves stdout empty, and sends no message; a config failure happens before anything is printed on stdout, whichever command reads the file. A diagnostic about the file names the file and what is wrong with it. The client secret and the refresh token never appear in any output, nor, for `login`, the code or any access token; the client id appears only in `login`'s consent URL. `send` prints no credential and no access token on either stream. When a credential command fails, only its stderr is quoted, never its stdout.

## A person keeps the config under XDG_CONFIG_HOME

When `XDG_CONFIG_HOME` is set, the file is read from under it and `~/.config` is not looked at.

Command:

```
$ printf 'Build finished.\n' | XDG_CONFIG_HOME=/home/someone/xdg notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Exits 0. Nothing is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone`.
- `/home/someone/xdg/notify/config.json` holds the fixture.
- No file exists at `/home/someone/.config/notify/config.json`.
- The three credential commands print their credentials and exit 0.
- The endpoints are Google's, or a fake that answers as Google does on success.

Postconditions:

- One message was sent, as the fixture at `/home/someone/xdg/notify/config.json` describes.
- Nothing was written to disk.
- No credential appears on stdout or stderr.

## A person keeps the config in ~/.config

When `XDG_CONFIG_HOME` is unset, the file is read from `~/.config/notify/config.json`.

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
- `/home/someone/.config/notify/config.json` holds the fixture.
- The three credential commands print their credentials and exit 0.
- The endpoints are Google's, or a fake that answers as Google does on success.

Postconditions:

- One message was sent, as the fixture describes.
- Nothing was written to disk.
- No credential appears on stdout or stderr.

## A person points notify at a local fake

The endpoint keys replace Google's URLs, so every request goes to the fake and none to Google. Each key is the full URL called.

```json
{
  "from": "agents@example.com",
  "from_name": "Example Agents",
  "to": "owner@example.com",
  "client_id_command": ["pass", "show", "notify/client-id"],
  "client_secret_command": ["pass", "show", "notify/client-secret"],
  "refresh_token_command": ["pass", "show", "notify/refresh-token"],
  "store_refresh_token_command": ["pass", "insert", "--multiline", "--force", "notify/refresh-token"],
  "token_endpoint": "http://127.0.0.1:8080/token",
  "consent_endpoint": "http://127.0.0.1:8080/auth",
  "gmail_endpoint": "http://127.0.0.1:8080/gmail/v1/users/me/messages/send"
}
```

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
- `/home/someone/.config/notify/config.json` holds the JSON above.
- The three credential commands print their credentials and exit 0.
- A fake listens on `127.0.0.1:8080` and answers its token endpoint, `http://127.0.0.1:8080/token`, and its Gmail endpoint, `http://127.0.0.1:8080/gmail/v1/users/me/messages/send`, as Google does on success.

Postconditions:

- The fake's token endpoint received one refresh-token grant, and its Gmail endpoint received one message.
- No request went to Google.
- Nothing was written to disk.
- No credential appears on stdout or stderr.

## An agent sends a message before notify is set up

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: config /home/someone/.config/notify/config.json: file does not exist
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- No file exists at `/home/someone/.config/notify/config.json`.

Postconditions:

- No message was sent.

## An agent sends a message with a config that is not JSON

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: config /home/someone/.config/notify/config.json: not valid JSON
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture with its closing `}` removed.

Postconditions:

- No message was sent.

## An agent sends a message with a config that has no recipient

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: config /home/someone/.config/notify/config.json: missing "to"
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture without the `to` key.

Postconditions:

- No message was sent.

## An agent sends a message with a config that has a key notify does not know

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: config /home/someone/.config/notify/config.json: unknown key "bcc"
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture with one more key, `"bcc": "audit@example.com"`.

Postconditions:

- No message was sent.

## An agent sends a message and a credential command fails

The command's stderr is quoted, each line prefixed `> `; its stdout is not shown.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: client_id_command failed: exit status 1

> Error: notify/client-id is not in the password store.
```

Exits 1. The text is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `pass show notify/client-id` prints `Error: notify/client-id is not in the password store.` on stderr and exits 1.
- The other credential commands print their credentials and exit 0.

Postconditions:

- No message was sent.
- No credential appears on stdout or stderr.

## An agent sends a message and a credential command cannot be started

The config names a program for the client id that is not installed:

```json
{
  "from": "agents@example.com",
  "from_name": "Example Agents",
  "to": "owner@example.com",
  "client_id_command": ["no-such-vault", "get", "notify/client-id"],
  "client_secret_command": ["pass", "show", "notify/client-secret"],
  "refresh_token_command": ["pass", "show", "notify/refresh-token"],
  "store_refresh_token_command": ["pass", "insert", "--multiline", "--force", "notify/refresh-token"]
}
```

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: client_id_command could not start: "no-such-vault" not found
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the JSON above.
- No program named `no-such-vault` is on PATH.
- The other credential commands print their credentials and exit 0.

Postconditions:

- No message was sent.

## An agent sends a message and a credential is missing

A credential command that exits 0 but prints nothing has no credential to give.

Command:

```
$ printf 'Build finished.\n' | notify send --subject 'Build done'
```

Options:

- `--subject TEXT`: the message's subject.

Output:

```
notify: refresh_token_command printed nothing
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `pass show notify/refresh-token` prints nothing and exits 0.
- The other credential commands print their credentials and exit 0.

Postconditions:

- No message was sent.
- No credential appears on stdout or stderr.
