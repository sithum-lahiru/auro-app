// Package decisionlog writes the decision log: one row for each decision the
// Authorizer makes, metadata only (ADR-021, ADR-022), and reads it for the
// console. Nothing else inserts into decisions.decision.
package decisionlog

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/decisionlog/internal/queries"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// Record is one decision as the log stores it: metadata only (ADR-022).
type Record struct {
	At          time.Time
	Request     policy.Request // its ApprovalToken is never read
	Decision    policy.Decision
	DataClasses []policy.DataClass
	Latency     time.Duration
}

// Writer appends to the decision log.
type Writer struct {
	pool *pgxpool.Pool
}

// NewWriter takes a pool whose login holds auro_authorizer.
func NewWriter(pool *pgxpool.Pool) *Writer {
	return &Writer{pool: pool}
}

// Resolved is the ids a row names, as Append found them in its transaction:
// the actor and the person acted for observed, the rest looked up by key.
type Resolved struct {
	Actor         uuid.UUID
	OnBehalfOf    *uuid.UUID
	Resource      *uuid.UUID // nil when the registry holds no such resource
	WinningRule   *uuid.UUID // nil when no rule decided
	WinningPolicy *uuid.UUID
}

// Append writes one row in its own transaction. It resolves the row's ids
// first, registry.ObservePrincipal finding or adding its actor and its person,
// then runs before with them, then inserts the row. So whatever before writes
// names exactly the ids the row records. before's error rolls everything back,
// and Append returns it as it is, so errors.Is sees through.
func (w *Writer) Append(ctx context.Context, rec Record, before func(pgx.Tx, Resolved) error) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		row, ids, err := build(ctx, tx, rec)
		if err != nil {
			return err
		}
		if before != nil {
			if err := before(tx, ids); err != nil {
				return err
			}
		}
		if err := queries.New(tx).InsertDecision(ctx, row); err != nil {
			return fmt.Errorf("decisionlog: write the decision: %w", err)
		}
		return nil
	})
}

// build fills a row's columns as AURO-89's "Where each decision column comes
// from" says, resolving each key to its id, and returns the ids it resolved.
func build(ctx context.Context, tx pgx.Tx, rec Record) (queries.InsertDecisionParams, Resolved, error) {
	r, d := rec.Request, rec.Decision
	var none queries.InsertDecisionParams
	var noIDs Resolved

	// An identity nobody holds yet is recorded as the way in knew it: the
	// gateway verified a token, and the hook and Connect took a vendor's word.
	kind := "vendor"
	if r.EntryPoint == policy.EntryPointGateway {
		kind = "oidc"
	}
	actor, err := registry.ObservePrincipal(ctx, tx, r.Actor.Type, r.Actor.Issuer, r.Actor.Subject, kind)
	if err != nil {
		return none, noIDs, fmt.Errorf("decisionlog: the actor: %w", err)
	}
	var person *uuid.UUID
	if p := r.OnBehalfOf; p != nil {
		id, err := registry.ObservePrincipal(ctx, tx, p.Type, p.Issuer, p.Subject, kind)
		if err != nil {
			return none, noIDs, fmt.Errorf("decisionlog: the person acted for: %w", err)
		}
		person = &id
	}

	ids, err := lookUp(ctx, queries.New(tx), r, d)
	if err != nil {
		return none, noIDs, err
	}
	// What was asked for may be unknown, or held under another type, and the
	// row still records the decision. A routed model is always registered.
	resource := ids.resource(r)
	var routedTo *uuid.UUID
	if d.RoutedTo != "" {
		id, err := ids.must(string(policy.ResourceModel), d.RoutedTo)
		if err != nil {
			return none, noIDs, err
		}
		routedTo = &id
	}
	var winningRule, winningPolicy *uuid.UUID
	if d.Winning.Rule != "" {
		m, err := ids.match(d.Winning)
		if err != nil {
			return none, noIDs, err
		}
		winningRule, winningPolicy = &m.RuleID, &m.PolicyID
	}
	matched := make([]match, 0, len(d.Matched))
	for _, pm := range d.Matched {
		m, err := ids.match(pm)
		if err != nil {
			return none, noIDs, err
		}
		matched = append(matched, m)
	}

	// Matches and refs are strings, ids and bools, which always encode.
	matchedJSON, _ := json.Marshal(matched)
	refs, _ := object(r.Refs)
	findings, err := object(r.Findings)
	if err != nil {
		return none, noIDs, fmt.Errorf("decisionlog: encode findings: %w", err)
	}
	classes := make([]string, len(rec.DataClasses))
	for i, c := range rec.DataClasses {
		classes[i] = string(c)
	}
	latency := int32(rec.Latency.Milliseconds())

	resolved := Resolved{
		Actor: actor, OnBehalfOf: person, Resource: resource, WinningRule: winningRule, WinningPolicy: winningPolicy,
	}
	return queries.InsertDecisionParams{
		ID:              d.ID,
		At:              rec.At,
		EntryPoint:      string(r.EntryPoint),
		Kind:            string(r.Kind),
		ActorID:         actor,
		OnBehalfOfID:    person,
		Identification:  string(r.Identification),
		Action:          string(r.Action),
		ResourceID:      resource,
		RoutedToID:      routedTo,
		DataClasses:     classes,
		Result:          string(d.Result),
		Reason:          d.Reason,
		ReasonCode:      nullable(d.ReasonCode),
		WinningRuleID:   winningRule,
		WinningPolicyID: winningPolicy,
		Matched:         matchedJSON,
		ApplyID:         nullable(d.ApplyID),
		ApprovalID:      nullable(d.ApprovalID),
		SupersedesID:    nullable(r.SupersedesID),
		InteractionID:   nullable(r.InteractionID),
		TraceID:         nullable(r.TraceID),
		Refs:            refs,
		Findings:        findings,
		LatencyMs:       &latency,
	}, resolved, nil
}

// found is what one IDsByKey read returned, keyed by kind and key, such as
// "rule model-approval". A resource's kind is its type, or connector_tool.
type found map[string]uuid.UUID

// lookUp reads every id the row names by key, in one query.
func lookUp(ctx context.Context, q *queries.Queries, r policy.Request, d policy.Decision) (found, error) {
	var arg queries.IDsByKeyParams
	if res := r.Resource; res != nil && res.Key != "" {
		arg.ResourceKeys = append(arg.ResourceKeys, res.Key)
	} else if res != nil {
		arg.Connector, arg.ToolName = res.Tool.Connector, res.Tool.Name
	}
	if d.RoutedTo != "" {
		arg.ResourceKeys = append(arg.ResourceKeys, d.RoutedTo)
	}
	// A decision no rule made has a zero Winning, whose empty keys match nothing.
	for _, m := range append([]policy.Match{d.Winning}, d.Matched...) {
		arg.RuleKeys = append(arg.RuleKeys, m.Rule)
		arg.PolicyKeys = append(arg.PolicyKeys, m.Policy)
	}

	rows, err := q.IDsByKey(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("decisionlog: look the keys up: %w", err)
	}
	f := make(found, len(rows))
	for _, row := range rows {
		f[row.Kind+" "+row.Key] = row.ID
	}
	return f, nil
}

// resource is the id of what r asks for, or nil when the registry holds none:
// by type and key, or a tool by its connector and name.
func (f found) resource(r policy.Request) *uuid.UUID {
	res := r.Resource
	if res == nil {
		return nil
	}
	key := string(res.Type) + " " + res.Key
	if res.Key == "" {
		key = "connector_tool " + res.Tool.Name
	}
	if id, ok := f[key]; ok {
		return &id
	}
	return nil
}

// Bound is who and what a request names, read without writing anything. An
// actor or person the registry hasn't seen is nil. A request that names a
// person nil here binds to nothing, never to "no person", so a caller tests
// for it before matching anything against these ids.
type Bound struct {
	Actor      *uuid.UUID
	OnBehalfOf *uuid.UUID
	Resource   *uuid.UUID
}

// Lookup finds r's actor, person and resource as Append would, read-only: it
// never observes a principal, so a check adds nobody before a row does. db is a
// pool or a transaction.
func Lookup(ctx context.Context, db registry.DB, r policy.Request) (Bound, error) {
	var b Bound
	id, found, err := registry.FindPrincipal(ctx, db, r.Actor.Issuer, r.Actor.Subject)
	if err != nil {
		return Bound{}, fmt.Errorf("decisionlog: look up the actor: %w", err)
	}
	if found {
		b.Actor = &id
	}
	if p := r.OnBehalfOf; p != nil {
		id, found, err := registry.FindPrincipal(ctx, db, p.Issuer, p.Subject)
		if err != nil {
			return Bound{}, fmt.Errorf("decisionlog: look up the person acted for: %w", err)
		}
		if found {
			b.OnBehalfOf = &id
		}
	}
	if r.Resource != nil {
		// A zero decision names no rule, policy or route, so this reads only the
		// resource.
		ids, err := lookUp(ctx, queries.New(db), r, policy.Decision{})
		if err != nil {
			return Bound{}, err
		}
		b.Resource = ids.resource(r)
	}
	return b, nil
}

// must is the id of a key that always resolves, because the registry retires
// rows and never deletes them. A miss is an error, and no row is written.
func (f found) must(kind, key string) (uuid.UUID, error) {
	id, ok := f[kind+" "+key]
	if !ok {
		return uuid.Nil, fmt.Errorf("decisionlog: the registry holds no %s keyed %q", kind, key)
	}
	return id, nil
}

// match is one entry of the matched column.
type match struct {
	RuleID     uuid.UUID     `json:"rule_id"`
	PolicyID   uuid.UUID     `json:"policy_id"`
	Effect     policy.Effect `json:"effect"`
	OnBehalfOf bool          `json:"on_behalf_of"`
}

func (f found) match(m policy.Match) (match, error) {
	rule, err := f.must("rule", m.Rule)
	if err != nil {
		return match{}, err
	}
	pol, err := f.must("policy", m.Policy)
	if err != nil {
		return match{}, err
	}
	return match{RuleID: rule, PolicyID: pol, Effect: m.Effect, OnBehalfOf: m.OnBehalfOf}, nil
}

// object encodes m as a JSON object, and an empty or nil one as {}, because
// refs and findings are never null.
func object[V any](m map[string]V) ([]byte, error) {
	if len(m) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

// nullable is nil for a zero value, so its column is null.
func nullable[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
