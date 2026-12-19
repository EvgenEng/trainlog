// Command trainlog is a workout log for the terminal.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/EvgenEng/trainlog/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
