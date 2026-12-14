package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// access is who may call one operation, and the title anyone else is refused
// with. It's one of four kinds: roles names the roles a session needs,
// anySession lets every signed-in person through, connectToken lets through
// Connect's service token and no session, and botToken the Teams bot's token
// and no session.
type access struct {
	roles        []generated.Role
	anySession   bool
	connectToken bool
	botToken     bool
	title        string
}

// connectOnlyTitle is what a session gets on one of Connect's operations.
const connectOnlyTitle = "Only Auro Connect can use this operation."

// forConnect is the entry of each of Connect's operations.
var forConnect = access{connectToken: true, title: connectOnlyTitle}

// botOnlyTitle is what anyone but the bot gets on one of its operations.
const botOnlyTitle = "Only the Teams bot can use this operation."

// forBot is the entry of each of the Teams bot's operations.
var forBot = access{botToken: true, title: botOnlyTitle}

var readers = []generated.Role{generated.Admin, generated.Auditor}

// deciders may approve and deny in the console, if they're also in the
// approval's pool, which approvals.Decide checks.
var deciders = []generated.Role{generated.Admin, generated.Approver}

// roleTable is keyed by the Go method name the strict handler passes, not the
// OpenAPI operation id (AURO-64's design.md). Go checks the role, and the console
// only hides what a role can't use (ADR-017). Auditors read approvals because
// status=approved is an audit view; approve and deny need admin or approver.
var roleTable = map[string]access{
	"ApprovalsApprove": {roles: deciders, title: "Approving needs the admin or approver role."},
	"ApprovalsDeny":    {roles: deciders, title: "Denying needs the admin or approver role."},
	// The Teams bot's answers (AURO-28), which only the internal listener serves.
	"ApprovalNotificationsApprove": forBot,
	"ApprovalNotificationsDeny":    forBot,

	// /api/v1/me skips requireAnyRole on purpose, so a session with no role can
	// still learn that it has none.
	"GetMe":                 {anySession: true},
	"DecisionsList":         {roles: readers, title: "The decision list needs the admin or auditor role."},
	"DecisionsGet":          {roles: readers, title: "A decision's detail needs the admin or auditor role."},
	"ApprovalsList":         {roles: []generated.Role{generated.Admin, generated.Approver, generated.Auditor}, title: "The approvals inbox needs the admin, approver or auditor role."},
	"EvidencePacksList":     {roles: readers, title: "Evidence packs need the admin or auditor role."},
	"EvidencePacksDownload": {roles: readers, title: "Downloading an evidence pack needs the admin or auditor role."},
	// Connect's runs (AURO-76). requireConnect lets a session nowhere near them,
	// and these entries hold that without the mux.
	"ConnectRunsCreate":          forConnect,
	"ConnectRunsPutLabels":       forConnect,
	"ConnectRunsPutInteractions": forConnect,
	"ConnectRunsSucceed":         forConnect,
	"ConnectRunsFail":            forConnect,
	// The summary (AURO-162), for the Overview and the Policies screen.
	"GetSummary": {roles: readers, title: "The summary needs the admin or auditor role."},
	// Policies (AURO-162). A rule's Cedar source is policy, not decision content,
	// and only these roles read it (AURO-161, decision 7).
	"PoliciesList": {roles: readers, title: "Policies need the admin or auditor role."},
	"PoliciesGet":  {roles: readers, title: "A policy's detail needs the admin or auditor role."},
	// The deployment's display values, for every signed-in person with a role: the
	// sidebar shows them on every screen (AURO-161, decision 4).
	"GetDeployment": {anySession: true},
	// Rules, agents and MCP servers (AURO-208), for the readers from the start.
	// They answer 503 until served (unbuilt.go), and serving them doesn't change
	// these entries.
	"RulesList":      {roles: readers, title: "Rules need the admin or auditor role."},
	"RulesGet":       {roles: readers, title: "A rule's detail needs the admin or auditor role."},
	"AgentsList":     {roles: readers, title: "Agents need the admin or auditor role."},
	"McpServersList": {roles: readers, title: "MCP servers need the admin or auditor role."},
}

// requireRole refuses a session without one of the operation's roles with 403
// no-role, Connect's token on any operation but its own five, with its own
// title, and an operation with no entry in roleTable for everyone, so a new
// operation can't go out open by mistake. It runs after validate, so a bad
// parameter is a 400 first. It writes the Problem itself and returns no response,
// so the strict handler writes nothing more.
func requireRole(next generated.StrictHandlerFunc, operation string) generated.StrictHandlerFunc {
	a, known := roleTable[operation]
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		if known && a.allows(ctx) {
			return next(ctx, w, r, request)
		}
		title := a.title
		switch {
		case !known:
			title = "No role may use this part of Auro yet."
		case isConnect(ctx) && !a.connectToken:
			title = "Auro Connect can't use this operation."
		case isBot(ctx) && !a.botToken:
			title = "The Teams bot can't use this operation."
		}
		writeProblem(w, http.StatusForbidden, typeNoRole, title)
		return nil, nil
	}
}

// allows checks Connect's marker first: a request that carries it passes a
// connectToken entry and no other, anySession ones included, and a request
// without it never passes a connectToken entry. The bot's marker works the same
// way with botToken entries. After that it checks roles only.
// requireSession, earlier on every session route, is what refuses a request with
// no session.
func (a access) allows(ctx context.Context) bool {
	if isConnect(ctx) || a.connectToken {
		return isConnect(ctx) && a.connectToken
	}
	if isBot(ctx) || a.botToken {
		return isBot(ctx) && a.botToken
	}
	if a.anySession {
		return true
	}
	s, _ := sessionFrom(ctx)
	return slices.ContainsFunc(s.Roles, func(role string) bool { return slices.Contains(a.roles, generated.Role(role)) })
}
