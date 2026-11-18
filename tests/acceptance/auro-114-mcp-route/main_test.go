//go:build acceptance

// Package mcproute holds the locked acceptance tests of AURO-114, written from the
// plan before any of its files exist (ADR-007, ADR-008). They reach the MCP route
// the three ways design.md's test strategy names:
//
//   - Files. They parse both files under config/agentgateway/.
//   - Compose. They run docker compose config on deploy/compose/compose.yaml and
//     deploy/compose/coolify.yaml.
//   - The end-to-end stack. They call the gateway's two listeners over HTTP, and
//     read what the stub case system received, the decision log, and the logs of
//     the gateway and the Authorizer.
//
// The end-to-end stack is design.md's: the pinned gateway running a copy of the
// shipped config.yaml with AURO-7's stubbed provider changes, the Authorizer, its
// database, and the stub case system. Every container joins a network of the
// stack's own, so the gateway reaches authorizer:9090 and case-system:8090 by the
// names the shipped file gives them, and nothing is published but on free ports of
// 127.0.0.1. Its four containers are:
//
//   - The stub, built from stub/ for the Docker daemon's platform into an image from
//     scratch. It's the case system at case-system:8090, the model providers at
//     models:8091, and the token issuer's key set at issuer:8092, and it records
//     every request it gets.
//   - postgres, from the local stack's postgres service, its database built as
//     scripts/db-reset.sh builds a laptop's: internal/db/bootstrap.sql, the two
//     service logins with deploy/.env.example's passwords, registry -migrate, then
//     demo/northwind/seed.sql as auro_migrate. auro.seed_issuer is set to the
//     stack's issuer first (AURO-67), so the seed's identities are the tokens'.
//   - authorizer, the local stack's authorizer service, which AURO-8's "The
//     Authorizer runs in the local stack" adds: its image, environment, mounts and
//     command as docker compose config prints them with deploy/.env.example. The
//     image is built first when the service has a build section, and must be on
//     this machine otherwise, as make images leaves it.
//   - agentgateway, compose.yaml's pinned image. Its issuer and audience are the
//     local stack's gateway's, its key set is the stub's, its claim map is the one
//     design.md's tokens are written for (azp, sid and sub), and its provider keys
//     are fake. Any other variable the file names takes the local stack's value,
//     or coolify.env.example's.
//
// The tests sign every token themselves, with a key made for the run, as design.md's
// tokens need: a valid one for the intake agent, whose azp is the subject the seed
// gives intake-agent's identity; Maya through the Applicant helper; one for an
// agent the registry doesn't know; and one with no azp.
//
// Most end-to-end scenarios share one stack, which TestMain closes. The two that
// take the Authorizer away each start a stack of their own.
//
// Each Test is one requirement of specs/mcp-route/spec.md, and each subtest is one
// of its scenarios, by name. Not here: the "(walkthrough)" scenarios, which people
// run, and model-gateway's removed requirement, whose locked test no longer runs.
//
// They need Docker with Compose v2, Go, and the network to pull the pinned images.
// The first run builds a lot, so give it time:
//
//	go test -tags acceptance -timeout 30m ./tests/acceptance/auro-114-mcp-route/
//
// The end-to-end scenarios can't pass until AURO-8, AURO-18, AURO-19, AURO-25 with
// #234 and AURO-107 with #233 are on develop, and extmcp is registered.
package mcproute

import (
	"os"
	"testing"
)

// TestMain closes the shared end-to-end stack once every test has run, because it
// outlives the test that started it, and removes what the run built.
func TestMain(m *testing.M) {
	code := m.Run()
	closeShared()
	os.Exit(code)
}

// The canaries the "canaries" scenario names. "a token on other methods" sends the
// approval token's too.
const (
	argumentCanary = "argument-canary-3f9a"
	approvalCanary = "apt-canary-7b2e"
	subjectCanary  = "subject-canary-91c2"
)

// mayaSubject is the sub the seed gives maya.chen, which Maya's token carries.
const mayaSubject = "a0000000-0000-4000-8000-000000000001"

// applicantHelper is the Applicant helper's azp, and its principal's key.
const applicantHelper = "applicant-helper"

// unknownAgent is an azp that no identity names.
const unknownAgent = "northwind-unregistered-agent"

// The Northwind case the scenarios work, and the arguments design.md gives each call.
var (
	searchArguments = map[string]any{"query": "A-1042"}
	sendArguments   = map[string]any{"case_id": "A-1042", "to": "maya@example.com"}
	updateArguments = map[string]any{"case_id": "A-1042", "note": "Approve the rent supplement."}
)
