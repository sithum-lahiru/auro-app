// Package authorizer is the Authorizer's service: it validates a request,
// evaluates it against the rules in force, records the decision, then answers
// (ADR-021, ADR-029). It is a domain package (ADR-028), with no transport and
// no SQL of its own. The rules, the log and approvals are interfaces that
// cmd/authorizer fills.
package authorizer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// ErrUnavailable is wrapped by every error Decide returns that doesn't wrap
// policy.ErrInvalid.
var ErrUnavailable = errors.New("authorizer: can't decide")

// ErrTokenInvalid is what Approvals.Check returns for a token that is unknown,
// used, expired or for another request.
var ErrTokenInvalid = errors.New("authorizer: approval token isn't valid")

// Config is what a Service is built from.
type Config struct {
	Rules     Rules     // nil answers unavailable
	Log       Log       // nil answers unavailable
	Deferred  Deferred  // the hook's queue; nil writes hook rows through Log
	Approvals Approvals // nil until the approvals tickets
	Logger    *slog.Logger
	Now       func() time.Time // nil means time.Now
}

// Rules gives Decide the ruleset to decide with. cmd/authorizer fills it from
// D-002's policy.Holder.
type Rules interface {
	// Current returns the ruleset in force, or false when there is none: none
	// is loaded yet, or the last one is over 24 hours old (ADR-031).
	Current(now time.Time) (Ruleset, bool)
}

// Ruleset is one apply's rules. One decision uses one Ruleset throughout.
type Ruleset interface {
	ApplyID() uuid.UUID
	// BuiltAt is when these rules were built, whatever built them. Readiness
	// reads it.
	BuiltAt() time.Time
	// Evaluate answers one valid request and writes nothing. approved is true
	// only after the request's approval token was checked.
	Evaluate(r policy.Request, approved bool) Evaluation
}

// Evaluation is an answer, and what recording it needs beyond the request.
type Evaluation struct {
	Decision    policy.Decision    // ID minted as a UUIDv7, ApplyID set
	DataClasses []policy.DataClass // what was evaluated: the request's, plus each mapped label's
	Approvers   string             // on pending: the winning gate's @approvers group key
	Expires     time.Duration      // on pending: the winning gate's @expires
}

// Log writes decision rows. decisionlog.Writer fills it.
type Log interface {
	Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx) error) error
}

// Deferred takes a row to write after the answer. decisionlog.Queue fills it.
type Deferred interface {
	Enqueue(rec decisionlog.Record) bool
}

// Approvals is ADR-024 as Decide uses it. The approvals tickets fill it, and
// may reshape it by their own plan, because nothing else calls it.
type Approvals interface {
	// Check returns the approval a retry's token belongs to. It consumes
	// nothing. A token that is unknown, used, expired or for another request is
	// ErrTokenInvalid.
	Check(ctx context.Context, token policy.Token, r policy.Request) (approval uuid.UUID, err error)
	// Consume marks the token used by decision, inside the allow row's
	// transaction. It must fail for a token already used: two retries with
	// one token can both pass Check, so Consume is what keeps it single use.
	Consume(ctx context.Context, tx pgx.Tx, token policy.Token, decision uuid.UUID) error
	// Open opens the approval a pending decision waits on, before its row is
	// written.
	Open(ctx context.Context, o Opening) (approval uuid.UUID, err error)
}

// Opening is what Open needs to open an approval.
type Opening struct {
	Request   policy.Request
	Decision  policy.Decision // its ID is the approval's pending_decision_id
	Approvers string
	Expires   time.Duration
}

// Service decides requests. Its methods are safe for concurrent use.
type Service struct {
	c Config

	mu      sync.Mutex
	latency map[policy.EntryPoint]*window
}

// New builds a Service. A nil Logger is slog's default.
func New(c Config) *Service {
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Service{c: c, latency: map[policy.EntryPoint]*window{}}
}

// The causes authorizer.unavailable names.
const (
	causeNoRuleset      = "no_ruleset"
	causeWriteFailed    = "write_failed"
	causeQueueFull      = "queue_full"
	causeNoApprovals    = "no_approvals"
	causeApprovalFailed = "approval_failed"
	causeCancelled      = "cancelled"
)

// Decide is the contract's Decide (internal/policy's package doc): it
// validates, evaluates, records, then answers.
func (s *Service) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	received := s.c.Now()
	if err := r.Validate(); err != nil {
		return s.refused(ctx, r, err)
	}
	if err := holdable(r); err != nil {
		return s.refused(ctx, r, err)
	}
	if s.c.Rules == nil {
		return s.unavailable(ctx, r, causeNoRuleset, nil)
	}
	rules, ok := s.c.Rules.Current(received)
	if !ok {
		return s.unavailable(ctx, r, causeNoRuleset, nil)
	}
	if s.c.Log == nil {
		return s.unavailable(ctx, r, causeWriteFailed, nil)
	}

	// A token is checked before anything is evaluated, and consumed only in the
	// transaction that writes the allow it earned.
	var approved bool
	var approval uuid.UUID
	if r.ApprovalToken != "" {
		if s.c.Approvals == nil {
			return s.unavailable(ctx, r, causeNoApprovals, nil)
		}
		var err error
		approval, err = s.c.Approvals.Check(ctx, r.ApprovalToken, r)
		approved = err == nil
		if err != nil && !errors.Is(err, ErrTokenInvalid) {
			return s.unavailable(ctx, r, causeApprovalFailed, err)
		}
	}

	rec := decisionlog.Record{At: s.c.Now(), Request: r}
	if r.ApprovalToken != "" && !approved {
		// Nothing was evaluated, so the row holds the classes the caller declared.
		rec.DataClasses = r.DataClasses
		rec.Decision = policy.Decision{
			// NewV7 fails only when the system has no randomness left.
			ID: uuid.Must(uuid.NewV7()), Result: policy.ResultDeny, ReasonCode: policy.ReasonApprovalInvalid,
			Reason: "The approval token isn't valid.", ApplyID: rules.ApplyID(),
		}
	} else {
		ev := rules.Evaluate(r, approved)
		rec.Decision, rec.DataClasses = ev.Decision, ev.DataClasses
		if ev.Decision.Result == policy.ResultPending {
			if s.c.Approvals == nil {
				return s.unavailable(ctx, r, causeNoApprovals, nil)
			}
			if err := ctx.Err(); err != nil {
				return s.unavailable(ctx, r, causeCancelled, err)
			}
			id, err := s.c.Approvals.Open(ctx, Opening{Request: r, Decision: ev.Decision, Approvers: ev.Approvers, Expires: ev.Expires})
			if err != nil {
				return s.unavailable(ctx, r, causeApprovalFailed, err)
			}
			rec.Decision.ApprovalID = id
		}
	}
	d := &rec.Decision

	var before func(pgx.Tx) error
	if approved && d.Result == policy.ResultAllow {
		d.ApprovalID = approval
		before = func(tx pgx.Tx) error { return s.c.Approvals.Consume(ctx, tx, r.ApprovalToken, d.ID) }
	}
	if err := ctx.Err(); err != nil {
		return s.unavailable(ctx, r, causeCancelled, err)
	}

	// The hook answers once its row is queued (ADR-023). Every other way in
	// waits for the row (ADR-021).
	writing := s.c.Now()
	rec.Latency = writing.Sub(received)
	queued := r.EntryPoint == policy.EntryPointHook && s.c.Deferred != nil
	if queued {
		if !s.c.Deferred.Enqueue(rec) {
			return s.unavailable(ctx, r, causeQueueFull, nil)
		}
	} else if err := s.c.Log.Append(ctx, rec, before); err != nil {
		return s.unavailable(ctx, r, causeWriteFailed, err)
	}

	answered := s.c.Now()
	s.observe(r.EntryPoint, answered.Sub(received))
	s.c.Logger.LogAttrs(ctx, slog.LevelInfo, "authorizer.decided",
		slog.String("decision_id", d.ID.String()),
		slog.String("entry_point", string(r.EntryPoint)),
		slog.String("kind", string(r.Kind)),
		slog.String("result", string(d.Result)),
		slog.String("reason_code", d.ReasonCode),
		slog.String("apply_id", d.ApplyID.String()),
		slog.Int64("latency_ms", rec.Latency.Milliseconds()),
		slog.Int64("write_ms", answered.Sub(writing).Milliseconds()),
		slog.Bool("queued", queued),
	)
	if d.ReasonCode == policy.ReasonUnknownLabel {
		// A label is a vendor's id for a sensitivity label, never its name.
		labels := make([]map[string]string, len(r.Labels))
		for i, l := range r.Labels {
			labels[i] = map[string]string{"vendor": l.Vendor, "account": l.Account, "id": l.ID}
		}
		s.c.Logger.LogAttrs(ctx, slog.LevelWarn, "authorizer.unknown_label",
			slog.String("decision_id", d.ID.String()), slog.Any("labels", labels))
	}
	return *d, nil
}

// refused answers a request the contract or the log couldn't take. err names
// a field and a rule, never a value, so its text is logged.
func (s *Service) refused(ctx context.Context, r policy.Request, err error) (policy.Decision, error) {
	s.c.Logger.LogAttrs(ctx, slog.LevelWarn, "authorizer.refused",
		slog.String("entry_point", string(r.EntryPoint)), slog.String("error", err.Error()))
	return policy.Decision{Result: policy.ResultDeny, ReasonCode: policy.ReasonInvalidRequest}, err
}

// unavailable answers when nothing could be decided or recorded. The cause is
// logged, and a Postgres error's SQLSTATE, a five-character code, but not
// err's text: it may come from the database or from approvals, and nothing
// here knows what it holds. For the same reason the answer's error carries
// err's text and doesn't wrap it, so it can never wrap policy.ErrInvalid,
// whose text a transport sends to the caller.
func (s *Service) unavailable(ctx context.Context, r policy.Request, cause string, err error) (policy.Decision, error) {
	attrs := []slog.Attr{slog.String("entry_point", string(r.EntryPoint)), slog.String("cause", cause)}
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) {
		attrs = append(attrs, slog.String("sqlstate", pg.Code))
	}
	s.c.Logger.LogAttrs(ctx, slog.LevelError, "authorizer.unavailable", attrs...)
	if err == nil {
		err = fmt.Errorf("%w: %s", ErrUnavailable, cause)
	} else {
		err = fmt.Errorf("%w: %s: %v", ErrUnavailable, cause, err)
	}
	return policy.Decision{Result: policy.ResultDeny, ReasonCode: policy.ReasonUnavailable}, err
}
