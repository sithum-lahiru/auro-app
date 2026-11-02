// Package buildinfo carries the version and commit of a build.
//
// Both are set at build time through -ldflags, as make/go.mk and the
// Dockerfiles do; a plain `go build` reports a development version and the
// commit Go recorded from the working tree. Every binary, image and the
// chart carry the same version (ADR-002).
package buildinfo

import "runtime/debug"

// Version is the semantic version, such as 0.1.0 or 0.0.0-develop.<sha12>.
var Version = "0.0.0-dev"

// Commit is the full commit the binary was built from.
var Commit = "unknown"

func init() {
	if Commit != "unknown" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && s.Value != "" {
			Commit = s.Value
		}
	}
}

// String reports a binary's name, version and commit on one line.
func String(name string) string {
	return name + " " + Version + " (" + shortCommit() + ")"
}

func shortCommit() string {
	if len(Commit) > 12 {
		return Commit[:12]
	}
	return Commit
}
