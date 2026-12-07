package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// How often the rules are rebuilt: every 5 minutes, and every 5 seconds while
// none are in force (decision 12). AURO-144's reload loop replaces this.
const (
	rebuildEvery = 5 * time.Minute
	retryEvery   = 5 * time.Second
)

// snapshot is a ruleset as a build makes it. D-002's policy.Snapshot is one.
type snapshot interface {
	ApplyID() uuid.UUID
	Warnings() []string
}

// freshness keeps the rules fresh. build reads the registry and builds a
// ruleset, swap puts one in force, and inForce says whether any is. wait is
// time.After, or a test's clock.
type freshness[S snapshot] struct {
	build   func(context.Context) (S, error)
	swap    func(S)
	inForce func() bool
	log     *slog.Logger
	wait    func(time.Duration) <-chan time.Time
}

// run builds now, then every 5 minutes, or every 5 seconds while no rules are
// in force, until ctx ends. A build that fails leaves the last good rules
// deciding. A registry with nothing applied, at start or after rules have
// loaded, puts no rules in force, so Decide answers unavailable and readiness
// fails; it isn't a failed build. Readiness reads what's in force, not this
// loop (decision 13).
func (f freshness[S]) run(ctx context.Context) {
	var last scoped // the snapshot in force before this rebuild's, if it's one
	for {
		started := time.Now()
		s, err := f.build(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, registry.ErrNoApply):
			// Rules from an apply the registry no longer holds name keys it
			// may not have, so they don't stay deciding.
			var none S
			f.swap(none)
			last = nil // nothing was in force, so the next build replaces nothing
		case err != nil:
			// The error names a policy or a registry row, never a request value.
			f.log.LogAttrs(ctx, slog.LevelError, "authorizer.rules_failed", slog.String("error", err.Error()))
		default:
			f.swap(s)
			for _, w := range s.Warnings() {
				f.log.LogAttrs(ctx, slog.LevelWarn, "authorizer.rules_warning", slog.String("warning", w))
			}
			attrs := []slog.Attr{
				slog.String("apply_id", s.ApplyID().String()),
				slog.Int64("build_ms", time.Since(started).Milliseconds()),
				slog.Int("warnings", len(s.Warnings())),
			}
			// The sets the replaced snapshot built for the scope combinations
			// requests met: a cap is a later ticket if this grows (design.md).
			if last != nil {
				attrs = append(attrs, slog.Int("previous_cached_sets", last.CachedSets()))
			}
			if p, ok := any(s).(scoped); ok {
				last = p
				attrs = append(attrs, slog.Int("policies", len(p.Policies())), slog.Int("shared_rules", p.SharedRules()))
				for _, pol := range p.Policies() {
					f.log.LogAttrs(ctx, slog.LevelInfo, "authorizer.policy_loaded", slog.String("policy", pol.Key),
						slog.String("version", pol.Version), slog.Int("rules", pol.Rules), slog.String("scope", pol.ScopeText()))
				}
			}
			f.log.LogAttrs(ctx, slog.LevelInfo, "authorizer.rules_loaded", attrs...)
		}

		next := rebuildEvery
		if !f.inForce() {
			next = retryEvery
		}
		select {
		case <-f.wait(next):
		case <-ctx.Done():
			return
		}
	}
}

// scoped is a snapshot that knows its policies, as policy.Snapshot does.
type scoped interface {
	Policies() []policy.PolicySummary
	SharedRules() int
	CachedSets() int
}

// build returns the rebuild's build: the latest applied ruleset, read in one
// REPEATABLE READ, read-only transaction, which registry.Ruleset refuses to
// read in any other, and built. With nothing applied, its error wraps
// registry.ErrNoApply.
func build(pool *pgxpool.Pool) func(context.Context) (*policy.Snapshot, error) {
	return func(ctx context.Context) (*policy.Snapshot, error) {
		var s *policy.Snapshot
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
			func(tx pgx.Tx) error {
				src, err := registry.Ruleset(ctx, tx)
				if err != nil {
					return err
				}
				s, err = policy.Build(src)
				return err
			})
		return s, err
	}
}

// held is D-002's Holder as Decide reads it. It holds nothing before the first
// good build, nor once the rules in force are over 24 hours old.
type held struct{ holder *policy.Holder }

func (h held) Current(now time.Time) (authorizer.Ruleset, bool) {
	s := h.holder.Current(now)
	if s == nil {
		return nil, false
	}
	return snapshotRuleset{s}, true
}

// snapshotRuleset is one of D-002's snapshots as Decide uses it.
type snapshotRuleset struct{ s *policy.Snapshot }

func (r snapshotRuleset) ApplyID() uuid.UUID { return r.s.ApplyID() }
func (r snapshotRuleset) BuiltAt() time.Time { return r.s.BuiltAt() }

// Evaluate maps the request's names to keys, then evaluates. A name Resolve
// doesn't know is its deny, minted under this apply, and the row holds the
// data classes the request declared, since no label was mapped. A pending
// answer carries its gate's approvers and expiry, for the approval Decide
// opens.
func (r snapshotRuleset) Evaluate(req policy.Request, approved bool) authorizer.Evaluation {
	c, denied := r.s.Resolve(req)
	if denied != nil {
		return authorizer.Evaluation{Decision: *denied, DataClasses: req.DataClasses}
	}
	c.Approved = approved
	e := authorizer.Evaluation{Decision: r.s.Evaluate(c), DataClasses: c.DataClasses}
	if e.Decision.Result == policy.ResultPending {
		// A rule that isn't a gate leaves both zero, and Decide answers
		// unavailable rather than open an approval nobody can decide (#271, F1).
		if approvers, expires, ok := r.s.Approval(e.Decision.Winning.Rule); ok {
			e.Approvers, e.Expires = approvers, expires
		}
	}
	return e
}
