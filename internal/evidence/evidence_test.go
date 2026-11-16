package evidence_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/evidence"
)

// sample is a pack file's bytes, fictional and marked as a sample.
var sample = []byte("%PDF-1.4\n% Northwind Housing Agency. Sample, not generated.\n")

// insert adds one pack row as the database owner and returns its id.
func insert(t *testing.T, d *dbtest.DB, status string, storageKey *string, sum []byte, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Pool.Exec(t.Context(), `
		INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at)
		VALUES ($1, 'privacy-act-starter', '2026-11-01', '2026-11-30', $2, $3, $4, $5)`,
		id, status, storageKey, sum, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func key(s string) *string { return &s }

func TestFile(t *testing.T) {
	d := dbtest.New(t)
	pool := d.PoolAs(t, "auro_registry")
	base := t.TempDir()
	dir := filepath.Join(base, "evidence")
	packs, err := evidence.New(pool, dir)
	if err == nil {
		t.Fatal("New opened a directory that doesn't exist")
	}
	write(t, filepath.Join(dir, "northwind", "pack.pdf"), sample)
	if packs, err = evidence.New(pool, dir); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(sample)
	now := time.Now().UTC()

	t.Run("a ready pack whose file matches", func(t *testing.T) {
		id := insert(t, d, "ready", key("northwind/pack.pdf"), sum[:], now)
		pack, data, err := packs.File(t.Context(), id)
		if err != nil || !bytes.Equal(data, sample) || pack.ID != id || pack.Key != "privacy-act-starter" {
			t.Fatalf("File = %v %q, %v", pack, data, err)
		}
	})

	// Each case is a file File must not serve, and the error it answers.
	write(t, filepath.Join(base, "outside.pdf"), sample)
	if err := os.Symlink(filepath.Join(base, "outside.pdf"), filepath.Join(dir, "northwind", "link.pdf")); err != nil {
		t.Fatal(err)
	}
	altered := sha256.Sum256([]byte("%PDF-1.4\n% The file as it was hashed.\n"))
	for _, c := range []struct {
		name   string
		status string
		key    *string
		sum    []byte
		want   error // nil means an error other than the sentinels
	}{
		{"a pack that isn't ready", "queued", nil, nil, evidence.ErrNotReady},
		{"a ready pack with no storage key", "ready", nil, sum[:], evidence.ErrMissing},
		{"a ready pack with no file", "ready", key("northwind/never-written.pdf"), sum[:], evidence.ErrMissing},
		{"a file that doesn't match its hash", "ready", key("northwind/pack.pdf"), altered[:], evidence.ErrMismatch},
		{"a ready pack with no hash", "ready", key("northwind/pack.pdf"), nil, evidence.ErrMismatch},
		{"a key that climbs out", "ready", key("../outside.pdf"), sum[:], nil},
		{"an absolute key", "ready", key(filepath.Join(base, "outside.pdf")), sum[:], nil},
		{"a link that leads out", "ready", key("northwind/link.pdf"), sum[:], nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := insert(t, d, c.status, c.key, c.sum, now)
			_, data, err := packs.File(t.Context(), id)
			if data != nil {
				t.Errorf("File returned %d bytes", len(data))
			}
			switch {
			case c.want != nil && !errors.Is(err, c.want):
				t.Errorf("err = %v, want %v", err, c.want)
			case c.want == nil && (err == nil || errors.Is(err, evidence.ErrMissing) || errors.Is(err, evidence.ErrMismatch)):
				t.Errorf("err = %v, want os.Root's refusal", err)
			}
		})
	}

	t.Run("an unknown pack", func(t *testing.T) {
		if _, _, err := packs.File(t.Context(), uuid.Must(uuid.NewV7())); !errors.Is(err, evidence.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("no directory", func(t *testing.T) {
		noDir, err := evidence.New(pool, "")
		if err != nil {
			t.Fatal(err)
		}
		id := insert(t, d, "ready", key("northwind/pack.pdf"), sum[:], now)
		if _, _, err := noDir.File(t.Context(), id); !errors.Is(err, evidence.ErrMissing) {
			t.Errorf("err = %v, want ErrMissing", err)
		}
	})
}

func TestList(t *testing.T) {
	d := dbtest.New(t)
	packs, err := evidence.New(d.PoolAs(t, "auro_registry"), "")
	if err != nil {
		t.Fatal(err)
	}
	// Two packs share an instant, so the id breaks the tie.
	at := time.Date(2026, 11, 9, 9, 0, 0, 0, time.UTC)
	ids := []uuid.UUID{
		insert(t, d, "ready", nil, nil, at.Add(time.Hour)),
		insert(t, d, "queued", nil, nil, at),
		insert(t, d, "failed", nil, nil, at),
	}
	if ids[1].String() < ids[2].String() {
		ids[1], ids[2] = ids[2], ids[1]
	}

	first, next, err := packs.List(t.Context(), nil, 2)
	if err != nil || len(first) != 2 || first[0].ID != ids[0] || first[1].ID != ids[1] || next == nil {
		t.Fatalf("the first page is %v, next %v, %v", first, next, err)
	}
	second, last, err := packs.List(t.Context(), next, 2)
	if err != nil || len(second) != 1 || second[0].ID != ids[2] || last != nil {
		t.Fatalf("the second page is %v, next %v, %v", second, last, err)
	}
	if got := first[0].PeriodStart; !got.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("PeriodStart is %v, want 1 November", got)
	}
}
