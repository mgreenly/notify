package cli

// Usage is the help `notify --help` prints.
const Usage = `Usage: notify <command> [arguments]

notify sends its owner a message by email.

Commands:
  send    send a message whose body is read from stdin
  login   authorize the sending account and store its refresh token

Flags:
  --help      print this help and exit
  --version   print the version and exit

Run 'notify <command> --help' for a command's help.
`

// SendUsage is the help `notify send --help` prints.
const SendUsage = `Usage: notify send --subject TEXT

Sends one plain-text email to the configured recipient. The body is read
from stdin.

Flags:
  --subject TEXT   the subject of the message (required)
  --help           print this help and exit
`

// LoginUsage is the help `notify login --help` prints.
const LoginUsage = `Usage: notify login

Authorizes the sending account with Google: prints an address to open in a
browser, reads back the address the browser ended on, and stores the new
refresh token with the configured store_refresh_token_command.

Flags:
  --help   print this help and exit
`
