// Command authorizer is the ext_authz gRPC server (ADR-004, ADR-018).
//
// It is a stub until its ticket lands: the scaffold fixes the layout, the
// logger and the build info, nothing more.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/Type-B-Digital/auro/internal/buildinfo"
)

const service = "authorizer"

func main() {
	version := flag.Bool("version", false, "print the version and exit")
	cases := flag.String("cases", "", "answer each case in a PolicyCaseFile with the registry's rules, and exit")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.String(service))
		return
	}
	if flagSet("cases") {
		os.Exit(runCases(context.Background(), *cases, flag.Args(), os.Getenv("DATABASE_URL"), os.Stdout, os.Stderr))
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	logger.Info("nothing to serve yet", "service", service, "version", buildinfo.Version, "commit", buildinfo.Commit)
}
