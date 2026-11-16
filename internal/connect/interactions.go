package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/connect/internal/queries"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// Decider is the Authorizer's Decide, as recording an interaction uses it.
type Decider interface {
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
}

// InvalidError is a batch Decide would refuse: the index, and the field, never the value.
type InvalidError struct {
	Index int
	Err   error
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("connect: interaction %d: %v", e.Index, e.Err)
}
func (e *InvalidError) Unwrap() error { return e.Err }

// DecideError is a failed Decide, which stops the batch, wrapping the Decider's error.
type DecideError struct {
	Index int
	Err   error
}

func (e *DecideError) Error() string {
	return fmt.Sprintf("connect: decide interaction %d: %v", e.Index, e.Err)
}
func (e *DecideError) Unwrap() error { return e.Err }

// Actor is a principal as Connect names it, by issuer and subject.
type Actor struct {
	Type    policy.PrincipalType
	Issuer  string
	Subject string
}

// Item is something the vendor's AI read.
type Item struct {
	Ref          string
	ResourceKey  *string
	LabelAtRead  *string // audit runs
	LabelAtCheck *string // export runs, and an audit's Contexts file
}

// Interaction is one prompt Connect read.
type Interaction struct {
	ThreadRef, MessageRef string
	OccurredAt            time.Time
	Agent                 Actor
	Person                *Actor
	Items                 []Item
	AppClass              *string
}

// Result is what recording an interaction wrote or found.
type Result struct {
	ThreadRef, MessageRef string
	InteractionID         uuid.UUID
	Status                string
	// DecisionID is the decision written or found, and uuid.Nil when the row has
	// none yet: an audit's row whose Decide failed or hasn't run, sent by an
	// export, which never decides an audit's row. connect.tsp says so too.
	DecisionID uuid.UUID
}

// Record writes each interaction of an export or audit run and has it decided,
// in batch order (design.md, "Interactions"). Every request is checked before
// anything is written, so a batch Decide would refuse writes nothing: an
// *InvalidError. Each interaction's row is committed first, then the matching
// rules run under a lock and call Decide only when they say so. A failed Decide
// stops the batch with a *DecideError, keeping what went before.
func (s *Store) Record(ctx context.Context, runID uuid.UUID, batch []Interaction, d Decider) ([]Result, error) {
	var run queries.LockRunRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if err := s.active(ctx, tx); err != nil {
			return err
		}
		run, err = lockRunning(ctx, queries.New(tx), runID)
		return err
	})
	switch {
	case err != nil:
		return nil, unavailable(err)
	case run.Kind == KindLabels:
		return nil, ErrWrongKind
	}

	reqs := make([]policy.Request, len(batch))
	for i, in := range batch {
		reqs[i] = request(run, in)
		if err := reqs[i].Validate(); err != nil {
			return nil, &InvalidError{Index: i, Err: err}
		}
	}

	results := make([]Result, 0, len(batch))
	for i, in := range batch {
		id, person, err := s.write(ctx, runID, run.Kind, in)
		if err != nil {
			return results, unavailable(err)
		}
		res, err := s.match(ctx, run, id, person, in, reqs[i], d)
		var failed *DecideError
		if errors.As(err, &failed) {
			failed.Index = i
			return results, failed
		}
		if err != nil {
			return results, unavailable(err)
		}
		results = append(results, res)
	}
	return results, nil
}

// request is the Decide request for an interaction of run, from design.md's
// field table. interaction_id is set once the row exists.
func request(run queries.LockRunRow, in Interaction) policy.Request {
	r := policy.Request{
		EntryPoint: policy.EntryPointConnect, Kind: policy.KindObservation, Identification: policy.IdentificationObserved,
		Actor:    policy.Principal{Type: in.Agent.Type, Issuer: in.Agent.Issuer, Subject: in.Agent.Subject},
		Action:   policy.ActionRead,
		Refs:     map[string]string{"thread": in.ThreadRef, "message": in.MessageRef},
		Findings: map[string]any{"provisional": run.Kind == KindInteractionExport, "items": len(in.Items)},
	}
	if in.AppClass != nil {
		r.Refs["app_class"] = *in.AppClass
	}
	if p := in.Person; p != nil {
		r.OnBehalfOf = &policy.Principal{Type: p.Type, Issuer: p.Issuer, Subject: p.Subject}
	}
	seen := map[string]bool{}
	for _, it := range in.Items {
		if r.Resource == nil && it.ResourceKey != nil {
			r.Resource = &policy.Resource{Type: policy.ResourceDataSource, Key: *it.ResourceKey}
		}
		// An audit item counts both fields, so neither can drop a label. At most
		// 32 items with two labels each is 64, which is Validate's limit.
		labels := []*string{it.LabelAtCheck}
		if run.Kind == KindAudit {
			labels = []*string{it.LabelAtRead, it.LabelAtCheck}
		}
		for _, label := range labels {
			if label != nil && !seen[*label] {
				seen[*label] = true
				r.Labels = append(r.Labels, policy.Label{Vendor: run.Vendor, Account: run.AccountRef, ID: *label})
			}
		}
	}
	return r
}

// write is the first transaction: the run, the agent and the person, then the
// interaction's row, or its items merged into the row its keys already have. A
// new export row is provisional, and a new audit row unmatched, both with no
// decision until the second transaction. It returns the row and the person.
func (s *Store) write(ctx context.Context, runID uuid.UUID, kind string, in Interaction) (id uuid.UUID, person *uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		run, err := lockRunning(ctx, q, runID)
		if err != nil {
			return err
		}
		agent, err := observe(ctx, tx, in.Agent)
		if err != nil {
			return err
		}
		if in.Person != nil {
			pid, err := observe(ctx, tx, *in.Person)
			if err != nil {
				return err
			}
			person = &pid
		}
		var keys []string
		for _, it := range in.Items {
			if it.ResourceKey != nil {
				keys = append(keys, *it.ResourceKey)
			}
		}
		resources, err := registry.ResourceIDs(ctx, tx, keys)
		if err != nil {
			return err
		}
		// Through the merge, so a ref sent twice is one item, and from an empty
		// slice, not nil, so no items are stored as [], never null.
		incoming := mergeItems([]storedItem{}, storedItems(in.Items, resources))
		items, err := json.Marshal(incoming)
		if err != nil {
			return err
		}
		where := queries.LockInteractionParams{Vendor: run.Vendor, AccountRef: run.AccountRef, ThreadRef: in.ThreadRef, MessageRef: in.MessageRef}
		if id, err = uuid.NewV7(); err != nil {
			return err
		}
		status := "provisional"
		if kind == KindAudit {
			status = "unmatched"
		}
		_, err = q.InsertInteraction(ctx, queries.InsertInteractionParams{
			ID: id, Vendor: where.Vendor, AccountRef: where.AccountRef, ThreadRef: where.ThreadRef, MessageRef: where.MessageRef,
			AgentID: &agent, PersonID: person, OccurredAt: &in.OccurredAt, Status: status, Items: items,
		})
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("connect: add the interaction: %w", err)
		}
		row, err := q.LockInteraction(ctx, where)
		if err != nil {
			return fmt.Errorf("connect: lock the interaction: %w", err)
		}
		id = row.ID
		var stored []storedItem
		if err := json.Unmarshal(row.Items, &stored); err != nil {
			return fmt.Errorf("connect: read the interaction's items: %w", err)
		}
		before, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		if items, err = json.Marshal(mergeItems(stored, incoming)); err != nil {
			return err
		}
		// Sent again with nothing new, the row isn't touched, not even updated_at.
		if string(items) == string(before) {
			return nil
		}
		if err := q.SetInteractionItems(ctx, queries.SetInteractionItemsParams{ID: row.ID, Items: items}); err != nil {
			return fmt.Errorf("connect: merge the interaction's items: %w", err)
		}
		return nil
	})
	return id, person, err
}

// observe resolves an actor through the registry, which adds an unknown one as
// observed. A person's identity is an OIDC one, and a vendor agent's the vendor's.
func observe(ctx context.Context, tx pgx.Tx, a Actor) (uuid.UUID, error) {
	kind := "vendor"
	if a.Type == policy.PrincipalPerson {
		kind = "oidc"
	}
	id, err := registry.ObservePrincipal(ctx, tx, a.Type, a.Issuer, a.Subject, kind)
	if err != nil {
		return uuid.Nil, fmt.Errorf("connect: resolve the %s: %w", a.Type, err)
	}
	return id, nil
}

// storedItem is an item as connect.interaction.items holds it: refs, the
// resource's id and label ids only (docs/data-model.md).
type storedItem struct {
	Ref          string     `json:"ref"`
	ResourceID   *uuid.UUID `json:"resource_id,omitempty"`
	LabelsAtRead []string   `json:"labels_at_read,omitempty"`
	LabelAtCheck *string    `json:"label_at_check,omitempty"`
}

func storedItems(items []Item, resources map[string]uuid.UUID) []storedItem {
	out := make([]storedItem, 0, len(items))
	for _, it := range items {
		s := storedItem{Ref: it.Ref, LabelAtCheck: it.LabelAtCheck}
		if it.ResourceKey != nil {
			if id, ok := resources[*it.ResourceKey]; ok {
				s.ResourceID = &id
			}
		}
		if it.LabelAtRead != nil {
			s.LabelsAtRead = []string{*it.LabelAtRead}
		}
		out = append(out, s)
	}
	return out
}

// mergeItems adds incoming to stored by ref. A new ref is added. A ref already
// there gains the incoming label read and resource, and takes the incoming
// label check in place of its own, so no label is lost.
func mergeItems(stored, incoming []storedItem) []storedItem {
	at := make(map[string]int, len(stored))
	for i, s := range stored {
		at[s.Ref] = i
	}
	for _, in := range incoming {
		i, ok := at[in.Ref]
		if !ok {
			at[in.Ref] = len(stored)
			stored = append(stored, in)
			continue
		}
		s := &stored[i]
		for _, l := range in.LabelsAtRead {
			if !slices.Contains(s.LabelsAtRead, l) {
				s.LabelsAtRead = append(s.LabelsAtRead, l)
			}
		}
		if in.LabelAtCheck != nil {
			s.LabelAtCheck = in.LabelAtCheck
		}
		if s.ResourceID == nil {
			s.ResourceID = in.ResourceID
		}
	}
	return stored
}
