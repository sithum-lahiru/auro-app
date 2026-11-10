# Authorizer

The one decision engine. The hooks and registry binaries call its `Decide` RPC, `auro.authorizer.v1` in [authorizer.proto](../../proto/auro/authorizer/v1/authorizer.proto), and the gateway reaches it as an `ext_authz` gRPC server (ADR-004, ADR-018). It's a stub until its ticket lands: it has no port yet, so it logs one line and exits.

## Run

Run this from the repo root with mise active ([Getting started](../../README.md#getting-started)).

```bash
go run ./cmd/authorizer
```

Expect one JSON log line with `"msg":"nothing to serve yet"`, then exit code 0.

`go run ./cmd/authorizer --version` prints `0.0.0-dev`. `make build-go` puts a binary with the real version and commit at `bin/authorizer`.

## Test

```bash
make check-go
```

This directory has no tests yet.

## Image

```bash
make image-authorizer
docker run --rm registry.typeb-lab.online/auro-authorizer:dev
```
