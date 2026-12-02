// Package teamsbot is the registry's client of the Teams bot (AURO-28). The
// notifier gives it each approver's card, and it posts the card to the bot's
// /api/notify, which sends the Adaptive Card in Teams. Once an approval that
// acted for a person is decided, it posts that person's notice to
// /api/notify-requester (AURO-163). Once an approval closes, it posts each
// delivered card's update to /api/update-card (AURO-193). It's a client of Auro's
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

// Client sends cards, notices and cards' updates to the bot at one base URL,
// with the notify token.
type Client struct {
	notify string // the base URL plus /api/notify
	tell   string // the base URL plus /api/notify-requester
	update string // the base URL plus /api/update-card
	token  string
	http   *http.Client
}

var (
	_ approvals.Sender = (*Client)(nil)
	_ approvals.Teller = (*Client)(nil)
)

var _ approvals.Updater = (*Client)(nil)

// New is a client of the bot at baseURL, AURO_TEAMS_BOT_URL, which sends token,
// AURO_TEAMS_BOT_NOTIFY_TOKEN, as its bearer token. Each send has 10 seconds.
func New(baseURL, token string) *Client {
	return &Client{
		notify: strings.TrimRight(baseURL, "/") + "/api/notify",
		tell:   strings.TrimRight(baseURL, "/") + "/api/notify-requester",
		update: strings.TrimRight(baseURL, "/") + "/api/update-card",
		token:  token,
		http:   &http.Client{Timeout: 10 * time.Second},
	}
}

// Channel is the channel this client sends cards, notices and updates on.
func (c *Client) Channel() string { return "teams" }

// Send posts one ApprovalCard. A 200 with a CardDelivery is the answer.
// Anything else is an error that names the status, or that the answer wasn't a
// CardDelivery, and never holds the body.
func (c *Client) Send(ctx context.Context, card approvals.Card) (delivered bool, refs map[string]string, err error) {
	return c.post(ctx, c.notify, "card", wireCard(card))
}

// Tell posts one RequesterNotice, with the same rules as Send: a 200 with a
// CardDelivery is the answer, and an error never holds the body.
func (c *Client) Tell(ctx context.Context, n approvals.Notice) (delivered bool, refs map[string]string, err error) {
	return c.post(ctx, c.tell, "notice", wireNotice(n))
}

// UpdateCard posts one CardUpdate, with the same rules as Send. Only delivered
// is read from the answer, because a card's refs don't change.
func (c *Client) UpdateCard(ctx context.Context, u approvals.CardUpdate) (delivered bool, err error) {
	delivered, _, err = c.post(ctx, c.update, "update", wireUpdate(u))
	return delivered, err
}

// post sends v as JSON to url, and reads the bot's CardDelivery. what names v
// in an error.
func (c *Client) post(ctx context.Context, url, what string, v any) (delivered bool, refs map[string]string, err error) {
	body, err := json.Marshal(v)
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: encode the %s: %w", what, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return false, nil, fmt.Errorf("teamsbot: send the %s: %w", what, err)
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

// notice is RequesterNotice as the contract writes it (approvals.tsp), and
// nothing more: no note and no tool's arguments (ADR-022).
type notice struct {
	NoticeID       uuid.UUID    `json:"noticeId"`
	ApprovalID     uuid.UUID    `json:"approvalId"`
	Recipient      []identity   `json:"recipient"`
	Status         string       `json:"status"`
	DecidedBy      principalRef `json:"decidedBy"`
	DecidedAt      time.Time    `json:"decidedAt"`
	Actor          principalRef `json:"actor"`
	Action         string       `json:"action"`
	Resource       *resourceRef `json:"resource,omitempty"`
	RetryExpiresAt *time.Time   `json:"retryExpiresAt,omitempty"`
}

func wireNotice(n approvals.Notice) notice {
	out := notice{
		NoticeID:       n.NoticeID,
		ApprovalID:     n.ApprovalID,
		Recipient:      make([]identity, len(n.Recipient)),
		Status:         n.Status,
		DecidedBy:      principal(n.DecidedBy),
		DecidedAt:      n.DecidedAt,
		Actor:          principal(n.Actor),
		Action:         n.Action,
		RetryExpiresAt: n.RetryExpiresAt,
	}
	for i, id := range n.Recipient {
		out.Recipient[i] = identity{Issuer: id.Issuer, Subject: id.Subject}
	}
	if r := n.Resource; r != nil {
		out.Resource = &resourceRef{ID: r.ID, Type: r.Type, DisplayName: r.DisplayName}
	}
	return out
}

// cardUpdate is CardUpdate as the contract writes it (approvals.tsp), and
// nothing more: no reason, note or tool's arguments (ADR-022), and not when it
// closed, which only the notifier reads.
type cardUpdate struct {
	NotificationID uuid.UUID         `json:"notificationId"`
	ApprovalID     uuid.UUID         `json:"approvalId"`
	Refs           map[string]string `json:"refs"`
	Status         string            `json:"status"`
	DecidedBy      *principalRef     `json:"decidedBy,omitempty"`
	DecidedAt      *time.Time        `json:"decidedAt,omitempty"`
	Actor          principalRef      `json:"actor"`
	OnBehalfOf     *principalRef     `json:"onBehalfOf,omitempty"`
	Action         string            `json:"action"`
	Resource       *resourceRef      `json:"resource,omitempty"`
	Rule           *ruleRef          `json:"rule,omitempty"`
}

func wireUpdate(u approvals.CardUpdate) cardUpdate {
	out := cardUpdate{
		NotificationID: u.NotificationID,
		ApprovalID:     u.ApprovalID,
		Refs:           u.Refs,
		Status:         u.Status,
		DecidedAt:      u.DecidedAt,
		Actor:          principal(u.Actor),
		Action:         u.Action,
	}
	if out.Refs == nil {
		out.Refs = map[string]string{}
	}
	if u.DecidedBy != nil {
		p := principal(*u.DecidedBy)
		out.DecidedBy = &p
	}
	if u.OnBehalfOf != nil {
		p := principal(*u.OnBehalfOf)
		out.OnBehalfOf = &p
	}
	if r := u.Resource; r != nil {
		out.Resource = &resourceRef{ID: r.ID, Type: r.Type, DisplayName: r.DisplayName}
	}
	if r := u.Rule; r != nil {
		out.Rule = &ruleRef{ID: r.ID, Key: r.Key, Description: r.Description}
	}
	return out
}

func principal(p registry.PrincipalRef) principalRef {
	return principalRef{ID: p.ID, Type: p.Type, DisplayName: p.DisplayName}
}
