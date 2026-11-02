// Command auro is the Auro CLI (ADR-004). Subcommands arrive with their
// tickets; the scaffold fixes the root command and the version.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Type-B-Digital/auro/internal/buildinfo"
)

func main() {
	root := &cobra.Command{
		Use:           "auro",
		Short:         "Auro, the control plane for AI",
		Version:       buildinfo.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate(buildinfo.String("auro") + "\n")

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
