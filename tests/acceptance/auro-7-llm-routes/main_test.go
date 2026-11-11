//go:build acceptance

// Package llmroutes holds the locked acceptance tests of AURO-7, written from the
// plan before any of its files exist (ADR-007, ADR-008). They reach the gateway the
// three ways design.md's test strategy names:
//
//   - Files. They parse both files under config/agentgateway/, the FROM line of
//     deploy/agentgateway/Dockerfile, the env examples, and what docker compose
//     config prints.
//   - Compose. They run docker compose config on deploy/compose/compose.yaml and
//     deploy/compose/coolify.yaml, as AURO-67's deploy_flow_test.go does.
//   - The real gateway. They run the agentgateway image compose.yaml pins, and the
//     image deploy/agentgateway/Dockerfile builds, beside a stub upstream in this
//     process that answers in each provider's own shape and records every request.
//
// They drive Docker through its CLI, which the compose scenarios need anyway, so
// they import only the standard library and go.yaml.in/yaml/v3. They need Docker
// with Compose v2, no provider credential, and no network beyond pulling the pinned
// image. A gateway container reaches the stub as host.docker.internal, mapped to
// Docker's host-gateway, so the tests and the Docker daemon must share a host.
//
// Each Test is one requirement of specs/model-gateway/spec.md or
// specs/deploy-flow/spec.md, and each subtest is one of its scenarios, by name.
// Not here: the "(walkthrough)" scenarios, which people run; the secret-scan
// scenario, which is CI's secret-scan job; the scenarios that need a pull request,
// a dispatch of deploy.yml or DAE itself; the repo-scaffolding scenarios, which run
// by hand because they need Ollama and a pulled model; and the deploy-flow
// scenarios whose text this change keeps, which AURO-67 locked.
package llmroutes

// Every stubbed call carries promptCanary in its prompt, and every reply the stub
// sends carries replyCanary. The keys are the ones the stubbed gateway gets. No
// gateway's log may hold any of them. Each is new on every run, so none is in the
// repository for the secret scan to find.
var (
	promptCanary = "NORTHWIND-PROMPT-" + randomHex(8)
	replyCanary  = "NORTHWIND-REPLY-" + randomHex(8)
	openAIKey    = "northwind-openai-key-" + randomHex(12)
	anthropicKey = "northwind-anthropic-key-" + randomHex(12)
	azureKey     = "northwind-azure-key-" + randomHex(12)
	sessionKey   = randomHex(32) // 64 hex characters, as SESSION_KEY needs
)

// callerToken is the credential a caller sends in the configured-key scenario, and
// in every call of the log scenario.
const callerToken = "caller-token"
