// Package connect records what Auro Connect sends the registry: its runs, one at a
// time per source, and each account's label catalogue (ADR-027, docs/data-model.md).
// A source is created on its first run, keyed by vendor, kind and account.
package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/connect/internal/queries"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The ways a run can refuse a write. Any other error is the database's, marked
// ErrUnavailable when a later attempt can get past it.
var (
	ErrNotFound      = errors.New("connect: no such run")
	ErrNotRunning    = errors.New("connect: the run has finished")
	ErrWrongKind     = errors.New("connect: the run reads another kind of source")
	ErrRunInProgress = errors.New("connect: the source has a running run")
	// ErrEmptyCatalogue refuses a label batch with no labels. The contract refuses
	// one too, and this keeps the catalogue whole if a caller ever skips it.
	ErrEmptyCatalogue = errors.New("connect: an empty label catalogue")
	// ErrRetired refuses every operation once Connect's principal isn't an active
	// app, such as after someone retired it, with nothing written.
	ErrRetired = errors.New("connect: Connect's principal isn't an active app")
)

// The kinds of source Connect reads, as connect.source.kind holds them.
const (
	KindLabels            = "labels"
	KindInteractionExport = "interaction_export"
	KindAudit             = "audit"
)

// Run is one run of a source. Cursor is where the source's last successful run
// got to when this one opened, and is nil on a source's first run.
type Run struct {
	ID         uuid.UUID
	SourceID   uuid.UUID
	Kind       string
	Status     string
	Cursor     *string
	StartedAt  time.Time
	FinishedAt *time.Time
}

// Label is one entry in an account's catalogue, by the vendor's own ids.
type Label struct {
	ExternalID       string
	Name             *string
	Priority         *int32
	ParentExternalID *string
}

// Store is Connect's runs and labels, in Postgres as auro_registry.
type Store struct {
	pool      *pgxpool.Pool
	principal uuid.UUID
}

// New is the store for Connect's principal, the id registry.EnsureConnect gave.
// Every operation's first transaction checks it's still an active app, so
// uuid.Nil, when no token is configured, refuses them all.
func New(pool *pgxpool.Pool, principal uuid.UUID) *Store {
	return &Store{pool: pool, principal: principal}
}

// active is the first thing each operation's first transaction does.
func (s *Store) active(ctx context.Context, tx pgx.Tx) error {
	err := registry.ConnectActive(ctx, tx, s.principal)
	if errors.Is(err, registry.ErrConnectUnusable) {
		return ErrRetired
	}
	return err
}

// Open starts a run of the source, creating the source on first use. It answers
// ErrRunInProgress while another run of the source is running, after closing as
// abandoned any run left open for over an hour.
func (s *Store) Open(ctx context.Context, vendor, kind, accountRef string) (Run, error) {
	var run Run
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.active(ctx, tx); err != nil {
			return err
		}
		q := queries.New(tx)
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		src, err := q.UpsertSource(ctx, queries.UpsertSourceParams{ID: id, Vendor: vendor, Kind: kind, AccountRef: accountRef})
		if err != nil {
			return fmt.Errorf("connect: upsert the source: %w", err)
		}
		if err := q.AbandonRuns(ctx, src.ID); err != nil {
			return fmt.Errorf("connect: close abandoned runs: %w", err)
		}
		running, err := q.HasRunningRun(ctx, src.ID)
		if err != nil {
			return fmt.Errorf("connect: look for a running run: %w", err)
		}
		if running {
			return ErrRunInProgress
		}
		if run.ID, err = uuid.NewV7(); err != nil {
			return err
		}
		started, err := q.InsertRun(ctx, queries.InsertRunParams{ID: run.ID, SourceID: src.ID, CursorBefore: src.Cursor})
		if err != nil {
			return fmt.Errorf("connect: add the run: %w", err)
		}
		run.SourceID, run.Kind, run.Status, run.Cursor, run.StartedAt = src.ID, kind, "running", src.Cursor, started
		return nil
	})
	return run, unavailable(err)
}

// Succeed closes a running run and, given a cursor, moves the source's cursor to
// it in the same transaction. Without one the source's cursor stays.
func (s *Store) Succeed(ctx context.Context, id uuid.UUID, cursorAfter *string, recordsRead int32) (Run, error) {
	return s.close(ctx, id, func(q *queries.Queries, r queries.LockRunRow) (queries.CloseRunParams, error) {
		if cursorAfter != nil {
			if err := q.MoveCursor(ctx, queries.MoveCursorParams{ID: r.SourceID, Cursor: cursorAfter}); err != nil {
				return queries.CloseRunParams{}, fmt.Errorf("connect: move the cursor: %w", err)
			}
		}
		after := r.CursorBefore
		if cursorAfter != nil {
			after = cursorAfter
		}
		return queries.CloseRunParams{Status: "succeeded", CursorAfter: after, RecordsRead: &recordsRead}, nil
	})
}

// Fail closes a running run with Connect's stable code. The source's cursor stays.
func (s *Store) Fail(ctx context.Context, id uuid.UUID, code string, recordsRead *int32) (Run, error) {
	return s.close(ctx, id, func(*queries.Queries, queries.LockRunRow) (queries.CloseRunParams, error) {
		return queries.CloseRunParams{Status: "failed", RecordsRead: recordsRead, Error: &code}, nil
	})
}

func (s *Store) close(ctx context.Context, id uuid.UUID, closing func(*queries.Queries, queries.LockRunRow) (queries.CloseRunParams, error)) (Run, error) {
	var run Run
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.active(ctx, tx); err != nil {
			return err
		}
		q := queries.New(tx)
		if err := q.LockSourceOfRun(ctx, id); err != nil {
			return fmt.Errorf("connect: lock the run's source: %w", err)
		}
		r, err := lockRunning(ctx, q, id)
		if err != nil {
			return err
		}
		params, err := closing(q, r)
		if err != nil {
			return err
		}
		params.ID = id
		finished, err := q.CloseRun(ctx, params)
		if err != nil {
			return fmt.Errorf("connect: close the run: %w", err)
		}
		run = Run{ID: r.ID, SourceID: r.SourceID, Kind: r.Kind, Status: params.Status, Cursor: r.CursorBefore, StartedAt: r.StartedAt, FinishedAt: finished}
		return nil
	})
	return run, unavailable(err)
}

// CheckInteractionsRun answers whether a run can take interactions: it exists, is
// running and reads an export or the audit.
func (s *Store) CheckInteractionsRun(ctx context.Context, id uuid.UUID) error {
	return unavailable(pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.active(ctx, tx); err != nil {
			return err
		}
		r, err := lockRunning(ctx, queries.New(tx), id)
		if err == nil && r.Kind == KindLabels {
			return ErrWrongKind
		}
		return err
	}))
}

// PutLabels replaces the catalogue of the run's vendor and account: it upserts
// every label by its external id, links each to its parent, and retires the
// account's labels that labels doesn't hold. A label sent twice counts once, as
// first sent. It answers how many it upserted and retired.
func (s *Store) PutLabels(ctx context.Context, id uuid.UUID, labels []Label) (upserted, retired int64, err error) {
	if len(labels) == 0 {
		return 0, 0, ErrEmptyCatalogue
	}
	rows, ids, err := labelRows(labels)
	if err != nil {
		return 0, 0, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.active(ctx, tx); err != nil {
			return err
		}
		q := queries.New(tx)
		r, err := lockRunning(ctx, q, id)
		if err != nil {
			return err
		}
		if r.Kind != KindLabels {
			return ErrWrongKind
		}
		if upserted, err = q.UpsertLabels(ctx, queries.UpsertLabelsParams{Vendor: r.Vendor, AccountRef: r.AccountRef, Labels: rows}); err != nil {
			return fmt.Errorf("connect: upsert the labels: %w", err)
		}
		if err := q.SetLabelParents(ctx, queries.SetLabelParentsParams{Vendor: r.Vendor, AccountRef: r.AccountRef, Labels: rows}); err != nil {
			return fmt.Errorf("connect: link the labels' parents: %w", err)
		}
		if retired, err = q.RetireLabels(ctx, queries.RetireLabelsParams{Vendor: r.Vendor, AccountRef: r.AccountRef, ExternalIds: ids}); err != nil {
			return fmt.Errorf("connect: retire the missing labels: %w", err)
		}
		return nil
	})
	return upserted, retired, unavailable(err)
}

// labelRows is the batch as the queries read it, one row per external id, and
// those ids. An upsert can't touch one row twice, so a repeated id is dropped.
func labelRows(labels []Label) ([]byte, []string, error) {
	type row struct {
		ID               uuid.UUID `json:"id"`
		ExternalID       string    `json:"external_id"`
		Name             *string   `json:"name"`
		Priority         *int32    `json:"priority"`
		ParentExternalID *string   `json:"parent_external_id"`
	}
	rows := make([]row, 0, len(labels))
	ids := make([]string, 0, len(labels))
	seen := make(map[string]bool, len(labels))
	for _, l := range labels {
		if seen[l.ExternalID] {
			continue
		}
		seen[l.ExternalID] = true
		id, err := uuid.NewV7()
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, row{ID: id, ExternalID: l.ExternalID, Name: l.Name, Priority: l.Priority, ParentExternalID: l.ParentExternalID})
		ids = append(ids, l.ExternalID)
	}
	b, err := json.Marshal(rows)
	return b, ids, err
}

// lockRunning locks the run and answers ErrNotFound or ErrNotRunning when it
// can't be written to. A run closed as abandoned is no longer running.
func lockRunning(ctx context.Context, q *queries.Queries, id uuid.UUID) (queries.LockRunRow, error) {
	r, err := q.LockRun(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return r, ErrNotFound
	case err != nil:
		return r, fmt.Errorf("connect: lock the run: %w", err)
	case r.Status != "running":
		return r, ErrNotRunning
	}
	return r, nil
}
