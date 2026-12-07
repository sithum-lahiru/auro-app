package approvals_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

func (f *fixture) tokens(t *testing.T, approval uuid.UUID) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM approvals.token WHERE approval_id = $1`, approval)
}

// retire retires a principal until the subtest ends.
func (f *fixture) retire(t *testing.T, principal uuid.UUID) {
	t.Helper()
	f.exec(t, `UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE id = $1`, principal)
	t.Cleanup(func() {
		_, _ = f.d.Pool.Exec(context.Background(), `UPDATE registry.principal SET status = 'active', retired_at = NULL WHERE id = $1`, principal)
	})
}

func TestDecide(t *testing.T) {
	f := newFixture(t)
	decide := func(t *testing.T, approval, by uuid.UUID, approve bool) (approvals.Summary, error) {
		t.Helper()
		return f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: approval, Approve: approve, By: by})
	}

	t.Run("Jordan approves", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		at := f.clock.Now()
		s, err := decide(t, id, approver, true)
		if err != nil {
			t.Fatal(err)
		}
		if s.Status != "approved" || s.DecidedBy == nil || s.DecidedBy.ID != approver || s.DecidedAt == nil || !s.DecidedAt.Equal(at) {
			t.Errorf("the summary is %+v, want approved by Jordan Blake at %s", s, at)
		}
		// Read back for Jordan, who was in its pool: it's no longer pending.
		if s.CanDecide || s.ApproverGroup == nil || s.ApproverGroup.Key != "finance-leads" {
			t.Errorf("the summary has canDecide %t and approverGroup %+v, want false and finance-leads", s.CanDecide, s.ApproverGroup)
		}
		var (
			hash            []byte
			issued, expires time.Time
			used            *time.Time
			note            *string
		)
		err = f.d.Pool.QueryRow(t.Context(), `
			SELECT t.token_hash, t.issued_at, t.expires_at, t.used_at, a.note
			FROM approvals.token t JOIN approvals.approval a ON a.id = t.approval_id WHERE t.approval_id = $1`, id).
			Scan(&hash, &issued, &expires, &used, &note)
		if err != nil {
			t.Fatalf("read the token: %v", err)
		}
		if !bytes.Equal(hash, approvals.TokenHash(id)) || !issued.Equal(at) || !expires.Equal(at.Add(15*time.Minute)) || used != nil {
			t.Errorf("the token is hash %x, issued %s, expires %s, used %v; want TokenHash, %s, 15 minutes on, unused", hash, issued, expires, used, at)
		}
		if note != nil {
			t.Errorf("the note is %q, want none", *note)
		}
		if n := f.tokens(t, id); n != 1 {
			t.Errorf("%d token rows, want 1", n)
		}
	})

	t.Run("Jordan denies, with a note", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		s, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: id, By: approver, Note: "Add the case number first."})
		if err != nil {
			t.Fatal(err)
		}
		if s.Status != "denied" {
			t.Errorf("status is %q, want denied", s.Status)
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.approval WHERE id = $1 AND note = 'Add the case number first.'`, id); n != 1 {
			t.Error("the note isn't on the approval")
		}
		if n := f.tokens(t, id); n != 0 {
			t.Errorf("%d token rows after a deny, want none", n)
		}
	})

	t.Run("no such approval", func(t *testing.T) {
		if _, err := decide(t, uuid.Must(uuid.NewV7()), approver, true); !errors.Is(err, approvals.ErrNotFound) {
			t.Errorf("got %v, want ErrNotFound", err)
		}
	})

	t.Run("someone outside the pool", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		if _, err := decide(t, id, maya, true); !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want ErrNotAnApprover", err)
		}
		if s := f.status(t, id); s != "pending" {
			t.Errorf("status is %q, want pending", s)
		}
	})

	t.Run("an approver retired since it opened", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		f.retire(t, approver)
		if _, err := decide(t, id, approver, true); !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want ErrNotAnApprover", err)
		}
	})

	t.Run("decided once", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		first, err := decide(t, id, approver, true)
		if err != nil {
			t.Fatal(err)
		}
		f.clock.Add(time.Minute)
		for _, approve := range []bool{true, false} {
			if _, err := decide(t, id, approver, approve); !errors.Is(err, approvals.ErrAlreadyDecided) {
				t.Errorf("approve=%v again: got %v, want ErrAlreadyDecided", approve, err)
			}
		}
		if n := f.count(t, `SELECT count(*) FROM approvals.approval WHERE id = $1 AND decided_at = $2`, id, *first.DecidedAt); n != 1 {
			t.Error("decided_at changed")
		}
		if n := f.tokens(t, id); n != 1 {
			t.Errorf("%d token rows, want 1", n)
		}
	})

	t.Run("outside the pool, on a decided approval", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		if _, err := decide(t, id, approver, false); err != nil {
			t.Fatal(err)
		}
		if _, err := decide(t, id, maya, true); !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want ErrNotAnApprover, because the pool check comes first", err)
		}
	})

	t.Run("a cancelled approval", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		f.exec(t, `UPDATE approvals.approval SET status = 'cancelled' WHERE id = $1`, id)
		if _, err := decide(t, id, approver, true); !errors.Is(err, approvals.ErrAlreadyDecided) {
			t.Errorf("got %v, want ErrAlreadyDecided", err)
		}
	})

	t.Run("past its expiry, before a tick", func(t *testing.T) {
		id := f.open(t, time.Hour)
		f.clock.Add(time.Hour) // expires_at is now, which isn't after now
		if _, err := decide(t, id, approver, true); !errors.Is(err, approvals.ErrExpired) {
			t.Errorf("got %v, want ErrExpired", err)
		}
		if s := f.status(t, id); s != "pending" {
			t.Errorf("status is %q, want still pending until a tick", s)
		}
		if n := f.tokens(t, id); n != 0 {
			t.Errorf("%d token rows, want none", n)
		}
	})

	t.Run("past its expiry, after a tick", func(t *testing.T) {
		id := f.open(t, time.Hour)
		f.clock.Add(2 * time.Hour)
		if _, err := f.svc.Expire(t.Context()); err != nil {
			t.Fatal(err)
		}
		if s := f.status(t, id); s != "expired" {
			t.Fatalf("status is %q after Expire, want expired", s)
		}
		for _, approve := range []bool{true, false} {
			if _, err := decide(t, id, approver, approve); !errors.Is(err, approvals.ErrExpired) {
				t.Errorf("approve=%v: got %v, want ErrExpired, not ErrAlreadyDecided", approve, err)
			}
		}
		if n := f.tokens(t, id); n != 0 {
			t.Errorf("%d token rows, want none", n)
		}
	})

	t.Run("through Jordan's card", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		card := f.card(t, id, approver)
		at := f.clock.Now()
		s, err := f.svc.Decide(t.Context(), approvals.Decision{
			ApprovalID: id, Approve: true, By: approver, Notification: &card,
			Response: &approvals.ChannelResponse{AnswerRef: "act-41", ConversationRef: "conv-41"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if s.Status != "approved" {
			t.Errorf("status is %q, want approved", s.Status)
		}
		n := f.count(t, `SELECT count(*) FROM approvals.notification WHERE id = $1 AND responded_at = $2
			AND response = '{"verb": "approve", "answer_ref": "act-41", "conversation_ref": "conv-41"}'::jsonb`, card, at)
		if n != 1 {
			t.Error("the card's responded_at and response aren't the answer's")
		}
	})

	t.Run("someone else's card", func(t *testing.T) {
		f.exec(t, `INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
			SELECT id, $1, 'declared', '', now() FROM registry."group" WHERE key = 'finance-leads'`, maya)
		t.Cleanup(func() {
			_, _ = f.d.Pool.Exec(context.Background(), `DELETE FROM registry.group_member WHERE principal_id = $1 AND source = 'declared'`, maya)
		})
		id := f.open(t, 24*time.Hour) // the pool is Jordan Blake and Maya Chen
		jordans := f.card(t, id, approver)
		_, err := f.svc.Decide(t.Context(), approvals.Decision{
			ApprovalID: id, Approve: true, By: maya, Notification: &jordans,
			Response: &approvals.ChannelResponse{AnswerRef: "act-42", ConversationRef: "conv-42"},
		})
		if !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("Maya through Jordan's card: got %v, want ErrNotAnApprover", err)
		}
		if s := f.status(t, id); s != "pending" {
			t.Errorf("status is %q, want pending", s)
		}
	})

	t.Run("a card's answer without its response", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		card := f.card(t, id, approver)
		_, err := f.svc.Decide(t.Context(), approvals.Decision{ApprovalID: id, Approve: true, By: approver, Notification: &card})
		if err == nil || errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want an error of its own", err)
		}
		if s := f.status(t, id); s != "pending" {
			t.Errorf("status is %q, want pending", s)
		}
	})

	t.Run("ten at once", func(t *testing.T) {
		id := f.open(t, 24*time.Hour)
		errs := make([]error, 10)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = f.svc.Decide(context.Background(), approvals.Decision{ApprovalID: id, Approve: i%2 == 0, By: approver})
			}()
		}
		wg.Wait()
		decided, refused := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				decided++
			case errors.Is(err, approvals.ErrAlreadyDecided):
				refused++
			default:
				t.Errorf("a decision failed: %v", err)
			}
		}
		if decided != 1 || refused != 9 {
			t.Errorf("%d decided and %d refused as already decided, want 1 and 9", decided, refused)
		}
		want := 0
		if f.status(t, id) == "approved" {
			want = 1
		}
		if n := f.tokens(t, id); n != want {
			t.Errorf("%d token rows, want %d", n, want)
		}
	})
}

// hangUp cancels the caller's context as COMMIT starts, or as it ends, as a
// browser or the bot hanging up then would.
type hangUp struct {
	cancel  context.CancelFunc
	atStart bool
}

func (h hangUp) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if h.atStart && d.SQL == "commit" {
		h.cancel()
	}
	return ctx
}

func (h hangUp) TraceQueryEnd(_ context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if !h.atStart && d.Err == nil && d.CommandTag.String() == "COMMIT" {
		h.cancel()
	}
}

// Once the commit goes, the decision is made, so a caller hanging up from
// then on still gets it, rather than an error for a decision that stands.
func TestDecideOutlivesAHangUp(t *testing.T) {
	f := newFixture(t)
	for name, atStart := range map[string]bool{"as the commit starts": true, "after the commit": false} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cfg := f.d.PoolAs(t, "auro_registry").Config()
			cfg.ConnConfig.Tracer = hangUp{cancel: cancel, atStart: atStart}
			pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			id := f.open(t, 24*time.Hour)
			s, err := approvals.NewService(pool, f.clock.Now).Decide(ctx, approvals.Decision{ApprovalID: id, Approve: true, By: approver})
			if err != nil {
				t.Fatalf("Decide failed for a decision that stands: %v", err)
			}
			if ctx.Err() == nil {
				t.Fatal("setup: the caller's context wasn't cancelled")
			}
			if s.ID != id || s.Status != "approved" || f.status(t, id) != "approved" || f.tokens(t, id) != 1 {
				t.Errorf("the summary is %+v, the row %s with %d tokens; want approved, with one", s, f.status(t, id), f.tokens(t, id))
			}
		})
	}
}
