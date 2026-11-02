# `auro` CLI

The Auro command line (ADR-004). `auro apply` and `auro test-policy` arrive with their tickets. Today it has the root command and `--version`.

## Run

Run these from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
go run ./cmd/auro --help
```

`make build-go` puts a binary with the real version and commit at `bin/auro`:

```bash
make build-go
./bin/auro --version
```

## Test

```bash
make check-go
```

This directory has no tests yet.

## Image

There is none. The CLI ships through GoReleaser.
