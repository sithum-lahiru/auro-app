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

// Card is one notification to send. Claim fills every field but the inbox
// link, because Service has no public URL. The Notifier sets that from
// PublicURL before Send.
type Card struct {
	NotificationID uuid.UUID
	ApprovalID     uuid.UUID
	// Recipient is every identity the approver holds. The channel uses the one
	// it reaches.
	Recipient   []Identity
	Actor       registry.PrincipalRef
	OnBehalfOf  *registry.PrincipalRef
	Action      string
	Resource    *registry.ResourceRef
	Rule        *registry.RuleRef
	Reason      string // the pending decision's reason, one plain sentence
	RequestedAt time.Time
	ExpiresAt   time.Time
	InboxURL    string
}

// Identity is an identity as its issuer names it.
type Identity struct {
	Issuer, Subject string
}

// Sender delivers one card on its channel. internal/teamsbot fills it, and
// tests fake it. Declared here, by its consumer (ADR-028).
type Sender interface {
	Channel() string
	Send(ctx context.Context, c Card) (delivered bool, refs map[string]string, err error)
}

// StatusError is a channel's answer that wasn't a success, by its HTTP status
// alone, so a log line can name it without the body.
type StatusError struct {
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("approvals: the channel answered %d", e.Status)
}

// ErrBadAnswer is a channel's success whose body isn't what the contract says.
var ErrBadAnswer = errors.New("approvals: the channel's answer isn't a CardDelivery")

// Claim adds a notification row on channel for every approver of a pending,
// unexpired approval who has none there, then returns every row on channel
// not yet sent whose approval is still pending and unexpired. channel is
// never empty.
func (s *Service) Claim(ctx context.Context, channel string) ([]Card, error) {
	if channel == "" {
		return nil, errors.New("approvals: claim: no channel")
	}
	now := s.now()
	q := queries.New(s.pool)
	missing, err := q.MissingCards(ctx, queries.MissingCardsParams{Channel: channel, Now: now})
	if err != nil {
		return nil, fmt.Errorf("approvals: claim: find the missing cards: %w", err)
	}
	if len(missing) > 0 {
		add := queries.InsertCardsParams{Channel: channel, Now: now}
		for _, m := range missing {
			add.Ids = append(add.Ids, uuid.Must(uuid.NewV7()))
			add.ApprovalIds = append(add.ApprovalIds, m.ApprovalID)
			add.ApproverIds = append(add.ApproverIds, m.ApproverID)
		}
		if err := q.InsertCards(ctx, add); err != nil {
			return nil, fmt.Errorf("approvals: claim: add the cards: %w", err)
		}
	}
	rows, err := q.DueCards(ctx, queries.DueCardsParams{Channel: channel, Now: now})
	if err != nil {
		return nil, fmt.Errorf("approvals: claim: read the cards: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	approvers := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		approvers = append(approvers, r.ApproverID)
	}
	ids, err := q.IdentitiesOf(ctx, approvers)
	if err != nil {
		return nil, fmt.Errorf("approvals: claim: read the recipients: %w", err)
	}
	held := map[uuid.UUID][]Identity{}
	for _, id := range ids {
		held[id.PrincipalID] = append(held[id.PrincipalID], Identity{Issuer: id.Issuer, Subject: id.Subject})
	}
	cards := make([]Card, len(rows))
	for i, r := range rows {
		cards[i] = Card{
			NotificationID: r.NotificationID,
			ApprovalID:     r.ApprovalID,
			Recipient:      held[r.ApproverID],
			Actor:          registry.PrincipalRef{ID: r.ActorID, Type: r.ActorType, DisplayName: r.ActorName},
			OnBehalfOf:     registry.NewPrincipalRef(r.OnBehalfOfID, r.OnBehalfOfType, r.OnBehalfOfName),
			Action:         r.Action,
			Resource:       registry.NewResourceRef(r.ResourceID, r.ResourceType, r.ResourceName),
			Rule:           registry.NewRuleRef(r.RuleID, &r.RuleKey, r.RuleDescription),
			Reason:         r.Reason,
			RequestedAt:    r.RequestedAt,
			ExpiresAt:      r.ExpiresAt,
		}
	}
	return cards, nil
}

// Sent records a card the channel accepted, delivered or not. A card already
// recorded is an error, so a second send can't overwrite the first's refs.
func (s *Service) Sent(ctx context.Context, notification uuid.UUID, delivered bool, refs map[string]string) error {
	if refs == nil {
		refs = map[string]string{}
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return fmt.Errorf("approvals: sent %s: %w", notification, err)
	}
	n, err := queries.New(s.pool).SetSent(ctx, queries.SetSentParams{ID: notification, Now: s.now(), Delivered: delivered, Refs: b})
	if err != nil {
		return fmt.Errorf("approvals: sent %s: %w", notification, err)
	}
	if n == 0 {
		return fmt.Errorf("approvals: sent %s: no unsent card has this id", notification)
	}
	return nil
}
