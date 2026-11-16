//go:build acceptance

package gatewayjwt

import (
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The person's values the scenarios name.
const (
	// mayaChen is the seeded person an agent acts for, by registry key.
	mayaChen = "maya.chen"

	// mayaSubject is the subject the seed gives maya.chen under its issuer: her
	// realm user's sub on a laptop (design.md, "Checked on 13 Nov"), and the oid
	// "Entra's claim map" sends.
	mayaSubject = "a0000000-0000-4000-8000-000000000001"

	// applicantHelper is the seeded vendor agent's key, and its subject when
	// auro.seed_applicant_helper_client_id isn't set.
	applicantHelper = "applicant-helper"

	// appOIDCanary is the oid of the app's own tokens "an app's own token names no
	// person" sends, a service principal's.
	appOIDCanary = "sp-oid-canary-2b9c"
)

// entraClaims are Entra's names, which UAT sets (design.md, decision 4).
var entraClaims = claimMap{agent: "azp", person: "oid", delegation: "scp"}

// personCondition is the one condition under which the shipped files send a person,
// as design.md's decision 4 writes it: the delegation claim, a non-empty person
// claim, and no idtyp of app. agentgateway expands both variables when it loads the
// file, so the condition reads the deployment's names as string literals.
const personCondition = `"${AGENTGATEWAY_DELEGATION_CLAIM}" in jwt && "${AGENTGATEWAY_PERSON_CLAIM}" in jwt && jwt["${AGENTGATEWAY_PERSON_CLAIM}"] != "" && !(has(jwt.idtyp) && jwt.idtyp == "app")`

// personIdentityValues are the person's two identity values, by what each is built
// from on a person's token. On any other token each is "".
var personIdentityValues = [][2]string{
	{"auro_obo_issuer", "jwt.iss"},
	{"auro_obo_subject", `jwt["${AGENTGATEWAY_PERSON_CLAIM}"]`},
}

// Requirement: The Authorizer gets the person from a user's token.
//
// "the decision names the person" runs the end-to-end stack under the laptop's claim
// map. "Entra's claim map" and "an app's own token names no person" share one stack
// under Entra's, as design.md's test strategy has it. Each person's subject or oid
// sent here joins the gateway's sensitive values, so its log is checked for them when
// the stack is removed, as every gateway these tests start is a case of "what the log
// holds".
func TestTheAuthorizerGetsThePersonFromAUsersToken(t *testing.T) {
	t.Run("the config", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			for _, name := range gatewayNames(t, file, doc) {
				wantThePersonValues(t, file+"'s gateways."+name, dig(doc, "gateways", name))
			}
		}
	})

	t.Run("the decision names the person", func(t *testing.T) {
		st := newStack(t)
		wantSeededSubject(t, st.db, mayaChen, st.keys.issuer, mayaSubject)
		st.gateway.sensitive["the person's sub"] = mayaSubject
		st.ready(t)

		what := "the say-hello request for model-x with a valid token that also carries sid and has sub " + mayaSubject
		token := st.keys.token(map[string]any{"sid": "northwind-session-" + randomHex(4), "sub": mayaSubject})
		row, ok := oneDecisionFor(t, st, what, token)
		if !ok {
			return
		}
		wantPrincipal(t, st, "actor_id", row.actorID, intakeAgent)
		wantPrincipal(t, st, "on_behalf_of_id", row.onBehalfOfID, mayaChen)
	})

	entra := newStackWithClaims(t, entraClaims)
	entra.gateway.sensitive["the person's oid"] = mayaSubject
	entra.gateway.sensitive["the app's oid"] = appOIDCanary
	entra.ready(t)

	t.Run("Entra's claim map", func(t *testing.T) {
		wantSeededSubject(t, entra.db, applicantHelper, entra.keys.issuer, applicantHelper)
		wantSeededSubject(t, entra.db, mayaChen, entra.keys.issuer, mayaSubject)

		what := "the say-hello request under Entra's claim map with a valid token whose azp is " + applicantHelper +
			" and that also carries scp " + delegatedScope + " and oid " + mayaSubject
		token := entra.keys.token(map[string]any{"azp": applicantHelper, "scp": delegatedScope, "oid": mayaSubject})
		row, ok := oneDecisionFor(t, entra, what, token)
		if !ok {
			return
		}
		wantPrincipal(t, entra, "actor_id", row.actorID, applicantHelper)
		wantPrincipal(t, entra, "on_behalf_of_id", row.onBehalfOfID, mayaChen)
		if row.reasonCode == "unknown_principal" {
			t.Errorf("the row's reason_code is unknown_principal, want any other. The Applicant helper is a vendor_agent, "+
				"so the gateway's actor may not resolve as its registered type (AURO-19's group 2b, #241):\n%s", entra.diagnose())
		}
	})

	t.Run("an app's own token names no person", func(t *testing.T) {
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
			row, ok := oneDecisionFor(t, entra, what, entra.keys.token(c.claims))
			if ok && row.onBehalfOfID != "" {
				t.Errorf("the row for %s has on_behalf_of_id %s, want null", what, row.onBehalfOfID)
			}
		}
	})
}

// wantThePersonValues wants a gateway's auro metadata to build each of the person's
// two values from personIdentityValues under personCondition, the same condition for
// both, and as "" otherwise.
func wantThePersonValues(t *testing.T, where string, gw any) {
	t.Helper()
	expr := text(dig(gw, "extAuthz", "protocol", "grpc", "metadata", "auro"))
	got, ok := celMap(expr)
	if !ok {
		t.Errorf("%s's auro metadata is %q, want one CEL map of the four values", where, expr)
		return
	}
	var conditions []string
	for _, want := range personIdentityValues {
		key, from := want[0], want[1]
		value, set := got[key]
		if !set {
			t.Errorf("%s's auro metadata builds no %s", where, key)
			continue
		}
		cond, then, otherwise, ok := splitTernary(value)
		if !ok {
			t.Errorf("%s's auro metadata builds %s as %s, want %s ? %s : \"\"", where, key, value, personCondition, from)
			continue
		}
		conditions = append(conditions, normalCEL(cond))
		if normalCEL(cond) != normalCEL(personCondition) {
			t.Errorf("%s's auro metadata sends %s under the condition %s, want %s", where, key, cond, personCondition)
		}
		if normalCEL(then) != normalCEL(from) {
			t.Errorf("%s's auro metadata builds %s from %s on a person's token, want %s", where, key, then, from)
		}
		if normalCEL(otherwise) != `""` {
			t.Errorf("%s's auro metadata builds %s as %s on any other token, want \"\"", where, key, otherwise)
		}
	}
	if len(conditions) == 2 && conditions[0] != conditions[1] {
		t.Errorf("%s's auro metadata sends auro_obo_issuer and auro_obo_subject under different conditions, want one", where)
	}
}

// splitTernary splits a CEL conditional, cond ? then : otherwise, at its top-level ?
// and :. It reports false for anything else, a nested conditional included.
func splitTernary(expr string) (cond, then, otherwise string, ok bool) {
	parts := splitTopLevel(expr, '?')
	if len(parts) != 2 {
		return "", "", "", false
	}
	branches := splitTopLevel(parts[1], ':')
	if len(branches) != 2 {
		return "", "", "", false
	}
	return parts[0], branches[0], branches[1], true
}

// oneDecisionFor sends the say-hello request for model-x with token through st's
// gateway, whatever it answers, and returns the decisions.decision row written for
// it. It fails the test, and reports false, unless exactly one row shows within 5 s.
func oneDecisionFor(t *testing.T, st *stack, what, token string) (decisionRow, bool) {
	t.Helper()
	before := st.lastSeq(t)
	resp := st.gateway.chat(t, sayHello("model-x"), token, nil)
	rows := st.waitForDecisions(t, before)
	if len(rows) != 1 {
		t.Errorf("within 5 s decisions.decision gained %d rows for %s, which answered %d, want one: %+v\n%s\n%s",
			len(rows), what, resp.status, rows, resp.body, st.diagnose())
		return decisionRow{}, false
	}
	return rows[0], true
}

// wantPrincipal wants a decision row's column to hold the id of the principal keyed
// key.
func wantPrincipal(t *testing.T, st *stack, column, got, key string) {
	t.Helper()
	if want := principalID(t, st.db, key); got != want {
		t.Errorf("the row's %s is %q, want %s, the principal keyed %s", column, got, want, key)
	}
}

// wantSeededSubject stops the test unless the seed gives the principal keyed key one
// identity with subject under issuer, because a scenario that names the subject the
// seed gives it can't show anything without one.
func wantSeededSubject(t *testing.T, d *dbtest.DB, key, issuer, subject string) {
	t.Helper()
	n := countRows(t, d, `
		SELECT count(*)
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2 AND i.subject = $3`, key, issuer, subject)
	if n != 1 {
		t.Fatalf("the seed gives the principal keyed %s %d identities with subject %s under %s, want one", key, n, subject, issuer)
	}
}

// newStackWithClaims is newStack's end-to-end stack with its gateway under claims
// rather than the laptop's claim map. It copies newStack, which takes no claim map.
func newStackWithClaims(t *testing.T, claims claimMap) *stack {
	t.Helper()
	st := &stack{keys: newKeyServer(t), stub: newStub(t)}
	image := authorizerImage(t)

	st.db = dbtest.New(t)
	setDatabaseSetting(t, st.db, "auro.seed_issuer", st.keys.issuer)
	st.db.Seed(t)
	// The login the local stack gives the Authorizer, in role auro_authorizer.
	password := randomHex(16)
	mustExec(t, st.db, "CREATE ROLE auro_authorizer_login LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")

	st.authorizer = newContainer(t, "the Authorizer",
		"--add-host", "host.docker.internal:host-gateway",
		"--env-file", writeEnvFile(t, map[string]string{"DATABASE_URL": authorizerURL(t, st.db.URL, password)}),
		image)
	st.authorizer.start(t)
	st.waitHealthy(t)

	st.gateway = startGateway(t, gatewayRun{
		config: stackConfig(t, st.stub),
		env:    claims.set(stackEnv(st.keys)),
		hosts:  map[string]string{"authorizer": st.authorizer.ip(t)},
	})
	st.stub.reset()
	return st
}
