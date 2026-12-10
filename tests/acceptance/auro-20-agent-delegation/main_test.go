//go:build acceptance

// Package agentdelegation holds the locked acceptance tests of AURO-20, written
// from the plan before any of its files exist (ADR-007, ADR-008). design.md's test
// strategy locks every scenario of specs/agent-delegation/spec.md, and
// gateway-auth's "the device grant" and "a real device authorization".
//
// The agent-delegation scenarios run against design.md's end-to-end stack: a copy
// of AURO-114's, under the laptop's claim map azp, sub and sid. Postgres holds the
// migrations, the Northwind seed and the delegation test pack, inserted as registry
// rows with no scope before the Authorizer starts. The Authorizer, the pinned
// agentgateway with config/agentgateway/config.yaml, and a stub that is the model
// upstream, the case system and the key server complete it. The tests sign every
// token with a key made for the run, and read the stub's records and the decision
// log.
//
// "A real device authorization" runs the Keycloak image compose.yaml pins, with
// auro-realm.json imported and the test's secret, as AURO-8's "a real token" does.
//
// Each Test is one requirement, and each subtest one scenario, by name.
//
//	go test -tags acceptance -timeout 30m ./tests/acceptance/auro-20-agent-delegation/
//
// They need Docker with Compose v2, Go, and the network to pull the pinned images.
package agentdelegation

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
