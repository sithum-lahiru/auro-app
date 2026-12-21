//go:build acceptance

// Package resolvedmodel holds the locked acceptance tests of AURO-336, written from
// the plan before any of its files exist (ADR-007, ADR-008). design.md's test
// strategy names what they cover, and they reach the change the ways it names:
//
//   - The parsed config files. "the config" parses both files under
//     config/agentgateway/.
//   - The end-to-end stack, as AURO-8's and AURO-210's locked harnesses define it: a
//     dbtest Postgres, migrated and seeded with auro.seed_issuer set to the key
//     server's issuer; the Authorizer, built from cmd/authorizer/Dockerfile and run as
//     the local stack's authorizer service runs it; a key server and a stub upstream,
//     two servers in this process; and compose.yaml's pinned agentgateway image
//     running a copy of the shipped config.yaml with AURO-7's stubbed provider
//     changes. The gateway reaches the Authorizer as authorizer, the name the shipped
//     file's extAuthz and its new logging.otlp block both use. "A valid token" is the
//     intake agent's, signed by the key server. The stub answers each call with the
//     served model the scenario names, plain or streamed as the call asks.
//   - The pinned gateway with its OTLP target swapped: for "the Authorizer can't take
//     reports", the Authorizer's own address on a port nothing listens on, so the
//     export's connection is refused; for "nothing sensitive in what the gateway
//     sends", a gRPC server in this process that answers every LogsService/Export and
//     keeps each request's bytes.
//   - The Authorizer's gRPC port directly. Its container publishes 9090 on this
//     machine's loopback, and the test sends opentelemetry.proto's
//     LogsService/Export as OpenTelemetry's wire format, built with protowire, so the
//     tests use none of the change's generated code and depend on no package path it
//     picks. The gateway in these scenarios runs the shipped config with
//     logging.otlp taken out, so the only reports the Authorizer gets are the test's.
//     "An allowed gateway decision" is the say-hello call for model-x through that
//     gateway, and "a gateway decision with result deny" the same call with a token
//     whose azp is unknown-agent.
//   - Postgres from migrations, and decisionlog's reader, in ./store.
//
// They need Docker with Compose v2 and Go, and the network only to pull the pinned
// images. No real provider key, Entra, Azure or UAT. The first run builds the
// Authorizer's image, so give it time:
//
//	go test -tags acceptance -timeout 30m ./tests/acceptance/auro-336-resolved-model/...
//
// Each Test is one requirement of specs/resolved-models/spec.md, and each subtest
// one of its scenarios, by name. "a call on UAT (walkthrough)" is a person's, and
// isn't here.
package resolvedmodel

import (
	"os"
	"testing"
	"time"
)

// The provider model ids the shipped config pins for each registry key's target,
// which the gateway asks the provider for: AURO-7's for model-x and model-y, and
// AURO-210's for model-c.
const (
	requestedModelX = "gpt-4o-2024-11-20"
	requestedModelY = "gpt-4o"
	requestedModelC = "claude-sonnet-5-5"
)

// gatewayAudience is the audience the stack's gateway checks, and its tokens carry.
const gatewayAudience = "auro-gateway"

// subjectCanary is every test token's sub.
const subjectCanary = "subject-canary-336a"

// stubReply is what the stub's models say unless a scenario gives them a canary.
const stubReply = "Hello from the Northwind Housing Agency's model stub."

// reportWait is the scenarios' "within 10 seconds".
const reportWait = 10 * time.Second

// The keys the end-to-end stack's gateway gets. Each is new on every run, so none
// is in the repository.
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
