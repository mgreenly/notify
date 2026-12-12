// Command notify sends its owner a message by email.
package main

import (
	"context"
	"os"

	"github.com/mgreenly/notify/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], cli.DefaultEnv()))
}
