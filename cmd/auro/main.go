// Command auro is the Auro CLI (ADR-004). Subcommands arrive with their
// tickets: test-policy and apply with AURO-44.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/Type-B-Digital/auro/internal/buildinfo"
)

// errDatabaseURL replaces pgx's parse error, which holds the URL, masking its
// password only as best pgx can. The URL is never printed (design.md).
var errDatabaseURL = errors.New("DATABASE_URL can't be parsed")

func main() {
	// Ctrl-C or SIGTERM cancels the command, so an apply sets its row failed and
	// removes the commit's files, rather than leaving both (Thahsan, #575). A
	// second ends the process at once.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	os.Exit(execute(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// execute runs one auro command line and returns its exit code. Each command
// sets its own; an error from cobra itself, such as an unknown flag or command,
// is a usage error, 2.
func execute(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	code := 0
	root := &cobra.Command{
		Use:           "auro",
		Short:         "Auro, the control plane for AI",
		Version:       buildinfo.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate(buildinfo.String("auro") + "\n")
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(testPolicyCommand(getenv, &code), applyCommand(getenv, &code))

	if err := root.ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintln(stderr, "auro:", err)
		return 2
	}
	return code
}
