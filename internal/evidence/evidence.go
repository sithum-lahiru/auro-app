// Package evidence lists evidence packs and serves a ready pack's file, after
// checking it against the SHA-256 its row holds. Files are read through os.Root,
// so no storage key reaches outside AURO_EVIDENCE_DIR.
package evidence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/evidence/internal/queries"
	"github.com/Type-B-Digital/auro/internal/page"
)

// StatusReady is the one status whose file can be downloaded.
const StatusReady = "ready"

var (
	ErrNotFound = errors.New("evidence: no such pack")
	ErrNotReady = errors.New("evidence: the pack isn't ready")
	// ErrMissing is a ready pack with no file, or a Packs with no directory.
	ErrMissing = errors.New("evidence: the pack's file is missing")
	// ErrMismatch is a file whose SHA-256 isn't the row's.
	ErrMismatch = errors.New("evidence: the pack's file doesn't match its hash")
)

// Pack is one evidence.pack row, as the console shows it.
type Pack struct {
	ID          uuid.UUID
	Key         string
	PeriodStart time.Time // a date, at midnight UTC
	PeriodEnd   time.Time
	Status      string
	CreatedAt   time.Time
	FinishedAt  *time.Time
	SHA256      []byte // nil until the pack is ready
}

// Packs reads pack rows and their files.
type Packs struct {
	q    *queries.Queries
	root *os.Root
}

// New reads pack rows from pool and pack files from dir, through os.Root, so no
// storage key can reach outside it. dir "" opens no root, and File answers
// ErrMissing for every ready pack.
func New(pool *pgxpool.Pool, dir string) (*Packs, error) {
	p := &Packs{q: queries.New(pool)}
	if dir == "" {
		return p, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("evidence: open the evidence directory: %w", err)
	}
	p.root = root
	return p, nil
}

// List is up to limit packs older than after, newest first, and the cursor for
// the next page, which is nil on the last one. limit is 1 to 200, already checked
// by the API.
func (p *Packs) List(ctx context.Context, after *page.Cursor, limit int) ([]Pack, *page.Cursor, error) {
	// One more than limit, to know whether there's a next page.
	params := queries.ListPacksParams{RowLimit: int32(limit + 1)}
	if after != nil {
		params.Paged, params.AfterAt, params.AfterID = true, after.At, after.ID
	}
	rows, err := p.q.ListPacks(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("evidence: list the packs: %w", err)
	}
	var next *page.Cursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next = &page.Cursor{At: last.CreatedAt, ID: last.ID}
	}
	packs := make([]Pack, len(rows))
	for i, row := range rows {
		packs[i] = packFrom(row)
	}
	return packs, next, nil
}

// File is a ready pack's bytes, after checking them against the row's sha256.
// ErrNotFound, ErrNotReady, ErrMissing when the row is ready but no file is
// there or New got no dir, ErrMismatch, or an error for a key os.Root refused.
// The whole file is read before the check, so nothing unchecked is returned.
func (p *Packs) File(ctx context.Context, id uuid.UUID) (Pack, []byte, error) {
	row, err := p.q.GetPack(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Pack{}, nil, ErrNotFound
	case err != nil:
		return Pack{}, nil, fmt.Errorf("evidence: get the pack: %w", err)
	case row.Status != StatusReady:
		return Pack{}, nil, ErrNotReady
	case p.root == nil || row.StorageKey == nil:
		return Pack{}, nil, ErrMissing
	}
	data, err := p.root.ReadFile(filepath.FromSlash(*row.StorageKey))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Pack{}, nil, ErrMissing
	case err != nil:
		return Pack{}, nil, fmt.Errorf("evidence: read the pack's file: %w", err)
	}
	// A ready row with no sha256 never matches, so an unchecked file isn't served.
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], row.Sha256) {
		return Pack{}, nil, ErrMismatch
	}
	return packFrom(queries.ListPacksRow(row)), data, nil
}

func packFrom(row queries.ListPacksRow) Pack {
	return Pack{
		ID:          row.ID,
		Key:         row.PackKey,
		PeriodStart: row.PeriodStart.Time,
		PeriodEnd:   row.PeriodEnd.Time,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt,
		FinishedAt:  row.FinishedAt,
		SHA256:      row.Sha256,
	}
}
