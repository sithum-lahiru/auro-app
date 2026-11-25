package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// Notice is one message to the person an approval acted for, once it's
// decided, so they know to ask again (AURO-163). DueNotices fills every field.
// It holds metadata only (ADR-022): no note and no argument.
type Notice struct {
	NoticeID       uuid.UUID
	ApprovalID     uuid.UUID
	Recipient      []Identity // every identity the person holds
	Status         string     // "approved" or "denied"
	DecidedBy      registry.PrincipalRef
	DecidedAt      time.Time
	Actor          registry.PrincipalRef
	Action         string
	Resource       *registry.ResourceRef
	RetryExpiresAt *time.Time // the token's expiry, only when approved
}

// Teller tells a person on its channel. internal/teamsbot fills it. Declared
// apart from Sender, so a Notifier with only a Sender sends no notices.
type Teller interface {
	Channel() string
	Tell(ctx context.Context, n Notice) (delivered bool, refs map[string]string, err error)
}

// DueNotices returns every notice not yet sent that was created less than
// RetryWindow ago, less any approved one whose token is already used. Decide
// writes a notice at the decision's time, so the window is the token's.
func (s *Service) DueNotices(ctx context.Context) ([]Notice, error) {
	q := queries.New(s.pool)
	rows, err := q.DueNotices(ctx, s.now().Add(-RetryWindow))
	if err != nil {
		return nil, fmt.Errorf("approvals: due notices: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	people := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		people = append(people, r.PersonID)
	}
	ids, err := q.IdentitiesOf(ctx, people)
	if err != nil {
		return nil, fmt.Errorf("approvals: due notices: read the recipients: %w", err)
	}
	held := map[uuid.UUID][]Identity{}
	for _, id := range ids {
		held[id.PrincipalID] = append(held[id.PrincipalID], Identity{Issuer: id.Issuer, Subject: id.Subject})
	}
	notices := make([]Notice, len(rows))
	for i, r := range rows {
		n := Notice{
			NoticeID:   r.NoticeID,
			ApprovalID: r.ApprovalID,
			Recipient:  held[r.PersonID],
			Status:     r.Status,
			DecidedBy:  registry.PrincipalRef{ID: r.DecidedByID, Type: r.DecidedByType, DisplayName: r.DecidedByName},
			DecidedAt:  r.DecidedAt,
			Actor:      registry.PrincipalRef{ID: r.ActorID, Type: r.ActorType, DisplayName: r.ActorName},
			Action:     r.Action,
			Resource:   registry.NewResourceRef(r.ResourceID, r.ResourceType, r.ResourceName),
		}
		// Only an approval has a token, so a deny never carries a retry window.
		if r.Status == "approved" {
			n.RetryExpiresAt = r.RetryExpiresAt
		}
		notices[i] = n
	}
	return notices, nil
}

// Told records a notice the channel accepted, delivered or not, and the
// channel that took it. A notice already recorded is an error, so a second
// send can't overwrite the first's refs.
func (s *Service) Told(ctx context.Context, notice uuid.UUID, channel string, delivered bool, refs map[string]string) error {
	if channel == "" {
		return errors.New("approvals: told: no channel")
	}
	if refs == nil {
		refs = map[string]string{}
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return fmt.Errorf("approvals: told %s: %w", notice, err)
	}
	n, err := queries.New(s.pool).SetTold(ctx, queries.SetToldParams{
		ID: notice, Channel: channel, Now: s.now(), Delivered: delivered, Refs: b,
	})
	if err != nil {
		return fmt.Errorf("approvals: told %s: %w", notice, err)
	}
	if n == 0 {
		return fmt.Errorf("approvals: told %s: no unsent notice has this id", notice)
	}
	return nil
}
