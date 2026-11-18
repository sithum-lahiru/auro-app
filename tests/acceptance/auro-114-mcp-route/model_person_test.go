//go:build acceptance

package mcproute

import (
	"cmp"
	"maps"
	"net/http"
	"testing"
	"time"
)

// The values "The Authorizer gets the person from a user's token" names.
const (
	// callForUserScope is the scp a person's Entra token carries for the gateway
	// API app, so it names the person under Entra's claim map.
	callForUserScope = "Gateway.CallForUser"

	// appOIDCanary is the oid of the app's own tokens that "an app's own token names
	// no person" sends, a service principal's.
	appOIDCanary = "sp-oid-canary-2b9c"
)

// oboCondition is the one condition under which "the config" wants the model
// listener to send a person, as the files hold it, before agentgateway expands the
// variables.
const oboCondition = `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app")`

// oboValues are the person's two values, each by what it's built from on a
// person's token. On any other token each is "".
var oboValues = [][2]string{
	{"auro_obo_issuer", `jwt.iss`},
	{"auro_obo_subject", `jwt["${AGENTGATEWAY_PERSON_CLAIM}"]`},
}

// claimNames are a deployment's claim map: the claims that name the agent and the
// person, and the one a person's token carries.
type claimNames struct{ agent, person, delegation string }

// entraClaimNames are Entra's, which UAT sets: azp, oid and scp.
var entraClaimNames = claimNames{agent: "azp", person: "oid", delegation: "scp"}

// Requirement: The Authorizer gets the person from a user's token.
//
// This is specs/gateway-decisions/spec.md's requirement, which AURO-114 modifies
// from AURO-8's: "the config" reads the model listener's extAuthz,
// gateways.default's, and not every listener's, because the MCP listener has none.
// The MCP route's person is checked by "The Authorizer gets the agent and the person
// from the deployment's claim map". The other three scenarios are AURO-8's,
// unchanged. "the decision names the person" runs on this change's shared
// end-to-end stack, which is under the laptop's claim map. "Entra's claim map" and
// "an app's own token names no person" share one stack of their own, the same
// stack with its gateway under Entra's claim map, started by the first of them to
// run and closed when this test ends.
func TestTheAuthorizerGetsThePersonFromAUsersToken(t *testing.T) {
	t.Run("the config", func(t *testing.T) {
		for _, file := range configFiles {
			where := file + "'s gateways.default.extAuthz"
			expression := text(dig(parseYAML(t, file), "gateways", "default", "extAuthz", "protocol", "grpc", "metadata", "auro"))
			built, ok := celMapLiteral(expression)
			if !ok {
				t.Errorf("%s's auro expression is %q, want one CEL map of the four values", where, expression)
				continue
			}
			for _, want := range oboValues {
				key, from := want[0], want[1]
				value, set := built[key]
				if !set {
					t.Errorf("%s's auro expression builds no %s", where, key)
					continue
				}
				cond, then, otherwise, ok := splitCELConditional(value)
				if !ok {
					t.Errorf("%s's auro expression builds %s as %s, want %s ? %s : \"\"", where, key, value, oboCondition, from)
					continue
				}
				if normalised(cond) != normalised(oboCondition) {
					t.Errorf("%s's auro expression sends %s under the condition %s, want %s", where, key, cond, oboCondition)
				}
				if normalised(then) != normalised(from) {
					t.Errorf("%s's auro expression builds %s from %s on a person's token, want %s", where, key, then, from)
				}
				if normalised(otherwise) != `""` {
					t.Errorf("%s's auro expression builds %s as %s on any other token, want \"\"", where, key, otherwise)
				}
			}
		}
	})

	t.Run("the decision names the person", func(t *testing.T) {
		s := endToEnd(t)
		s.wantSeededIdentity(t, "maya.chen", mayaSubject)
		s.waitForModelCallsAllowed(t, s.intakeAgentToken())

		what := "the say-hello request for model-x with a valid token that also carries sid and has sub " + mayaSubject
		token := s.intakeAgentTokenWith(map[string]any{"sid": randomHex(16), "sub": mayaSubject})
		row, ok := s.modelDecisionFor(t, what, token)
		if !ok {
			return
		}
		if row.actor != "intake-agent" {
			t.Errorf("the row's actor_id is the principal keyed %q, want intake-agent: %v", row.actor, row)
		}
		if maya := s.principalID(t, "maya.chen"); row.onBehalfOf != maya {
			t.Errorf("the row's on_behalf_of_id is %q, want %s, the principal keyed maya.chen: %v", row.onBehalfOf, maya, row)
		}
	})

	// The stack under Entra's claim map, started the first time a scenario asks.
	var entra struct {
		tried bool
		stack *stack
	}
	underEntra := func(sub *testing.T) *stack {
		sub.Helper()
		if !entra.tried {
			entra.tried = true
			s := &stack{}
			t.Cleanup(s.close) // this test's, so both scenarios share the stack
			s.startUnderClaimNames(sub, entraClaimNames)
			s.waitForModelCallsAllowed(sub, s.intakeAgentToken())
			entra.stack = s
		}
		if entra.stack == nil {
			sub.Fatal("the end-to-end stack under Entra's claim map didn't start; the first scenario that asked for it says why")
		}
		return entra.stack
	}

	t.Run("Entra's claim map", func(t *testing.T) {
		s := underEntra(t)
		s.wantSeededIdentity(t, applicantHelper, applicantHelper)
		s.wantSeededIdentity(t, "maya.chen", mayaSubject)

		what := "the say-hello request under Entra's claim map with a valid token whose azp is " + applicantHelper +
			" and that also carries scp " + callForUserScope + " and oid " + mayaSubject
		token := s.tokenWith(map[string]any{
			"azp": applicantHelper,
			"sub": "c0000000-0000-4000-8000-0000000000d4", // Maya's pairwise sub, which Entra's map doesn't read
			"scp": callForUserScope,
			"oid": mayaSubject,
		})
		row, ok := s.modelDecisionFor(t, what, token)
		if !ok {
			return
		}
		if row.actor != applicantHelper {
			t.Errorf("the row's actor_id is the principal keyed %q, want %s: %v", row.actor, applicantHelper, row)
		}
		if maya := s.principalID(t, "maya.chen"); row.onBehalfOf != maya {
			t.Errorf("the row's on_behalf_of_id is %q, want %s, the principal keyed maya.chen: %v", row.onBehalfOf, maya, row)
		}
		if code := s.reasonCodeOf(t, row.seq); code == "unknown_principal" {
			t.Errorf("the row's reason_code is unknown_principal, want any other: %v", row)
		}
	})

	t.Run("an app's own token names no person", func(t *testing.T) {
		s := underEntra(t)
		for _, c := range []struct {
			what   string
			claims map[string]any
		}{
			{
				"a valid token that carries oid " + appOIDCanary + " and roles [\"Gateway.Call\"] but no scp",
				map[string]any{"oid": appOIDCanary, "roles": []string{"Gateway.Call"}},
			},
			{
				"a valid token that carries oid " + appOIDCanary + ", scp / and idtyp app",
				map[string]any{"oid": appOIDCanary, "scp": "/", "idtyp": "app"},
			},
		} {
			what := "the say-hello request under Entra's claim map with " + c.what
			row, ok := s.modelDecisionFor(t, what, s.intakeAgentTokenWith(c.claims))
			if ok && row.onBehalfOf != "" {
				t.Errorf("the row for %s has on_behalf_of_id %s, want null: %v", what, row.onBehalfOf, row)
			}
		}
	})
}

// splitCELConditional splits a CEL conditional, cond ? then : otherwise, at its
// top-level ? and :. It reports false for anything else, a nested conditional
// included.
func splitCELConditional(expr string) (cond, then, otherwise string, ok bool) {
	parts := splitAtTopLevel(expr, '?')
	if len(parts) != 2 {
		return "", "", "", false
	}
	branches := splitAtTopLevel(parts[1], ':')
	if len(branches) != 2 {
		return "", "", "", false
	}
	return parts[0], branches[0], branches[1], true
}

// Tokens.

// tokenWith is a valid token of the stack's, its issuer, audience and an hour to
// run, with over laid on it.
func (s *stack) tokenWith(over map[string]any) string {
	c := s.claims()
	maps.Copy(c, over)
	return signer().sign(c)
}

// intakeAgentTokenWith is the intake agent's valid token, as intakeAgentToken makes
// it, with over laid on it.
func (s *stack) intakeAgentTokenWith(over map[string]any) string {
	c := map[string]any{
		"azp": s.intakeAgent,
		"sub": "c0000000-0000-4000-8000-0000000000a1", // the client's service account, as intakeAgentToken's
	}
	maps.Copy(c, over)
	return s.tokenWith(c)
}

// The decision log and the seed.

// modelDecisionFor sends the say-hello request for model-x with token to the model
// listener, whatever it answers, and returns the decisions.decision row written for
// it. It fails the test, and reports false, unless exactly one row shows within 5 s.
func (s *stack) modelDecisionFor(t *testing.T, what, token string) (decisionRow, bool) {
	t.Helper()
	mark := s.settledDecisionMark(t)
	resp := s.postChat(t, token, helloChat("model-x"))
	rows := s.decisionRowsWithin(t, mark, 5*time.Second)
	if len(rows) != 1 {
		t.Errorf("within 5 s decisions.decision gained %d rows for %s, which answered %s, want one: %v\nAuthorizer log:\n%s",
			len(rows), what, resp.show(), rows, tail(s.logs(s.authorizer)))
		return decisionRow{}, false
	}
	return rows[0], true
}

// reasonCodeOf is the reason_code of the decision row numbered seq, or "" when it's
// null.
func (s *stack) reasonCodeOf(t *testing.T, seq int64) string {
	t.Helper()
	var code string
	if err := s.db.QueryRow(t.Context(),
		`SELECT coalesce(reason_code, '') FROM decisions.decision WHERE seq = $1`, seq).Scan(&code); err != nil {
		t.Fatalf("read decision #%d's reason_code: %v", seq, err)
	}
	return code
}

// wantSeededIdentity stops the test unless the seed gives the principal keyed key
// one identity with subject under the stack's issuer, because a scenario that names
// the subject the seed gives it can show nothing without one.
func (s *stack) wantSeededIdentity(t *testing.T, key, subject string) {
	t.Helper()
	var n int
	if err := s.db.QueryRow(t.Context(), `
		SELECT count(*)
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2 AND i.subject = $3`, key, s.issuer, subject).Scan(&n); err != nil {
		t.Fatalf("read the seed's identities: %v", err)
	}
	if n != 1 {
		t.Fatalf("the seed gives the principal keyed %s %d identities with subject %s under %s, want one", key, n, subject, s.issuer)
	}
}

// A stack under another claim map.

// startUnderClaimNames brings the stack up as start does, with its gateway under
// claims rather than the laptop's claim map. It copies start and startGateway,
// whose claim map is fixed, and publishes only the model listener, which is the one
// whose decisions these scenarios read.
func (s *stack) startUnderClaimNames(t *testing.T, claims claimNames) {
	t.Helper()
	laptop := loadCompose(t, laptopEnvExample, laptopCompose)
	laptopGateway := environment(laptop.service(t, "agentgateway"))
	s.issuer = cmp.Or(laptopGateway["AGENTGATEWAY_JWT_ISSUER"], fallbackIssuer)
	s.audience = cmp.Or(laptopGateway["AGENTGATEWAY_JWT_AUDIENCE"], fallbackAudience)

	s.network = "auro-114-" + randomHex(6)
	mustDocker(t, "network", "create", "--label", testLabel, s.network)
	s.onClose(func() { detached("network", "rm", s.network) })

	// The stub first, because the gateway reads the key set as it starts.
	s.stub = s.run(t, container{
		image:   stubImage(t),
		aliases: []string{caseSystemHost, "models", "issuer"},
		env:     map[string]string{"STUB_JWKS": string(signer().jwks())},
	})
	s.startPostgres(t, laptop)
	s.startAuthorizer(t, laptop)

	config := stubbedConfig(t)
	env := s.gatewayEnv(t, config, laptopGateway)
	env["AGENTGATEWAY_AGENT_CLAIM"] = claims.agent
	env["AGENTGATEWAY_PERSON_CLAIM"] = claims.person
	env["AGENTGATEWAY_DELEGATION_CLAIM"] = claims.delegation
	s.gateway = s.run(t, container{
		image:   ensureImage(t, text(laptop.service(t, "agentgateway")["image"])),
		aliases: []string{"agentgateway"},
		env:     env,
		publish: []string{"4000"},
		args:    []string{"-f", "/config.yaml"},
		files:   map[string][]byte{"/config.yaml": config},
	})
	s.modelBase = "http://" + hostPort(t, s.gateway, "4000")
	s.waitFor(t, "the gateway", s.gateway, 30*time.Second, func() bool {
		return listening(http.MethodGet, s.modelBase+"/v1/models")
	})
}
