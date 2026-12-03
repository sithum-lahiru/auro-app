//go:build acceptance

// Package claudegateway holds the locked acceptance tests of AURO-210, written from
// the plan before any of its files exist (ADR-007, ADR-008). design.md's test
// strategy names what they cover, and they reach the change the ways it names:
//
//   - The parsed config files. "the models are listed" and "the routes" parse both
//     files under config/agentgateway/.
//   - The end-to-end stack, as AURO-8's design.md defines it: a dbtest Postgres,
//     migrated and seeded with auro.seed_issuer set to the key server's issuer; the
//     Authorizer, built from cmd/authorizer/Dockerfile and run as the local stack's
//     authorizer service runs it; a key server and a stub upstream, two servers in
//     this process; and compose.yaml's pinned agentgateway image running a copy of
//     the shipped config.yaml with AURO-7's stubbed provider changes, the three JWT
//     values at the key server, and the laptop's claim names, azp, sub and sid. "A
//     valid token" is the intake agent's, signed by the key server. The stub answers
//     Anthropic's Messages at /v1/messages and Chat Completions at any path ending
//     /chat/completions, and records every request's path, headers and body.
//   - The seed. dbtest.New and Seed, then plain SQL through dbtest's superuser pool,
//     as the seed's other locked tests read it.
//   - The seeded rules. `authorizer -cases <file>`, cedar-evaluator's contract, with
//     DATABASE_URL a login holding auro_authorizer on the seeded database, and a case
//     file of the test's own, as AURO-19's locked tests run it.
//   - The approved list. internal/models' Parse on demo/northwind/resources/models.yaml,
//     as AURO-73's locked tests call it.
//   - The secret scan. `trivy fs --scanners secret --secret-config trivy-secret.yaml .`
//     from the repository root, with --format json so the findings can be read by
//     path. It needs trivy on the path, the version .mise.toml pins.
//
// They need Docker with Compose v2, Go and trivy, and the network only to pull the
// pinned images. No real provider key, Entra, Azure or UAT. The first run builds the
// Authorizer's image, so give it time:
//
//	go test -tags acceptance -timeout 30m ./tests/acceptance/auro-210-claude-gateway/
//
// Each Test is one requirement of the change's specs, and each subtest is one of its
// scenarios, by name. Not here:
//
//   - The "(walkthrough)" scenarios, which people run: model-gateway's "a live call to
//     each backend" and "streaming and a tool call", demo-environment's scenarios on
//     UAT, and repo-scaffolding's say-hello scenarios, which need Ollama.
//   - The scenarios this change restates without changing their text, which earlier
//     changes locked: "the same request, four backends" and "Anthropic's request and
//     reply are translated" (AURO-7), and "a listing is refused" and "a call is
//     moved" (AURO-8).
package claudegateway

import (
	"os"
	"testing"
)

// The names the scenarios give Model C: its registry key, and the model ID the
// gateway pins for it (design.md, decision 4).
const (
	modelC      = "model-c"
	claudeModel = "claude-sonnet-5-5"
)

// registeredKeys are the seed's model keys, sorted: the names callers ask for, and
// the routes the Authorizer answers with.
var registeredKeys = []string{"model-c", "model-x", "model-y"}

// gatewayAudience is the audience the stack's gateway checks, and its tokens carry.
const gatewayAudience = "auro-gateway"

// subjectCanary is every test token's sub.
const subjectCanary = "subject-canary-5c21"

// stubReply is what every model in the stub says.
const stubReply = "Hello from the Northwind Housing Agency's model stub."

// The keys the end-to-end stack's gateway gets. Each is new on every run, so none
// is in the repository for the secret scan to find.
var (
	openAIKey    = "northwind-openai-key-" + randomHex(12)
	anthropicKey = "northwind-anthropic-key-" + randomHex(12)
	azureKey     = "northwind-azure-key-" + randomHex(12)
	sessionKey   = randomHex(32) // 64 hex characters, as SESSION_KEY needs
)

// TestMain removes the Authorizer's image once every test has run, because every
// stack in the run shares it.
func TestMain(m *testing.M) {
	code := m.Run()
	removeAuthorizerImage()
	os.Exit(code)
}
