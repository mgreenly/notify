# Stories — login

A person gets a new refresh token for the sending account and stores it. `notify login` reads the config file (see the config group) and needs only `client_id_command`, `client_secret_command` and `store_refresh_token_command` from it; every story here uses the config group's fixture unless it says otherwise. It writes to stdout, in order, an instruction line, the consent URL on its own line, and a prompt line, then reads one line from stdin: the address the browser ended on. The consent URL, shown as `<consent-url>`, is the consent endpoint with the client id, the redirect address `http://127.0.0.1`, the `https://www.googleapis.com/auth/gmail.send` scope and no other, a code response, offline access so that Google issues a refresh token, and a random state value that differs on each run; any other parameters are the design's. The person opens it in a browser anywhere and signs in; the browser then lands on `http://127.0.0.1/?state=<state>&code=<code>&scope=https://www.googleapis.com/auth/gmail.send`, which fails to load, and the person pastes that whole address. login exchanges the code at the token endpoint and gives the refresh token to `store_refresh_token_command` on its stdin. A failure exits 1 with a diagnostic on stderr; stdout holds what was printed before the failure. A config failure happens before anything is printed on stdout. login never prints the refresh token, the client secret, the code or an access token, on either stream, on success or failure.

## A person signs the sending account in

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
The new refresh token was stored.
```

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0; `store_refresh_token_command` stores what it is given and exits 0.
- After the prompt, the person pastes `http://127.0.0.1/?state=<state>&code=<code>&scope=https://www.googleapis.com/auth/gmail.send`, carrying the state of this run's consent URL and the code Google gave.
- The token endpoint, Google's or a fake, exchanges the code for a refresh token.

Postconditions:

- The token endpoint received one exchange carrying the client id, the client secret and the code.
- `store_refresh_token_command` ran once and received the new refresh token on its stdin.
- No refresh token, client secret, code or access token appears on stdout or stderr.

## A person signs in with a config made only for login

login needs no sender, recipient or refresh-token command.

```json
{
  "client_id_command": ["pass", "show", "notify/client-id"],
  "client_secret_command": ["pass", "show", "notify/client-secret"],
  "store_refresh_token_command": ["pass", "insert", "--multiline", "--force", "notify/refresh-token"]
}
```

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
The new refresh token was stored.
```

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the JSON above.
- `client_id_command` and `client_secret_command` print their credentials and exit 0; `store_refresh_token_command` stores what it is given and exits 0.
- After the prompt, the person pastes the address the browser ended on, carrying this run's state and a code.
- The token endpoint, Google's or a fake, exchanges the code for a refresh token.

Postconditions:

- `store_refresh_token_command` ran once and received the new refresh token on its stdin.
- No refresh token, client secret, code or access token appears on stdout or stderr.

## A person pastes an address with no code

An empty line counts the same as an address without a `code` parameter, such as `http://127.0.0.1/?state=<state>`.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: the pasted address has no code
```

Exits 1. The first three lines are on stdout; the last line is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes an address with no code, or an empty line.

Postconditions:

- No request was made to the token endpoint.
- `store_refresh_token_command` did not run.
- No client secret appears on stdout or stderr.

## A person declines the sign-in

When the person declines on Google's consent page, the browser lands on `http://127.0.0.1/?error=access_denied&state=<state>`. The error Google gave is quoted.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: Google refused the sign-in

> access_denied
```

Exits 1. The first three lines are on stdout; the rest is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes `http://127.0.0.1/?error=access_denied&state=<state>`, carrying this run's state.

Postconditions:

- No request was made to the token endpoint.
- `store_refresh_token_command` did not run.
- No client secret appears on stdout or stderr.

## A person pastes an address from another sign-in

The pasted address carries a code, but its state is not the one in this run's consent URL, for example one left over from an earlier run.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: the pasted address is not from this sign-in
```

Exits 1. The first three lines are on stdout; the last line is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes `http://127.0.0.1/?state=<other-state>&code=<code>&scope=https://www.googleapis.com/auth/gmail.send`, where `<other-state>` differs from this run's state.

Postconditions:

- No request was made to the token endpoint.
- `store_refresh_token_command` did not run.
- No code or client secret appears on stdout or stderr.

## A person signs in and Google refuses the code

Google's response body is quoted as Google sent it.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: Google refused the code: HTTP 400

> {
>   "error": "invalid_grant",
>   "error_description": "Bad Request"
> }
```

Exits 1. The first three lines are on stdout; the rest is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes the address the browser ended on, carrying this run's state and a code.
- The token endpoint, Google's or a fake, answers the exchange with HTTP 400 and the body quoted above.

Postconditions:

- The token endpoint received one exchange.
- `store_refresh_token_command` did not run.
- No code or client secret appears on stdout or stderr.

## A person signs in and Google cannot be reached

The detail line is notify's own, unprefixed, and its text varies with the cause.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: cannot reach https://oauth2.googleapis.com/token

<detail>
```

Exits 1. The first three lines are on stdout; the rest is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture, so the endpoints are Google's.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes the address the browser ended on, carrying this run's state and a code.
- The machine has no network route to `oauth2.googleapis.com`.

Postconditions:

- `store_refresh_token_command` did not run.
- No code or client secret appears on stdout or stderr.

## A person signs in and the store command fails

The store command's stderr is quoted, each line prefixed `> `; its stdout is not shown.

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: store_refresh_token_command failed: exit status 1

> Error: password store is empty. Try "pass init".
```

Exits 1. The first three lines are on stdout; the rest is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes the address the browser ended on, carrying this run's state and a code.
- The token endpoint, Google's or a fake, exchanges the code for a refresh token.
- `pass insert --multiline --force notify/refresh-token` prints `Error: password store is empty. Try "pass init".` on stderr and exits 1.

Postconditions:

- The token endpoint received one exchange.
- `store_refresh_token_command` ran and received the new refresh token on its stdin, and exited 1.
- No refresh token, client secret, code or access token appears on stdout or stderr.

## A person signs in and the store command cannot be started

The config names a store program that is not installed:

```json
{
  "from": "agents@example.com",
  "from_name": "Example Agents",
  "to": "owner@example.com",
  "client_id_command": ["pass", "show", "notify/client-id"],
  "client_secret_command": ["pass", "show", "notify/client-secret"],
  "refresh_token_command": ["pass", "show", "notify/refresh-token"],
  "store_refresh_token_command": ["no-such-vault", "put", "notify/refresh-token"]
}
```

Command:

```
$ notify login
```

Output:

```
Open this address in a browser and sign in as the sending account:
<consent-url>
Paste the address the browser ended on:
notify: store_refresh_token_command could not start: "no-such-vault" not found
```

Exits 1. The first three lines are on stdout; the last line is on stderr.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the JSON above.
- No program named `no-such-vault` is on PATH.
- `client_id_command` and `client_secret_command` print their credentials and exit 0.
- After the prompt, the person pastes the address the browser ended on, carrying this run's state and a code.
- The token endpoint, Google's or a fake, exchanges the code for a refresh token.

Postconditions:

- The token endpoint received one exchange.
- No refresh token was stored.
- No refresh token, client secret, code or access token appears on stdout or stderr.

## A person signs in with a config that has no store command

Command:

```
$ notify login
```

Output:

```
notify: config /home/someone/.config/notify/config.json: missing "store_refresh_token_command"
```

Exits 1. The line is on stderr; stdout is empty.

Preconditions:

- `notify` is on PATH.
- `HOME` is `/home/someone` and `XDG_CONFIG_HOME` is unset.
- `/home/someone/.config/notify/config.json` holds the fixture without the `store_refresh_token_command` key.

Postconditions:

- No request was made to the token endpoint; nothing has changed.

## A person asks how to use login

Command:

```
$ notify login --help
```

Output: the usage text for `login`.

Exits 0. The text is on stdout; stderr is empty.

Preconditions:

- `notify` is on PATH.

Postconditions:

- Nothing has changed.

## A person gives login a flag it does not have

Command:

```
$ notify login --bogus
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
