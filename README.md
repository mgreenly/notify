# notify

notify sends a person a message by email, from an account set aside for the agents that send it, so that the person can have their phone alert them to those messages and to nothing else. It sends and nothing more: it never reads mail.

## Installing it

```sh
curl -fsSL https://raw.githubusercontent.com/mgreenly/notify/main/install.sh | sh
```

This installs the newest stable release (Linux and macOS, amd64 and arm64) to `~/.local/bin`. Set `INSTALL_VERSION=vX.Y.Z` to pin a version, or `BINDIR` to change the destination.

## Using it

```sh
notify --help
```

## Building it

`make build` builds `bin/notify` from the checkout. `AGENTS.md` says how the program is developed and released.

## Licence

MIT. See `LICENSE`.
