// Command hearth manages a home repo and the product checkouts under it.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/x/term"

	"github.com/CTHua/hearth/internal/cli"
)

func main() {
	signals := []os.Signal{os.Interrupt}
	if cli.IsGUIServer(os.Args[1:]) {
		signal.Ignore(syscall.SIGPIPE, syscall.SIGHUP)
		signals = append(signals, syscall.SIGTERM)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	// isatty, not a char-device check: /dev/null is a char device too.
	terminal := term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
	code := cli.RunWithInput(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, terminal)
	stop()
	os.Exit(code)
}
