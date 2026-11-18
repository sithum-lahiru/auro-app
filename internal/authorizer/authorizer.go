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
	Append(ctx context.Context, rec decisionlog.Record, before func(pgx.Tx, decisionlog.Resolved) error) error
}

// Deferred takes a row to write after the answer. decisionlog.Queue fills it.
type Deferred interface {
	Enqueue(rec decisionlog.Record) bool
}

// Approvals is ADR-024, as ADR-032 amends it, as Decide uses it.
// approvals.Retries fills it. Every method takes T, the decision's one clock
// reading, as at.
type Approvals interface {
	// Check returns the approval a retry's token names, when it is approved,
	// its token is live at at, and it binds r's actor, person, action and
	// resource. It consumes nothing. Anything else is ErrTokenInvalid.
	Check(ctx context.Context, token policy.Token, r policy.Request, at time.Time) (approval uuid.UUID, err error)
	// Find is what a gate-held request with no token can use: the approved
	// approvals Check would accept, and one still waiting for an answer.
	Find(ctx context.Context, r policy.Request, at time.Time) (Fit, error)
	// Consume marks approval's live token used by decision, in tx, the allow
	// row's transaction. It checks the binding again against ids. A token
	// already used, expired, or bound to something else is ErrTokenInvalid,
	// which is how two retries racing for one token learn which one lost.
	Consume(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, a policy.Action, approval, decision uuid.UUID, at time.Time) error
	// Open opens o in tx, the pending row's transaction. A gate with nobody
	// left to decide is ErrNoApprovers, and writes nothing.
	Open(ctx context.Context, tx pgx.Tx, ids decisionlog.Resolved, o Opening) error
}

// Fit is what Find saw for a request.
type Fit struct {
	Approved int       // approved approvals with a live token that bind it, counted up to 2
	Approval uuid.UUID // the one, when Approved is 1
	Waiting  uuid.UUID // when Approved isn't 1: the newest pending, unexpired approval that binds it, or zero
}

// ErrNoApprovers is what Approvals.Open returns for a gate with nobody left to
// decide.
var ErrNoApprovers = errors.New("authorizer: nobody can decide this approval")

// Opening is what Open needs, beyond the ids Append resolved.
type Opening struct {
	ID        uuid.UUID       // minted by Decide as a UUIDv7
	At        time.Time       // T, the approval's requested_at
	Action    policy.Action   // what the request asked to do
	Decision  policy.Decision // pending: its ID is pending_decision_id, its Reason the card's
	Approvers string          // the gate's @approvers
	Expires   time.Duration   // the gate's @expires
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
	causeNoGate         = "no_gate"
	causeNoApprovers    = "no_approvers"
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

	// T: one clock reading that the row records and every approvals call is
	// given, so a token can't pass Check and then fail Consume on time alone.
	at := s.c.Now()

	// A token is checked before anything is evaluated, and used up only in the
	// transaction that writes the allow it earned (ADR-024, ADR-032).
	var approval uuid.UUID
	var how approvedBy
	if r.ApprovalToken != "" {
		if s.c.Approvals == nil {
			return s.unavailable(ctx, r, causeNoApprovals, nil)
		}
		id, err := s.c.Approvals.Check(ctx, r.ApprovalToken, r, at)
		switch {
		case err == nil:
			approval, how = id, approvedNamed
		case !errors.Is(err, ErrTokenInvalid):
			return s.unavailable(ctx, r, causeApprovalFailed, err)
		}
	}

	rec := decisionlog.Record{At: at, Request: r}
	var before func(pgx.Tx, decisionlog.Resolved) error
	var first Evaluation // the evaluation before any match, for a lost race
	if r.ApprovalToken != "" && how == "" {
		// Nothing was evaluated, so the row holds the classes the caller declared.
		rec.DataClasses = r.DataClasses
		rec.Decision = invalidToken(rules.ApplyID())
	} else {
		ev := rules.Evaluate(r, how != "")
		first = ev
		var open *Opening
		var reused uuid.UUID
		for ev.Decision.Result == policy.ResultPending {
			if ev.Approvers == "" || ev.Expires <= 0 {
				return s.unavailable(ctx, r, causeNoGate, nil)
			}
			if r.EntryPoint != policy.EntryPointGateway {
				// The hook and Connect can't retry, so nothing opens: the row
				// records the gate held, with no approval (ADR-024).
				break
			}
			if s.c.Approvals == nil {
				return s.unavailable(ctx, r, causeNoApprovals, nil)
			}
			if err := ctx.Err(); err != nil {
				return s.unavailable(ctx, r, causeCancelled, err)
			}
			if r.ApprovalToken == "" && how == "" {
				fit, err := s.c.Approvals.Find(ctx, r, at)
				if err != nil {
					return s.unavailable(ctx, r, causeApprovalFailed, err)
				}
				if fit.Approved == 1 {
					// Decided from here as a retry that named it would be.
					approval, how = fit.Approval, approvedMatched
					ev = rules.Evaluate(r, true)
					continue
				}
				if fit.Approved > 1 {
					s.c.Logger.LogAttrs(ctx, slog.LevelWarn, "authorizer.approval_ambiguous",
						slog.String("decision_id", ev.Decision.ID.String()), slog.Int("fits", fit.Approved))
				}
				if fit.Waiting != uuid.Nil {
					reused = fit.Waiting
					break
				}
			}
			open = opening(ev, r, at)
			break
		}
		rec.Decision, rec.DataClasses = ev.Decision, ev.DataClasses
		switch {
		case reused != uuid.Nil:
			rec.Decision.ApprovalID = reused
			s.c.Logger.LogAttrs(ctx, slog.LevelInfo, "authorizer.approval_reused",
				slog.String("decision_id", rec.Decision.ID.String()), slog.String("approval_id", reused.String()))
		case open != nil:
			rec.Decision.ApprovalID = open.ID
			before = s.opens(ctx, *open)
		case how != "" && ev.Decision.Result == policy.ResultAllow:
			rec.Decision.ApprovalID = approval
			before = s.consumes(ctx, r.Action, approval, rec.Decision.ID, at)
		}
	}
	if err := ctx.Err(); err != nil {
		return s.unavailable(ctx, r, causeCancelled, err)
	}

	writing := s.c.Now()
	rec.Latency = writing.Sub(received)
	queued, err := s.write(ctx, r, rec, before)
	if errors.Is(err, ErrTokenInvalid) && rec.Decision.Result == policy.ResultAllow && how != "" {
		// The retry lost its race for the token: the other one used it first.
		s.c.Logger.LogAttrs(ctx, slog.LevelWarn, "authorizer.approval_raced",
			slog.String("decision_id", rec.Decision.ID.String()), slog.String("approval_id", approval.String()),
			slog.Bool("named", how == approvedNamed))
		if err := ctx.Err(); err != nil {
			return s.unavailable(ctx, r, causeCancelled, err)
		}
		if how == approvedNamed {
			rec.Decision, before = invalidToken(rules.ApplyID()), nil
		} else {
			// No approval is left to use, so it's pending under the gate that
			// first held it, as if nothing had fitted. The row gets a new id, and
			// the approval opens for that row: first's own id was never written.
			first.Decision.ID = newID()
			open := opening(first, r, at)
			rec.Decision, rec.DataClasses = first.Decision, first.DataClasses
			rec.Decision.ApprovalID, before = open.ID, s.opens(ctx, *open)
		}
		how = ""
		queued, err = s.write(ctx, r, rec, before)
	}
	switch {
	case errors.Is(err, errQueueFull):
		return s.unavailable(ctx, r, causeQueueFull, nil)
	case errors.Is(err, ErrNoApprovers):
		return s.unavailable(ctx, r, causeNoApprovers, err)
	case err != nil:
		return s.unavailable(ctx, r, causeWriteFailed, err)
	}

	d := &rec.Decision
	answered := s.c.Now()
	s.observe(r.EntryPoint, answered.Sub(received))
	attrs := []slog.Attr{
		slog.String("decision_id", d.ID.String()),
		slog.String("entry_point", string(r.EntryPoint)),
		slog.String("kind", string(r.Kind)),
		slog.String("result", string(d.Result)),
		slog.String("reason_code", d.ReasonCode),
		slog.String("apply_id", d.ApplyID.String()),
		slog.Int64("latency_ms", rec.Latency.Milliseconds()),
		slog.Int64("write_ms", answered.Sub(writing).Milliseconds()),
		slog.Bool("queued", queued),
	}
	if how != "" {
		attrs = append(attrs, slog.String("approved", string(how)))
	}
	if d.ApprovalID != uuid.Nil {
		// An approval's id isn't secret (ADR-032); the token as sent is.
		attrs = append(attrs, slog.String("approval_id", d.ApprovalID.String()))
	}
	s.c.Logger.LogAttrs(ctx, slog.LevelInfo, "authorizer.decided", attrs...)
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

// approvedBy is how a request came to be evaluated with approved true: by the
// approval its token named, or by the one approval that fitted it.
type approvedBy string

const (
	approvedNamed   approvedBy = "named"
	approvedMatched approvedBy = "matched"
)

// errQueueFull is write's answer when the hook's queue takes nothing.
var errQueueFull = errors.New("authorizer: the queue is full")

// errQueuedBefore is write's answer when a row bound for the hook's queue has
// a step that must run in its transaction, such as using a token. A queued row
// is written later, so the step would be dropped and the token left live.
// Nothing sends one today, because tokens are gateway-only and the hook opens
// no approval; this keeps it so, failing closed rather than silently.
var errQueuedBefore = errors.New("authorizer: a queued row can't run a step in its transaction")

// write records rec. The hook answers once its row is queued (ADR-023); every
// other way in waits for the row (ADR-021).
func (s *Service) write(ctx context.Context, r policy.Request, rec decisionlog.Record, before func(pgx.Tx, decisionlog.Resolved) error) (queued bool, err error) {
	if r.EntryPoint == policy.EntryPointHook && s.c.Deferred != nil {
		if before != nil {
			return false, errQueuedBefore
		}
		if !s.c.Deferred.Enqueue(rec) {
			return true, errQueueFull
		}
		return true, nil
	}
	return false, s.c.Log.Append(ctx, rec, before)
}

// opens is the before step that opens o with the ids Append resolved.
func (s *Service) opens(ctx context.Context, o Opening) func(pgx.Tx, decisionlog.Resolved) error {
	return func(tx pgx.Tx, ids decisionlog.Resolved) error { return s.c.Approvals.Open(ctx, tx, ids, o) }
}

// consumes is the before step that uses approval's token up for decision.
func (s *Service) consumes(ctx context.Context, a policy.Action, approval, decision uuid.UUID, at time.Time) func(pgx.Tx, decisionlog.Resolved) error {
	return func(tx pgx.Tx, ids decisionlog.Resolved) error {
		return s.c.Approvals.Consume(ctx, tx, ids, a, approval, decision, at)
	}
}

// opening is the approval a pending ev opens, with a newly minted id.
func opening(ev Evaluation, r policy.Request, at time.Time) *Opening {
	return &Opening{
		ID: newID(), At: at, Action: r.Action, Decision: ev.Decision,
		Approvers: ev.Approvers, Expires: ev.Expires,
	}
}

// invalidToken is the recorded deny for a token that names no usable approval.
func invalidToken(apply uuid.UUID) policy.Decision {
	return policy.Decision{
		ID: newID(), Result: policy.ResultDeny, ReasonCode: policy.ReasonApprovalInvalid,
		Reason: "The approval token isn't valid.", ApplyID: apply,
	}
}

// newID mints a UUIDv7, which fails only when the system has no randomness left.
func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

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
