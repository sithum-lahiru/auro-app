package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/internal/registry/internal/queries"
)

// ApplyInput is one apply: a loaded policy repo, and the commit it was read from.
type ApplyInput struct {
	Repo repo.Repo
	// Refusal is repo.Load's error when it refused the repo. The apply then
	// fails with it, so its row names the file at fault.
	Refusal   error
	Ref       string
	CommitSHA string
	RepoName  string
	AppliedBy uuid.NullUUID // a registered person; null only while the registry holds none
	Version   string        // the binary's buildinfo.Version, kept in the summary
	// Waiting, when set, is called once if another apply holds the lock, before
	// Apply waits for it, with the newest running apply's id: null when none has
	// its row yet.
	Waiting func(running uuid.NullUUID)
}

// Counts is what an apply added, changed and retired of one kind. A row the
// repo holds again after it was retired counts as added.
type Counts struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Retired int `json:"retired"`
}

// ApplySummary is what an apply wrote.
type ApplySummary struct {
	ID       uuid.UUID // set once the apply has its row, even when it then fails
	Rules    Counts
	Policies Counts
	// PreviousVersion is the auro_version the latest applied apply before this
	// one recorded: "" when it recorded none, nil when there was none.
	PreviousVersion *string
}

// ErrAppliedBy is wrapped by Apply's error when AppliedBy names no registered
// person, or is null while the registry holds one. Apply writes no row then.
var ErrAppliedBy = errors.New("registry: who applied")

// Apply writes in.Repo's rules and policies as one apply (AURO-44, design.md
// decisions 4 to 7). It takes a session lock before it writes its running row,
// so applies write one at a time and their rows start in the order they write.
// It builds the ruleset before writing, refusing what the Authorizer would, and
// again from what it wrote, in one REPEATABLE READ transaction that also
// notifies policy.ApplyChannel and sets the row applied. On any error after its
// row, it rolls back and sets the row failed.
func Apply(ctx context.Context, pool *pgxpool.Pool, in ApplyInput) (ApplySummary, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return ApplySummary{}, fmt.Errorf("registry: connect: %w", err)
	}
	defer conn.Release()
	q := queries.New(conn)
	if err := checkAppliedBy(ctx, q, in.AppliedBy); err != nil {
		return ApplySummary{}, err
	}
	// Closing the connection ends its session, which releases the lock however
	// far it got, and Release then drops the connection from the pool.
	unlock := func() {
		dctx, cancel := detached(ctx)
		defer cancel()
		if held, err := q.UnlockApply(dctx); err != nil || !held {
			_ = conn.Conn().Close(dctx)
		}
	}
	if err := lockApply(ctx, q, in.Waiting); err != nil {
		dctx, cancel := detached(ctx)
		defer cancel()
		_ = conn.Conn().Close(dctx)
		return ApplySummary{}, err
	}
	defer unlock()

	id, err := uuid.NewV7()
	if err != nil {
		return ApplySummary{}, err
	}
	if err := q.StartApply(ctx, queries.StartApplyParams{
		ID: id, Ref: in.Ref, CommitSha: in.CommitSHA, Repo: in.RepoName, AppliedByID: uuidPtr(in.AppliedBy),
	}); err != nil {
		return ApplySummary{}, fmt.Errorf("registry: start the apply: %w", err)
	}
	start := time.Now()
	log := slog.With("apply_id", id, "ref", in.Ref, "commit", in.CommitSHA, "repo", in.RepoName)
	log.InfoContext(ctx, "apply started")

	sum, err := write(ctx, conn, id, in)
	sum.ID = id
	if err != nil {
		dctx, cancel := detached(ctx)
		defer cancel()
		msg := err.Error()
		// A query cancelled in flight closes conn, so the row is then set
		// failed on another of the pool's connections. That needs nothing conn
		// held, since only an applied row is ever deciding (Piyal, S1 on #571).
		fq := q
		if conn.Conn().IsClosed() {
			fq = queries.New(pool)
		}
		if ferr := fq.FailApply(dctx, queries.FailApplyParams{ID: id, Error: &msg}); ferr != nil {
			err = errors.Join(err, fmt.Errorf("registry: set apply %s failed: %w", id, ferr))
		}
		log.ErrorContext(ctx, "apply failed", "error", err, "duration", time.Since(start))
		return sum, err
	}
	log.InfoContext(ctx, "apply applied", "rules", sum.Rules, "policies", sum.Policies, "duration", time.Since(start))
	return sum, nil
}

func checkAppliedBy(ctx context.Context, q *queries.Queries, by uuid.NullUUID) error {
	row, err := q.AppliedByCheck(ctx, uuidPtr(by))
	switch {
	case err != nil:
		return fmt.Errorf("registry: read the registered people: %w", err)
	case by.Valid && !row.Registered:
		return fmt.Errorf("%w: it names no registered person", ErrAppliedBy)
	case !by.Valid && row.AnyRegistered:
		return fmt.Errorf("%w: the registry holds a registered person, so an apply names who applied", ErrAppliedBy)
	}
	return nil
}

// RegisteredPerson is the id of the registered person keyed key: declared or
// seeded, active and keyed (AURO-89). With none, its error wraps ErrAppliedBy.
func RegisteredPerson(ctx context.Context, pool *pgxpool.Pool, key string) (uuid.UUID, error) {
	id, err := queries.New(pool).RegisteredPerson(ctx, key)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// A person's key comes from their name, so it isn't repeated (ADR-022).
		return uuid.Nil, fmt.Errorf("%w: it names no registered person", ErrAppliedBy)
	case err != nil:
		return uuid.Nil, fmt.Errorf("registry: read the registered people: %w", err)
	}
	return id, nil
}

// lockApply takes the apply lock, calling waiting first if it's held.
func lockApply(ctx context.Context, q *queries.Queries, waiting func(uuid.NullUUID)) error {
	got, err := q.TryLockApply(ctx)
	if err != nil {
		return fmt.Errorf("registry: take the apply lock: %w", err)
	}
	if got {
		return nil
	}
	if waiting != nil {
		running, err := q.RunningApply(ctx)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			waiting(uuid.NullUUID{})
		case err != nil:
			return fmt.Errorf("registry: read the running apply: %w", err)
		default:
			waiting(uuid.NullUUID{UUID: running, Valid: true})
		}
	}
	if err := q.LockApply(ctx); err != nil {
		return fmt.Errorf("registry: wait for the apply lock: %w", err)
	}
	return nil
}

// write builds r, then writes it, reads it back and commits, holding the lock.
func write(ctx context.Context, conn *pgxpool.Conn, id uuid.UUID, in ApplyInput) (ApplySummary, error) {
	r := in.Repo
	if in.Refusal != nil {
		return ApplySummary{}, in.Refusal
	}
	if len(r.Policies) == 0 {
		// repo.Load returns an empty Repo with its refusals. Applied, it would
		// retire every policy.
		return ApplySummary{}, fmt.Errorf("%w: the repo holds no policy", policy.ErrRefused)
	}
	if err := buildFirst(ctx, conn, r); err != nil {
		return ApplySummary{}, err
	}

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite})
	if err != nil {
		return ApplySummary{}, fmt.Errorf("registry: begin the apply: %w", err)
	}
	defer func() {
		dctx, cancel := detached(ctx)
		defer cancel()
		_ = tx.Rollback(dctx) // a no-op once committed
	}()
	q := queries.New(tx)
	var sum ApplySummary
	switch prev, err := q.PreviousVersion(ctx); {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return ApplySummary{}, fmt.Errorf("registry: read the previous apply: %w", err)
	default:
		sum.PreviousVersion = &prev
	}
	ruleIDs, err := writeRules(ctx, q, id, r, &sum.Rules)
	if err != nil {
		return ApplySummary{}, err
	}
	if err := writePolicies(ctx, q, id, r, ruleIDs, &sum.Policies); err != nil {
		return ApplySummary{}, err
	}
	if err := readBack(ctx, q, r); err != nil {
		return ApplySummary{}, err
	}
	// Postgres delivers it only if the transaction commits.
	if err := q.NotifyApply(ctx, queries.NotifyApplyParams{Channel: policy.ApplyChannel, Payload: id.String()}); err != nil {
		return ApplySummary{}, fmt.Errorf("registry: notify %s: %w", policy.ApplyChannel, err)
	}
	summary, err := json.Marshal(struct {
		Rules    Counts `json:"rules"`
		Policies Counts `json:"policies"`
		Version  string `json:"auro_version"`
	}{sum.Rules, sum.Policies, in.Version})
	if err != nil {
		return ApplySummary{}, err
	}
	if err := q.FinishApply(ctx, queries.FinishApplyParams{ID: id, Summary: summary}); err != nil {
		return ApplySummary{}, fmt.Errorf("registry: set the apply applied: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ApplySummary{}, fmt.Errorf("registry: commit the apply: %w", err)
	}
	return sum, nil
}

// buildFirst builds the ruleset r makes with the registry's entities, as
// test-policy does, so nothing the Authorizer would refuse is written.
func buildFirst(ctx context.Context, conn *pgxpool.Conn, r repo.Repo) error {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("registry: begin the build: %w", err)
	}
	defer func() {
		dctx, cancel := detached(ctx)
		defer cancel()
		_ = tx.Rollback(dctx) // it only read
	}()
	src, err := Entities(ctx, tx)
	if err != nil {
		return err
	}
	src.Policies, src.Rules, src.Scopes = r.PolicyRows(), r.RuleRows(), r.ScopeRows()
	_, err = policy.Build(src)
	return err
}

// writeRules writes r's rules by key, retires the active ones it doesn't hold,
// and returns the id of each rule it holds.
func writeRules(ctx context.Context, q *queries.Queries, applyID uuid.UUID, r repo.Repo, n *Counts) (map[string]uuid.UUID, error) {
	rows, err := q.ApplyRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: read the rules: %w", err)
	}
	have := map[string]queries.ApplyRulesRow{}
	for _, row := range rows {
		have[row.Key] = row
	}
	keys := slices.Sorted(maps.Keys(r.Rules))
	ids := map[string]uuid.UUID{}
	for _, key := range keys {
		rule, old := r.Rules[key], have[key]
		ids[key] = old.ID
		switch {
		case old.Status != repo.StatusActive: // new, or retired and held again
			n.Added++
		case old.ContentHash != rule.Hash || old.Origin != rule.Origin:
			n.Changed++
		default:
			continue
		}
		id, err := uuid.NewV7() // used only if the rule is new
		if err != nil {
			return nil, err
		}
		if ids[key], err = q.UpsertRule(ctx, queries.UpsertRuleParams{
			ID: id, Key: key, Origin: rule.Origin, Action: rule.Action, Effect: rule.Effect, Condition: &rule.Source,
			Description: &rule.Description, ContentHash: rule.Hash, ApplyID: &applyID,
		}); err != nil {
			return nil, fmt.Errorf("registry: write rule %s: %w", key, err)
		}
	}
	retired, err := q.RetireRules(ctx, queries.RetireRulesParams{ApplyID: &applyID, Keep: nonNil(keys)})
	if err != nil {
		return nil, fmt.Errorf("registry: retire the rules no policy repo holds: %w", err)
	}
	n.Retired = int(retired)
	return ids, nil
}

// writePolicies writes r's policies by key, retires the ones it doesn't hold,
// and writes every link row again.
func writePolicies(ctx context.Context, q *queries.Queries, applyID uuid.UUID, r repo.Repo, ruleIDs map[string]uuid.UUID, n *Counts) error {
	rows, err := q.ApplyPolicies(ctx)
	if err != nil {
		return fmt.Errorf("registry: read the policies: %w", err)
	}
	have := map[string]queries.ApplyPoliciesRow{}
	for _, row := range rows {
		have[row.Key] = row
	}
	keys := slices.Sorted(maps.Keys(r.Policies))
	ids := map[string]uuid.UUID{}
	for _, key := range keys {
		p, hash := r.Policies[key], policyHash(r.Policies[key])
		old, ok := have[key]
		ids[key] = old.ID
		switch {
		case !ok || old.Status == "retired":
			n.Added++
		case old.ContentHash != hash:
			n.Changed++
		default:
			continue
		}
		id, err := uuid.NewV7() // used only if the policy is new
		if err != nil {
			return err
		}
		if ids[key], err = q.UpsertPolicy(ctx, queries.UpsertPolicyParams{
			ID: id, Key: key, Name: &p.Name, Origin: p.Origin, BaseVersion: p.BaseVersion, Version: p.Version,
			MapsTo: nonNil(p.MapsTo), Status: p.Status, ContentHash: hash, ApplyID: &applyID,
		}); err != nil {
			return fmt.Errorf("registry: write policy %s: %w", key, err)
		}
	}
	retired, err := q.RetirePolicies(ctx, queries.RetirePoliciesParams{ApplyID: &applyID, Keep: nonNil(keys)})
	if err != nil {
		return fmt.Errorf("registry: retire the policies no policy repo holds: %w", err)
	}
	n.Retired = int(retired)

	if err := q.DeletePolicyRules(ctx); err != nil {
		return fmt.Errorf("registry: clear the policies' rules: %w", err)
	}
	if err := q.DeletePolicyScopes(ctx); err != nil {
		return fmt.Errorf("registry: clear the policies' scopes: %w", err)
	}
	for _, key := range keys {
		p := r.Policies[key]
		var position int32
		for _, rule := range p.Rules {
			position++
			if err := q.InsertPolicyRule(ctx, queries.InsertPolicyRuleParams{
				PolicyID: ids[key], RuleID: ruleIDs[rule], Position: &position,
			}); err != nil {
				return fmt.Errorf("registry: add rule %s to policy %s: %w", rule, key, err)
			}
		}
		if err := writeScope(ctx, q, ids[key], p); err != nil {
			return err
		}
	}
	return nil
}

// writeScope writes one policy's scope: a principal type or data class as its
// value, and a group, principal or resource as the id of the active row that
// holds its key.
func writeScope(ctx context.Context, q *queries.Queries, policyID uuid.UUID, p repo.Policy) error {
	for _, kind := range slices.Sorted(maps.Keys(p.Scope)) {
		for _, value := range p.Scope[kind] {
			id, err := uuid.NewV7()
			if err != nil {
				return err
			}
			if kind == "principal_type" || kind == "data_class" {
				if err := q.InsertScopeValue(ctx, queries.InsertScopeValueParams{
					ID: id, PolicyID: policyID, TargetKind: kind, TargetValue: value,
				}); err != nil {
					return fmt.Errorf("registry: write policy %s's %s scope: %w", p.Key, kind, err)
				}
				continue
			}
			typ, key, _ := strings.Cut(value, ":")
			if kind == "group" {
				typ, key = "", value
			}
			added, err := q.InsertScopeTarget(ctx, queries.InsertScopeTargetParams{
				ID: id, PolicyID: policyID, TargetKind: kind, TargetType: typ, TargetKey: key,
			})
			if err != nil {
				return fmt.Errorf("registry: write policy %s's %s scope: %w", p.Key, kind, err)
			}
			if added == 0 {
				// buildFirst's build has already refused a key that no active
				// row holds, so this is a backstop, for a row retired between
				// that build's snapshot and this transaction's (Piyal, #571).
				// A person's key comes from their name, so it isn't named (ADR-022).
				what := fmt.Sprintf("%q", value)
				if typ == string(policy.PrincipalPerson) {
					what = "a person"
				}
				return fmt.Errorf("%w: policy %s has a %s scope of %s, which no active row holds", policy.ErrRefused, p.Key, kind, what)
			}
		}
	}
	return nil
}

// readBack reads the ruleset as the Authorizer reads it, inside the write
// transaction, and refuses it unless it holds r's rows and builds (decision 5).
// Its refusal names the policy or rule whose rows differ, and for a scope its
// kind, never the value, which may be a person's key (ADR-022).
func readBack(ctx context.Context, q *queries.Queries, r repo.Repo) error {
	src, err := readSource(ctx, q, true)
	if err != nil {
		return err
	}
	if key, ok := differs(src.Policies, r.PolicyRows(), func(row policy.PolicyRow) string { return row.Key }); ok {
		return fmt.Errorf("registry: policy %s read back differs from the repo's", key)
	}
	if key, ok := differs(src.Rules, r.RuleRows(), func(row policy.RuleRow) string { return row.Key }); ok {
		return fmt.Errorf("registry: rule %s read back differs from the repo's", key)
	}
	if key, ok := differs(src.Scopes, r.ScopeRows(), func(row policy.ScopeRow) string { return row.Policy + "'s " + row.Kind }); ok {
		return fmt.Errorf("registry: policy %s scope read back differs from the repo's", key)
	}
	_, err = policy.Build(src)
	return err
}

// differs reports whether a and b hold different rows, in any order, and if so
// the least key of the rows that differ. Postgres sorts keys by its collation,
// and the repo by byte.
func differs[T comparable](a, b []T, key func(T) string) (string, bool) {
	n := map[T]int{}
	for _, row := range a {
		n[row]++
	}
	for _, row := range b {
		n[row]--
	}
	var keys []string
	for row, c := range n {
		if c != 0 {
			keys = append(keys, key(row))
		}
	}
	if len(keys) == 0 {
		return "", false
	}
	return slices.Min(keys), true
}

// policyHash is registry.policy.content_hash: the hex sha256 of the policy's
// JSON, with each scope kind's values sorted (decision 4). json.Marshal sorts
// the scope's kinds, and can't fail on these types.
func policyHash(p repo.Policy) string {
	scope := map[string][]string{}
	for kind, values := range p.Scope {
		scope[kind] = slices.Sorted(slices.Values(values))
	}
	b, _ := json.Marshal(struct {
		Key         string              `json:"key"`
		Name        string              `json:"name"`
		Origin      string              `json:"origin"`
		Version     string              `json:"version"`
		BaseVersion string              `json:"base_version"`
		MapsTo      []string            `json:"maps_to"`
		Scope       map[string][]string `json:"scope"`
		Rules       []string            `json:"rules"`
		Status      string              `json:"status"`
	}{p.Key, p.Name, p.Origin, p.Version, p.BaseVersion, nonNil(p.MapsTo), scope, nonNil(p.Rules), p.Status})
	return repo.Hash(string(b))
}

// detached is ctx without its cancellation, and with a time limit, for the
// clean-up that has to run once ctx is done.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

func uuidPtr(u uuid.NullUUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	return &u.UUID
}

// nonNil is s, or an empty list for nil, which pgx would send as NULL: a NULL
// maps_to, or a keep list that matches nothing, so retires nothing.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
