package registry

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/page"
	"github.com/Type-B-Digital/auro/internal/registry/internal/queries"
)

// ErrNotFound is a policy key with no row.
var ErrNotFound = errors.New("registry: no such policy")

// Reader reads the registry for the console (AURO-162): the summary's counts
// and the policies.
type Reader struct {
	q *queries.Queries
}

func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{q: queries.New(pool)}
}

// AIInUse is the active apps, agents and vendor agents, observed ones included,
// less the principals Auro makes for itself.
type AIInUse struct {
	Apps         int32
	Agents       int32
	VendorAgents int32
}

// AIInUse counts the AI in use now.
func (r *Reader) AIInUse(ctx context.Context) (AIInUse, error) {
	rows, err := r.q.AIInUse(ctx)
	if err != nil {
		return AIInUse{}, fmt.Errorf("registry: count the AI in use: %w", err)
	}
	var n AIInUse
	for _, row := range rows {
		switch row.Type {
		case "app":
			n.Apps = row.N
		case "agent":
			n.Agents = row.N
		case "vendor_agent":
			n.VendorAgents = row.N
		default:
			// The query counts only these three, so another type is a query that
			// stopped filtering, not a fourth kind of AI.
			return AIInUse{}, fmt.Errorf("registry: AI in use counted a %s", row.Type)
		}
	}
	return n, nil
}

// PolicyCounts is the active policies by origin, the Auro defaults not applied, and the
// active rules that active policies hold: in use when at least one does, and
// shared when two or more do.
type PolicyCounts struct {
	ActiveAuroDefault int32
	ActiveCustom      int32
	NotApplied        int32
	RulesInUse        int32
	RulesShared       int32
}

// PolicyCounts counts the policies and their rules now.
func (r *Reader) PolicyCounts(ctx context.Context) (PolicyCounts, error) {
	row, err := r.q.PolicyCounts(ctx)
	if err != nil {
		return PolicyCounts{}, fmt.Errorf("registry: count the policies: %w", err)
	}
	return PolicyCounts(row), nil
}

// ApplyRecord is the apply that last wrote a row: which commit of which repository,
// and when it finished, nil while it runs.
type ApplyRecord struct {
	ID         uuid.UUID
	Repo       *string
	Ref        *string
	CommitSHA  string
	FinishedAt *time.Time
}

// PolicySummary is one policy, as a list shows it. MapsTo is empty, never nil,
// when the policy names no regulation (ListPolicies coalesces a NULL maps_to), and LastApply is nil when no apply has
// written it.
type PolicySummary struct {
	ID          uuid.UUID
	Key         string
	Name        *string
	Origin      string
	Version     *string
	BaseVersion *string
	MapsTo      []string
	Status      string
	RuleCount   int32
	LastApply   *ApplyRecord
}

// PolicyRule is one rule as a policy holds it. Effect and Action are "" when the
// rule names none. Cedar is the rule's source, its annotations included.
type PolicyRule struct {
	ID                uuid.UUID
	Key               string
	Position          *int32
	Description       *string
	Effect            string
	Action            string
	Cedar             *string
	ActivePolicyCount int32
}

// PolicyDetail is one policy with every rule it holds, whatever the rule's
// status, in the policy's order. Rules is empty, never nil, for a policy with
// none.
type PolicyDetail struct {
	PolicySummary
	Rules []PolicyRule
}

// Policies is up to limit policies in key order, after after, with any of
// statuses or every status when statuses is empty, and the cursor for the next
// page, which is nil on the last one. statuses and limit are already checked by
// the API.
func (r *Reader) Policies(ctx context.Context, statuses []string, after *page.KeyCursor, limit int) ([]PolicySummary, *page.KeyCursor, error) {
	// One more than limit, to know whether there's a next page.
	params := queries.ListPoliciesParams{Statuses: statuses, RowLimit: int32(limit + 1)}
	if params.Statuses == nil {
		params.Statuses = []string{}
	}
	if after != nil {
		params.Paged, params.AfterKey = true, after.Key
	}
	rows, err := r.q.ListPolicies(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: list the policies: %w", err)
	}
	var next *page.KeyCursor
	if len(rows) > limit {
		rows = rows[:limit]
		next = &page.KeyCursor{Key: rows[limit-1].Key}
	}
	policies := make([]PolicySummary, len(rows))
	for i, row := range rows {
		policies[i] = policySummary(row)
	}
	return policies, next, nil
}

// Policy is the policy with key, whatever its status, or ErrNotFound. A key
// Postgres can't hold as text, invalid UTF-8 or a NUL, is ErrNotFound without a
// query, since no row has it and Postgres would refuse it as an error.
func (r *Reader) Policy(ctx context.Context, key string) (PolicyDetail, error) {
	if !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
		return PolicyDetail{}, ErrNotFound
	}
	row, err := r.q.GetPolicy(ctx, key)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return PolicyDetail{}, ErrNotFound
	case err != nil:
		return PolicyDetail{}, fmt.Errorf("registry: get the policy: %w", err)
	}
	rows, err := r.q.PolicyRules(ctx, row.ID)
	if err != nil {
		return PolicyDetail{}, fmt.Errorf("registry: read the policy's rules: %w", err)
	}
	rules := make([]PolicyRule, len(rows))
	for i, ru := range rows {
		rules[i] = PolicyRule{
			ID: ru.ID, Key: ru.Key, Position: ru.Position, Description: ru.Description,
			Effect: ru.Effect, Action: ru.Action, Cedar: ru.Condition, ActivePolicyCount: ru.ActivePolicyCount,
		}
	}
	return PolicyDetail{PolicySummary: policySummary(queries.ListPoliciesRow(row)), Rules: rules}, nil
}

func policySummary(row queries.ListPoliciesRow) PolicySummary {
	p := PolicySummary{
		ID: row.ID, Key: row.Key, Name: row.Name, Origin: row.Origin, Version: row.Version,
		BaseVersion: row.BaseVersion, MapsTo: row.MapsTo, Status: row.Status, RuleCount: row.RuleCount,
	}
	if row.ApplyID != nil {
		p.LastApply = &ApplyRecord{
			ID: *row.ApplyID, Repo: row.ApplyRepo, Ref: row.ApplyRef,
			CommitSHA: deref(row.ApplyCommitSha), FinishedAt: row.ApplyFinishedAt,
		}
	}
	return p
}

// deref is "" for nil. A left-joined apply's commit_sha is only nil when there is
// no apply, which policySummary checks first.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// AgentSummary is one agent or vendor agent, as a list shows it. Key and
// DisplayName are nil for one Auro observed and nobody declared, ExternalID is
// the subject of its earliest identity, nil when it has none, and Owner is nil
// when it has no owner.
type AgentSummary struct {
	ID          uuid.UUID
	Type        string
	Key         *string
	DisplayName *string
	ExternalID  *string
	Owner       *PrincipalRef
	Source      string
	FirstSeenAt *time.Time
}

// McpServerSummary is one system with a tool Auro can route, as a list shows it.
// ToolCount counts its active tools with a route.
type McpServerSummary struct {
	ID          uuid.UUID
	Key         *string
	DisplayName *string
	Owner       *PrincipalRef
	Source      string
	ToolCount   int32
}

// Agents is up to limit active agents and vendor agents, by key, then id, with
// the keyless ones last, after after, with any of sources or every source when
// sources is empty, and the cursor for the next page, which is nil on the last
// one. sources and limit are already checked by the API.
func (r *Reader) Agents(ctx context.Context, sources []string, after *page.KeyIDCursor, limit int) ([]AgentSummary, *page.KeyIDCursor, error) {
	// One more than limit, to know whether there's a next page.
	params := queries.ListAgentsParams{Sources: sources, RowLimit: int32(limit + 1)}
	if params.Sources == nil {
		params.Sources = []string{}
	}
	if after != nil {
		params.Paged, params.AfterKey, params.AfterID = true, after.Key, after.ID
	}
	rows, err := r.q.ListAgents(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: list the agents: %w", err)
	}
	var next *page.KeyIDCursor
	if len(rows) > limit {
		rows = rows[:limit]
		next = &page.KeyIDCursor{Key: rows[limit-1].Key, ID: rows[limit-1].ID}
	}
	agents := make([]AgentSummary, len(rows))
	for i, row := range rows {
		agents[i] = AgentSummary{
			ID: row.ID, Type: row.Type, Key: row.Key, DisplayName: row.DisplayName, ExternalID: row.ExternalID,
			Owner:  NewPrincipalRef(row.OwnerID, row.OwnerType, row.OwnerDisplayName),
			Source: row.Source, FirstSeenAt: row.FirstSeenAt,
		}
	}
	return agents, next, nil
}

// McpServers is up to limit active systems with at least one active tool Auro
// can route, by key, then id, with the keyless ones last, after after, and the
// cursor for the next page, which is nil on the last one. limit is already
// checked by the API.
func (r *Reader) McpServers(ctx context.Context, after *page.KeyIDCursor, limit int) ([]McpServerSummary, *page.KeyIDCursor, error) {
	params := queries.ListMcpServersParams{RowLimit: int32(limit + 1)}
	if after != nil {
		params.Paged, params.AfterKey, params.AfterID = true, after.Key, after.ID
	}
	rows, err := r.q.ListMcpServers(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: list the MCP servers: %w", err)
	}
	var next *page.KeyIDCursor
	if len(rows) > limit {
		rows = rows[:limit]
		next = &page.KeyIDCursor{Key: rows[limit-1].Key, ID: rows[limit-1].ID}
	}
	servers := make([]McpServerSummary, len(rows))
	for i, row := range rows {
		servers[i] = McpServerSummary{
			ID: row.ID, Key: row.Key, DisplayName: row.DisplayName,
			Owner:  NewPrincipalRef(row.OwnerID, row.OwnerType, row.OwnerDisplayName),
			Source: row.Source, ToolCount: row.ToolCount,
		}
	}
	return servers, next, nil
}
