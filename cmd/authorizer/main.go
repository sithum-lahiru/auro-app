// Command authorizer is the ext_authz gRPC server (ADR-004, ADR-018).
//
// It is a stub until its ticket lands: the scaffold fixes the layout, the
// logger and the build info, nothing more.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/Type-B-Digital/auro/internal/buildinfo"
)

const service = "authorizer"

func main() {
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.String(service))
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	logger.Info("nothing to serve yet", "service", service, "version", buildinfo.Version, "commit", buildinfo.Commit)
}
