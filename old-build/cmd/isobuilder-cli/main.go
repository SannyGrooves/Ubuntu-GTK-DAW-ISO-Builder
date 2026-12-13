// Command isobuilder-cli is the headless front end of ISO Builder: the same engine as the GUI,
// for scripts and CI. Exit codes are stable; see docs/exit-codes.md.
package main

import (
	"context"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
