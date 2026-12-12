# notify

notify sends a person a message by email, from an account set aside for the agents that send it, so that the person can have their phone alert them to those messages and to nothing else. It is the one channel by which agents reach that person by email. It sends and nothing more: it never reads mail.

It sends one plain-text message through the Gmail API, using a refresh token for the sending account that carries only the `gmail.send` scope. It holds no secret itself: every credential comes from a command you configure, such as a password manager.

## Installing it

```sh
curl -fsSL https://raw.githubusercontent.com/mgreenly/notify/main/install.sh | sh
```

`install.sh` downloads the newest stable release for your system (Linux and macOS, amd64 and arm64) from GitHub and installs `notify` to `~/.local/bin`, warning if that is not on `PATH`. Set `INSTALL_VERSION=vX.Y.Z` to install that release exactly, a prerelease included, or `BINDIR` to change the destination.

From a checkout, `make install` runs `go install ./cmd/notify`, which puts the binary in Go's install directory (`$GOBIN`, or `$(go env GOPATH)/bin`). It needs Go 1.26 or later.

`notify --version` prints the version.

## Configuring it

The settings are one JSON object in `$XDG_CONFIG_HOME/notify/config.json`, or `~/.config/notify/config.json` when `XDG_CONFIG_HOME` is unset or empty. A key notify does not know is an error.

| Key | Value | `send` | `login` |
| --- | --- | --- | --- |
| `from` | the sending account's address | required | unused |
| `from_name` | the display name on the From line | optional | unused |
| `to` | the recipient's address | required | unused |
| `client_id_command` | command that prints the OAuth client id | required | required |
| `client_secret_command` | command that prints the OAuth client secret | required | required |
| `refresh_token_command` | command that prints the refresh token | required | unused |
| `store_refresh_token_command` | command that stores a new refresh token, given on its stdin | unused | required |
| `token_endpoint` | default `https://oauth2.googleapis.com/token` | optional | optional |
| `consent_endpoint` | default `https://accounts.google.com/o/oauth2/v2/auth` | unused | optional |
| `gmail_endpoint` | default `https://gmail.googleapis.com/gmail/v1/users/me/messages/send` | optional | unused |

`from` and `to` are bare ASCII addresses, with no display name. The endpoint keys exist to point notify at a local fake for testing; leave them out otherwise.

Each `*_command` is an argv array, run directly without a shell. So `~`, `$HOME`, globs, pipes and quoting are not interpreted: write absolute paths, or wrap the command in `["sh", "-c", "..."]` if you need a shell. A credential is what the command prints on stdout, less one trailing line break; nothing else is trimmed. Printing nothing, or more than 65536 bytes, is an error. A credential command gets an empty stdin. When a command fails, only its stderr is shown, never its stdout.

A complete example, with made-up values:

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

## Setting up Google

notify needs these on the Google side, all made once in the Google Cloud console:

1. A Google Cloud project with the Gmail API enabled.
2. An OAuth consent screen. For a Google Workspace organization, set its user type to Internal, so refresh tokens do not expire. An External app left in Testing has refresh tokens that expire after seven days.
3. An OAuth client of type Desktop app. Store its client id and client secret where `client_id_command` and `client_secret_command` read them.
4. A refresh token for the sending account with the `gmail.send` scope only. `notify login` gets it and stores it, as below.

The sending account should be one set aside for the agents, not a person's own mailbox.

## Signing in

`notify login` gets a new refresh token for the sending account. Run it the first time, and again whenever Google refuses the refresh token.

1. Run `notify login`. It reads the client id and client secret, then prints an address and a prompt.
2. Open that address in a browser on any computer and sign in as the sending account. Allow the access it asks for: sending email only.
3. The browser ends on an address beginning `http://127.0.0.1/?`, which fails to load. That is expected: nothing listens there.
4. Copy that whole address from the browser's address bar and paste it at the prompt.
5. notify exchanges it for a refresh token, gives the token to `store_refresh_token_command` on its stdin, and prints `The new refresh token was stored.` The token is never printed.

A pasted address from an earlier run, or one with no code, is refused. If you declined on Google's page, notify says so.

## Sending

```sh
printf 'Build finished: 12 tests passed.\n' | notify send --subject 'Build done'
notify send --subject 'Nightly report' < report.txt
```

The body is read from stdin, whatever its length, and sent exactly as read, as UTF-8 plain text. The subject may be non-ASCII but must not be empty or contain a line break. The message goes from `from` (named `from_name` when set) to `to`. On success notify prints nothing.

`notify --help`, `notify send --help` and `notify login --help` print the usage.

## Exit codes and errors

- `0`: success.
- `1`: failure, such as a bad config, a failing credential or store command, an empty subject or body, a refused pasted address, Google refusing, or Google unreachable. A failed `send` sends nothing; a failed `login` stores nothing.
- `2`: a usage error, such as an unknown command or flag, or `send` without `--subject`.

A failure is reported on stderr. Its first line begins `notify: ` and says what went wrong. When there is detail, it follows one empty line later: another program's output (a command's stderr, Google's response) is quoted with every line prefixed `> `; notify's own detail is not prefixed. For example:

```
notify: Google refused the refresh token: HTTP 400

> {
>   "error": "invalid_grant",
>   "error_description": "Token has been expired or revoked."
> }
```

That one means the refresh token is no longer good: run `notify login`. notify itself never prints the client secret, a refresh token, the code or an access token; it can only quote one that a command wrote to its stderr or Google put in its answer.

## What it does not do

- It does not read mail, and asks for no scope that could.
- It sends no attachments, HTML or Markdown: one plain-text body only.
- It sends to the one configured recipient, with no Cc or Bcc.
- It caches nothing and writes no file; `login` stores the token only through the store command.

## Building it

`make build` builds `bin/notify` from the checkout. `AGENTS.md` says how the program is developed and released.

## Licence

MIT. See `LICENSE`.
