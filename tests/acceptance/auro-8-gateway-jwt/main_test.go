//go:build acceptance

// Package gatewayjwt holds the locked acceptance tests of AURO-8, written from the
// plan before any of its files exist (ADR-007, ADR-008). They reach the gateway the
// ways design.md's test strategy names:
//
//   - Files. They parse both files under config/agentgateway/, both realm files
//     under config/keycloak/, and what docker compose config prints for
//     deploy/compose/compose.yaml and deploy/compose/coolify.yaml.
//   - The caller-check gateway. The agentgateway image compose.yaml pins runs a test
//     config built from the shipped file's gateways.default.jwtAuth and
//     .authorization and its frontendPolicies.logging, with one public model,
//     model-x, at the stub upstream, the three JWT variables at the key server, and
//     the laptop's claim map, azp, sub and sid.
//   - A real Keycloak token. The Keycloak image compose.yaml pins imports
//     config/keycloak/auro-realm.json, and its client-credentials token passes the
//     caller-check gateway.
//   - The end-to-end stack. A dbtest Postgres, migrated and seeded with
//     auro.seed_issuer set to the key server's issuer; the Authorizer, built from
//     cmd/authorizer/Dockerfile; the key server; the stub upstream; and the pinned
//     gateway running a copy of the shipped config.yaml with AURO-7's stubbed
//     provider changes, the three JWT variables at the key server, and the laptop's
//     claim map unless a scenario names Entra's.
//   - The seed. On dbtest's database, as the seed's other tests run.
//
// The key server and the stub upstream are two separate servers in this process,
// as AURO-7's stub is. Every container sits on Docker's default bridge, reaches this
// process as host.docker.internal, and reaches another container by the name the
// shipped files use (authorizer, keycloak) through --add-host. So the tests and the
// Docker daemon must share a host.
//
// They drive Docker through its CLI, as AURO-7's locked tests do, so they import
// only the standard library, go.yaml.in/yaml/v3, pgx and dbtest, all direct on
// develop. No test fakes the Authorizer: Envoy's Go types aren't in go.mod until
// AURO-18, so the wiring is tested black box. They need Docker with Compose v2, and
// no network beyond pulling the pinned images and building the Authorizer's.
//
// Each Test is one requirement of specs/gateway-auth/spec.md or
// specs/gateway-decisions/spec.md, and each subtest is one of its scenarios, by
// name. Not here: the "(walkthrough)" scenarios, which people run, and the
// repo-scaffolding scenarios, which run by hand before each sub PR (design.md,
// "Test strategy"). The end-to-end scenarios can't pass until group 3, with AURO-18
// and AURO-19 on develop.
package gatewayjwt

import (
	"os"
	"testing"
)

// The values the scenarios name.
const (
	// subjectCanary is every test token's sub. No log line may hold it.
	subjectCanary = "subject-canary-91c2"

	// oidCanary is the oid of the user's token "what the log holds" sends. No log
	// line may hold it either.
	oidCanary = "oid-canary-7a3f"

	// delegatedScope is the scp a user's Entra token carries for the gateway API
	// app (design.md, decision 14).
	delegatedScope = "Gateway.CallForUser"

	// approvalCanary is the approval token a caller sends before approvals exist.
	approvalCanary = "token-canary-5e1d"

	// intakeAgent is the seeded agent's key, its realm client, and its tokens' azp.
	intakeAgent = "intake-agent"

	// gatewayAudience is the audience the gateway checks on a laptop and DAE, and
	// the one the realm's mapper adds.
	gatewayAudience = "auro-gateway"

	// laptopIssuer is the local realm's issuer, which KC_HOSTNAME fixes, and the
	// seed's issuer when auro.seed_issuer isn't set.
	laptopIssuer = "http://127.0.0.1:8081/realms/auro"

	// composeJWKSURL is where both compose files have the gateway fetch its keys.
	composeJWKSURL = "http://keycloak:8080/realms/auro/protocol/openid-connect/certs"
)

// jwtVariables are the six values a compose file sets for the gateway's caller
// check: its one provider's issuer, audience and key set URL, and the three claim
// names of the issuer it trusts (design.md, decision 4).
var jwtVariables = []string{
	"AGENTGATEWAY_JWT_ISSUER",
	"AGENTGATEWAY_JWT_AUDIENCE",
	"AGENTGATEWAY_JWKS_URL",
	"AGENTGATEWAY_AGENT_CLAIM",
	"AGENTGATEWAY_PERSON_CLAIM",
	"AGENTGATEWAY_DELEGATION_CLAIM",
}

// The keys the end-to-end stack's gateway gets. Each is new on every run, so none
// is in the repository for the secret scan to find.
var (
	openAIKey    = "northwind-openai-key-" + randomHex(12)
	anthropicKey = "northwind-anthropic-key-" + randomHex(12)
	azureKey     = "northwind-azure-key-" + randomHex(12)
	sessionKey   = randomHex(32) // 64 hex characters, as SESSION_KEY needs
)

func TestMain(m *testing.M) {
	code := m.Run()
	removeAuthorizerImage()
	os.Exit(code)
}
