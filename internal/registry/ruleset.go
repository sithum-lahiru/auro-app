package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry/internal/queries"
)

// Ruleset reads the latest applied ruleset in one REPEATABLE READ, read-only
// transaction, so every row comes from the same moment. It refuses a transaction
// in any other mode. The caller's login holds auro_authorizer. A
// row it can't read as a plain value, such as purposes that aren't a list of
// strings, is an error wrapping policy.ErrRefused that names the row.
func Ruleset(ctx context.Context, tx pgx.Tx) (policy.Source, error) {
	q := queries.New(tx)
	if err := snapshotOnly(ctx, q, "the ruleset"); err != nil {
		return policy.Source{}, err
	}
	id, err := LatestApply(ctx, tx)
	if err != nil {
		return policy.Source{}, err
	}
	src, err := readSource(ctx, q, true)
	if err != nil {
		return policy.Source{}, err
	}
	src.ApplyID = id
	return src, nil
}

// Entities reads everything Ruleset reads but the policies, their rules and
// their scopes, in the same kind of transaction, so test-policy and apply can
// build a repo's rules against them (AURO-44). It needs no applied apply, so a
// first apply can build too, and it leaves ApplyID zero.
func Entities(ctx context.Context, tx pgx.Tx) (policy.Source, error) {
	q := queries.New(tx)
	if err := snapshotOnly(ctx, q, "the entities"); err != nil {
		return policy.Source{}, err
	}
	return readSource(ctx, q, false)
}

// readSource holds Ruleset's reads, without its check of the transaction's
// mode. With rules, it reads the active policies, their rules and their scopes
// too. Apply's read-back calls it inside its own read-write transaction.
func readSource(ctx context.Context, q *queries.Queries, rules bool) (policy.Source, error) {
	reads := []func(context.Context, *queries.Queries, *policy.Source) error{
		readPrincipals, readIdentities, readGroups, readMembers, readClaimMaps,
		readResources, readTools, readLabels,
	}
	if rules {
		reads = append(reads, readPolicies, readRules, readScopes)
	}
	var src policy.Source
	for _, read := range reads {
		if err := read(ctx, q, &src); err != nil {
			return policy.Source{}, err
		}
	}
	return src, nil
}

// snapshotOnly refuses any transaction but a REPEATABLE READ, read-only one, so
// every row comes from the same moment. what names the read in the error.
func snapshotOnly(ctx context.Context, q *queries.Queries, what string) error {
	mode, err := q.TransactionMode(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the transaction mode: %w", err)
	}
	if mode.Isolation != "repeatable read" || !mode.ReadOnly {
		return fmt.Errorf("registry: reading %s needs a repeatable read, read-only transaction, not %s, read-only %t", what, mode.Isolation, mode.ReadOnly)
	}
	return nil
}

// ErrNoApply is wrapped by LatestApply's error, and so by Ruleset's, when the
// registry holds no applied apply: no rules yet, rather than a failed read.
var ErrNoApply = errors.New("registry: no applied apply")

// LatestApply returns the latest registry.apply with status applied, or an
// error wrapping ErrNoApply and pgx.ErrNoRows when none is.
func LatestApply(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	id, err := queries.New(tx).LatestApply(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("%w: %w", ErrNoApply, err)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("registry: find the latest applied apply: %w", err)
	}
	return id, nil
}

func readPrincipals(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetPrincipals(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the principals: %w", err)
	}
	for _, r := range rows {
		purposes, err := parsePurposes(r.Purposes, r.Type == string(policy.PrincipalAgent))
		if err != nil {
			return fmt.Errorf("%w: principal %s: attributes.purposes %v", policy.ErrRefused, r.Key, err)
		}
		p := policy.PrincipalRow{Type: policy.PrincipalType(r.Type), Key: r.Key, Purposes: purposes,
			PurposesIgnored: r.Type != string(policy.PrincipalAgent) && hasPurposes(r.Purposes)}
		if r.OwnerKey != nil {
			p.Owner = &policy.Ref{Type: r.OwnerType, Key: *r.OwnerKey}
		}
		src.Principals = append(src.Principals, p)
	}
	return nil
}

func readIdentities(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetIdentities(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the identities: %w", err)
	}
	for _, r := range rows {
		src.Identities = append(src.Identities, policy.IdentityRow{
			Issuer: r.Issuer, Subject: r.Subject,
			Principal: policy.Ref{Type: r.PrincipalType, Key: r.PrincipalKey},
		})
	}
	return nil
}

func readGroups(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	keys, err := q.RulesetGroups(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the groups: %w", err)
	}
	src.Groups = keys
	return nil
}

func readMembers(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetMembers(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the group members: %w", err)
	}
	for _, r := range rows {
		src.Members = append(src.Members, policy.MemberRow{
			Group: r.GroupKey, Principal: policy.Ref{Type: r.PrincipalType, Key: r.PrincipalKey},
		})
	}
	return nil
}

func readClaimMaps(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetClaimMaps(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the group mappings: %w", err)
	}
	for _, r := range rows {
		src.ClaimMaps = append(src.ClaimMaps, policy.ClaimMapRow{
			Issuer: r.Issuer, ClaimValue: r.ClaimValue, Group: r.GroupKey,
		})
	}
	return nil
}

func readResources(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetResources(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the resources: %w", err)
	}
	for _, r := range rows {
		purposes, err := parsePurposes(r.Purposes, r.Type == string(policy.ResourceDataSource))
		if err != nil {
			return fmt.Errorf("%w: resource %s: attributes.purposes %v", policy.ErrRefused, r.Key, err)
		}
		res := policy.ResourceRow{
			Type:               policy.ResourceType(r.Type),
			Key:                r.Key,
			DataClasses:        dataClasses(r.DataClasses),
			Residency:          r.Residency,
			Coverage:           r.Coverage,
			HasCoverage:        r.HasCoverage,
			Purposes:           purposes,
			PurposesIgnored:    r.Type != string(policy.ResourceDataSource) && hasPurposes(r.Purposes),
			AllowedDataClasses: dataClasses(r.AllowedDataClasses),
		}
		if r.SystemKey != nil {
			res.System = *r.SystemKey
		}
		if r.Approval != nil {
			res.Approval = *r.Approval
		}
		src.Resources = append(src.Resources, res)
	}
	return nil
}

func readTools(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetTools(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the tools: %w", err)
	}
	for _, r := range rows {
		src.Tools = append(src.Tools, policy.ToolRow{
			Tool: policy.Tool{Connector: r.Connector, Name: r.ToolName}, Key: r.ToolKey,
		})
	}
	return nil
}

func readLabels(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetLabels(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the label mappings: %w", err)
	}
	for _, r := range rows {
		src.Labels = append(src.Labels, policy.LabelRow{
			Label:     policy.Label{Vendor: r.Vendor, Account: r.AccountRef, ID: r.ExternalID},
			DataClass: policy.DataClass(r.DataClass),
		})
	}
	return nil
}

func readRules(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetRules(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the rules: %w", err)
	}
	for _, r := range rows {
		rule := policy.RuleRow{Key: r.RuleKey, Policy: r.PolicyKey}
		if r.PolicyVersion != nil {
			rule.Version = *r.PolicyVersion
		}
		if r.Condition != nil {
			rule.Source = *r.Condition
		}
		src.Rules = append(src.Rules, rule)
	}
	return nil
}

func readPolicies(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetPolicies(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the policies: %w", err)
	}
	for _, r := range rows {
		p := policy.PolicyRow{Key: r.Key, Origin: r.Origin}
		if r.Version != nil {
			p.Version = *r.Version
		}
		src.Policies = append(src.Policies, p)
	}
	return nil
}

func readScopes(ctx context.Context, q *queries.Queries, src *policy.Source) error {
	rows, err := q.RulesetScopes(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the policy scopes: %w", err)
	}
	for _, r := range rows {
		src.Scopes = append(src.Scopes, policy.ScopeRow{Policy: r.PolicyKey, Kind: r.Kind, Value: r.Value})
	}
	return nil
}

// parsePurposes reads attributes.purposes as JSON text, only when the row's type
// holds purposes in the schema (held): empty or JSON null is no purposes, and
// anything but a list of strings, a null element included, is an error. The
// error says what's wrong, never the value.
func parsePurposes(text string, held bool) ([]string, error) {
	if !held || text == "" || text == "null" {
		return nil, nil
	}
	var elements []*string
	if err := json.Unmarshal([]byte(text), &elements); err != nil || slices.Contains(elements, nil) {
		return nil, fmt.Errorf("isn't a list of strings")
	}
	purposes := make([]string, len(elements))
	for i, e := range elements {
		purposes[i] = *e
	}
	return purposes, nil
}

// hasPurposes reports whether attributes.purposes is set to anything but
// nothing: absent, JSON null or an empty list. It never parses the value, so
// a malformed list on a type that holds none still can't refuse the ruleset.
func hasPurposes(text string) bool {
	return text != "" && text != "null" && text != "[]"
}

func dataClasses(values []string) []policy.DataClass {
	if len(values) == 0 {
		return nil
	}
	out := make([]policy.DataClass, len(values))
	for i, v := range values {
		out[i] = policy.DataClass(v)
	}
	return out
}
