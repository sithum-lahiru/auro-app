// Package teamsbot is the registry's client of the Teams bot (AURO-28). The
// notifier gives it each approver's card, and it posts the card to the bot's
// /api/notify, which sends the Adaptive Card in Teams. It's a client of Auro's
// own service, as internal/azurevm is of the VM's metadata, so it has its own
// net/http exception in .golangci.yml.
package teamsbot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The most of the bot's answer this reads, which a CardDelivery never nears.
const maxAnswer = 64 << 10

// Client sends cards to the bot at one base URL, with the notify token.
type Client struct {
	notify string // the base URL plus /api/notify
	token  string
	http   *http.Client
}

var _ approvals.Sender = (*Client)(nil)

// New is a client of the bot at baseURL, AURO_TEAMS_BOT_URL, which sends token,
// AURO_TEAMS_BOT_NOTIFY_TOKEN, as its bearer token. Each send has 10 seconds.
func New(baseURL, token string) *Client {
	return &Client{
		notify: strings.TrimRight(baseURL, "/") + "/api/notify",
		token:  token,
		http:   &http.Client{Timeout: 10 * time.Second},
	}
}

// Channel is the notification channel this client sends on.
func (c *Client) Channel() string { return "teams" }

// Send posts one ApprovalCard. A 200 with a CardDelivery is the answer.
// Anything else is an error that names the status, or that the answer wasn't a
// CardDelivery, and never holds the body.
func (c *Client) Send(ctx context.Context, card approvals.Card) (delivered bool, refs map[string]string, err error) {
	body, err := json.Marshal(wireCard(card))
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: encode the card: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.notify, bytes.NewReader(body))
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: send the card: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer))
		return false, nil, &approvals.StatusError{Status: resp.StatusCode}
	}
	var answer struct {
		Delivered *bool             `json:"delivered"`
		Refs      map[string]string `json:"refs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil || answer.Delivered == nil || answer.Refs == nil {
		return false, nil, approvals.ErrBadAnswer
	}
	return *answer.Delivered, answer.Refs, nil
}

// card is ApprovalCard as the contract writes it (approvals.tsp), and nothing
// more: metadata only, never a tool's arguments (ADR-022).
type card struct {
	NotificationID uuid.UUID     `json:"notificationId"`
	ApprovalID     uuid.UUID     `json:"approvalId"`
	Recipient      []identity    `json:"recipient"`
	Actor          principalRef  `json:"actor"`
	OnBehalfOf     *principalRef `json:"onBehalfOf,omitempty"`
	Action         string        `json:"action"`
	Resource       *resourceRef  `json:"resource,omitempty"`
	Rule           *ruleRef      `json:"rule,omitempty"`
	Reason         string        `json:"reason"`
	RequestedAt    time.Time     `json:"requestedAt"`
	ExpiresAt      time.Time     `json:"expiresAt"`
	InboxURL       string        `json:"inboxUrl"`
}

type identity struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

type principalRef struct {
	ID          uuid.UUID `json:"id"`
	Type        string    `json:"type"`
	DisplayName *string   `json:"displayName,omitempty"`
}

type resourceRef struct {
	ID          uuid.UUID `json:"id"`
	Type        string    `json:"type"`
	DisplayName *string   `json:"displayName,omitempty"`
}

type ruleRef struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Description *string   `json:"description,omitempty"`
}

func wireCard(c approvals.Card) card {
	out := card{
		NotificationID: c.NotificationID,
		ApprovalID:     c.ApprovalID,
		Recipient:      make([]identity, len(c.Recipient)),
		Actor:          principal(c.Actor),
		Action:         c.Action,
		Reason:         c.Reason,
		RequestedAt:    c.RequestedAt,
		ExpiresAt:      c.ExpiresAt,
		InboxURL:       c.InboxURL,
	}
	for i, id := range c.Recipient {
		out.Recipient[i] = identity{Issuer: id.Issuer, Subject: id.Subject}
	}
	if c.OnBehalfOf != nil {
		p := principal(*c.OnBehalfOf)
		out.OnBehalfOf = &p
	}
	if r := c.Resource; r != nil {
		out.Resource = &resourceRef{ID: r.ID, Type: r.Type, DisplayName: r.DisplayName}
	}
	if r := c.Rule; r != nil {
		out.Rule = &ruleRef{ID: r.ID, Key: r.Key, Description: r.Description}
	}
	return out
}

func principal(p registry.PrincipalRef) principalRef {
	return principalRef{ID: p.ID, Type: p.Type, DisplayName: p.DisplayName}
}
