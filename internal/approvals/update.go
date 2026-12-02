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

// UpdateWithin is how long after an approval closes its cards are still
// updated. An older card stays as it was sent (AURO-193).
const UpdateWithin = time.Hour

// CardUpdate is one delivered card to replace with its approval's outcome,
// once the approval closed (AURO-193). DueUpdates fills every field. It holds
// metadata only (ADR-022): no reason, note or argument.
type CardUpdate struct {
	NotificationID uuid.UUID
	ApprovalID     uuid.UUID
	Refs           map[string]string      // the channel's ids for the card, as Sent recorded them
	Status         string                 // "approved", "denied" or "expired"
	ClosedAt       time.Time              // decided_at, or expires_at when it expired: where UpdateWithin counts from
	DecidedBy      *registry.PrincipalRef // nil when it expired
	DecidedAt      *time.Time             // nil when it expired
	Actor          registry.PrincipalRef
	OnBehalfOf     *registry.PrincipalRef
	Action         string
	Resource       *registry.ResourceRef
	Rule           *registry.RuleRef
}

// Updater replaces a delivered card on its channel. internal/teamsbot fills
// it. Declared apart from Sender and Teller, so a Notifier without one leaves
// every card as it was sent.
type Updater interface {
	Channel() string
	UpdateCard(ctx context.Context, u CardUpdate) (delivered bool, err error)
}

// DueUpdates returns every card on channel that was delivered with refs, pressed
// or not, whose update isn't recorded, and whose approval was approved, denied
// or expired less than UpdateWithin ago. channel is never empty.
func (s *Service) DueUpdates(ctx context.Context, channel string) ([]CardUpdate, error) {
	if channel == "" {
		return nil, errors.New("approvals: due updates: no channel")
	}
	rows, err := queries.New(s.pool).DueUpdates(ctx, queries.DueUpdatesParams{Channel: channel, Since: s.now().Add(-UpdateWithin)})
	if err != nil {
		return nil, fmt.Errorf("approvals: due updates: %w", err)
	}
	updates := make([]CardUpdate, 0, len(rows))
	for _, r := range rows {
		var refs map[string]string
		if err := json.Unmarshal(r.Refs, &refs); err != nil {
			return nil, fmt.Errorf("approvals: due updates: the refs of %s: %w", r.NotificationID, err)
		}
		updates = append(updates, CardUpdate{
			NotificationID: r.NotificationID,
			ApprovalID:     r.ApprovalID,
			Refs:           refs,
			Status:         r.Status,
			ClosedAt:       r.ClosedAt,
			DecidedBy:      registry.NewPrincipalRef(r.DecidedByID, r.DecidedByType, r.DecidedByName),
			DecidedAt:      r.DecidedAt,
			Actor:          registry.PrincipalRef{ID: r.ActorID, Type: r.ActorType, DisplayName: r.ActorName},
			OnBehalfOf:     registry.NewPrincipalRef(r.OnBehalfOfID, r.OnBehalfOfType, r.OnBehalfOfName),
			Action:         r.Action,
			Resource:       registry.NewResourceRef(r.ResourceID, r.ResourceType, r.ResourceName),
			Rule:           registry.NewRuleRef(r.RuleID, &r.RuleKey, r.RuleDescription),
		})
	}
	return updates, nil
}

// UpdateSent records a card's update the channel accepted, shown or not. One
// already recorded is an error, as Sent's is.
func (s *Service) UpdateSent(ctx context.Context, notification uuid.UUID) error {
	n, err := queries.New(s.pool).SetUpdateSent(ctx, queries.SetUpdateSentParams{ID: notification, Now: s.now()})
	if err != nil {
		return fmt.Errorf("approvals: update sent %s: %w", notification, err)
	}
	if n == 0 {
		return fmt.Errorf("approvals: update sent %s: no card awaiting an update has this id", notification)
	}
	return nil
}
