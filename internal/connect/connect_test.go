package connect_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The store runs as auro_registry, so its grants apply.
func newStore(t *testing.T) (*connect.Store, *dbtest.DB) {
	t.Helper()
	d := dbtest.New(t)
	return connect.New(d.PoolAs(t, "auro_registry"), connectID(t, d)), d
}

// connectID is Connect's principal, made as the registry makes it at start-up.
func connectID(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	id, err := registry.EnsureConnect(t.Context(), d.Pool)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func ptr[T any](v T) *T { return &v }

func mustOpen(t *testing.T, s *connect.Store, kind, account string) connect.Run {
	t.Helper()
	r, err := s.Open(t.Context(), "microsoft", kind, account)
	if err != nil {
		t.Fatalf("open a %s run for %s: %v", kind, account, err)
	}
	return r
}

func sourceCursor(t *testing.T, d *dbtest.DB, id uuid.UUID) *string {
	t.Helper()
	var c *string
	if err := d.Pool.QueryRow(t.Context(), `SELECT cursor FROM connect.source WHERE id = $1`, id).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRuns(t *testing.T) {
	s, d := newStore(t)
	ctx := t.Context()

	t.Run("a source's first run has no cursor, and a second waits its turn", func(t *testing.T) {
		r := mustOpen(t, s, connect.KindInteractionExport, "nw-first")
		if r.Status != "running" || r.Cursor != nil || r.Kind != connect.KindInteractionExport {
			t.Errorf("the run is %+v, want running, export and no cursor", r)
		}
		if _, err := s.Open(ctx, "microsoft", connect.KindInteractionExport, "nw-first"); !errors.Is(err, connect.ErrRunInProgress) {
			t.Errorf("a second open answered %v, want ErrRunInProgress", err)
		}
		// Another kind is another source.
		mustOpen(t, s, connect.KindAudit, "nw-first")
	})

	t.Run("a run open for over an hour is abandoned and can't be closed", func(t *testing.T) {
		old := mustOpen(t, s, connect.KindInteractionExport, "nw-abandoned")
		if _, err := d.Pool.Exec(ctx, `UPDATE connect.sync_run SET started_at = now() - interval '61 minutes' WHERE id = $1`, old.ID); err != nil {
			t.Fatal(err)
		}
		mustOpen(t, s, connect.KindInteractionExport, "nw-abandoned")
		var status, errText string
		if err := d.Pool.QueryRow(ctx, `SELECT status, error FROM connect.sync_run WHERE id = $1 AND finished_at IS NOT NULL`, old.ID).Scan(&status, &errText); err != nil {
			t.Fatal(err)
		}
		if status != "failed" || errText != "abandoned" {
			t.Errorf("the old run is %s with %q, want failed with abandoned", status, errText)
		}
		if _, err := s.Succeed(ctx, old.ID, nil, 0); !errors.Is(err, connect.ErrNotRunning) {
			t.Errorf("succeed on the abandoned run answered %v, want ErrNotRunning", err)
		}
	})

	t.Run("success moves the cursor, and failure and a success without one keep it", func(t *testing.T) {
		r := mustOpen(t, s, connect.KindAudit, "nw-cursor")
		closed, err := s.Succeed(ctx, r.ID, ptr("2026-11-06T08:05:00Z"), 3)
		if err != nil || closed.Status != "succeeded" || closed.FinishedAt == nil {
			t.Fatalf("succeed answered %+v, %v", closed, err)
		}
		next := mustOpen(t, s, connect.KindAudit, "nw-cursor")
		if next.Cursor == nil || *next.Cursor != "2026-11-06T08:05:00Z" {
			t.Errorf("the next run's cursor is %v, want the one the last run moved to", next.Cursor)
		}

		if _, err := s.Fail(ctx, next.ID, "microsoft_throttled", nil); err != nil {
			t.Fatal(err)
		}
		var code string
		if err := d.Pool.QueryRow(ctx, `SELECT error FROM connect.sync_run WHERE id = $1`, next.ID).Scan(&code); err != nil || code != "microsoft_throttled" {
			t.Errorf("the failed run's error is %q (%v), want microsoft_throttled", code, err)
		}
		third := mustOpen(t, s, connect.KindAudit, "nw-cursor")
		if _, err := s.Succeed(ctx, third.ID, nil, 0); err != nil {
			t.Fatal(err)
		}
		if c := sourceCursor(t, d, r.SourceID); c == nil || *c != "2026-11-06T08:05:00Z" {
			t.Errorf("the source's cursor is %v after a failure and a success without one, want it unchanged", c)
		}
	})

	t.Run("a finished or unknown run takes no writes", func(t *testing.T) {
		r := mustOpen(t, s, connect.KindLabels, "nw-finished")
		if _, err := s.Fail(ctx, r.ID, "microsoft_throttled", ptr[int32](0)); err != nil {
			t.Fatal(err)
		}
		labels := []connect.Label{{ExternalID: "nw-label-pi"}}
		for _, c := range []struct {
			id   uuid.UUID
			want error
		}{{r.ID, connect.ErrNotRunning}, {uuid.Must(uuid.NewV7()), connect.ErrNotFound}} {
			writes := map[string]error{
				"succeed":      second(s.Succeed(ctx, c.id, nil, 0)),
				"fail":         second(s.Fail(ctx, c.id, "microsoft_throttled", nil)),
				"labels":       third(s.PutLabels(ctx, c.id, labels)),
				"interactions": s.CheckInteractionsRun(ctx, c.id),
			}
			for name, err := range writes {
				if !errors.Is(err, c.want) {
					t.Errorf("%s answered %v, want %v", name, err, c.want)
				}
			}
		}
	})

	t.Run("each kind of write needs its kind of run", func(t *testing.T) {
		export := mustOpen(t, s, connect.KindInteractionExport, "nw-kinds")
		if _, _, err := s.PutLabels(ctx, export.ID, []connect.Label{{ExternalID: "nw-label-pi"}}); !errors.Is(err, connect.ErrWrongKind) {
			t.Errorf("labels on an export run answered %v, want ErrWrongKind", err)
		}
		if err := s.CheckInteractionsRun(ctx, export.ID); err != nil {
			t.Errorf("interactions on an export run answered %v, want nil", err)
		}
		labels := mustOpen(t, s, connect.KindLabels, "nw-kinds")
		if err := s.CheckInteractionsRun(ctx, labels.ID); !errors.Is(err, connect.ErrWrongKind) {
			t.Errorf("interactions on a labels run answered %v, want ErrWrongKind", err)
		}
	})
}

func second[T any](_ T, err error) error        { return err }
func third[A, B any](_ A, _ B, err error) error { return err }

type labelRow struct {
	name    *string
	parent  *string
	retired bool
}

func labelRows(t *testing.T, d *dbtest.DB, account string) map[string]labelRow {
	t.Helper()
	rows, err := d.Pool.Query(context.Background(), `
		SELECT c.external_id, c.name, p.external_id, c.retired_at IS NOT NULL
		FROM registry.label c LEFT JOIN registry.label p ON p.id = c.parent_id
		WHERE c.vendor = 'microsoft' AND c.account_ref = $1`, account)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]labelRow{}
	for rows.Next() {
		var id string
		var r labelRow
		if err := rows.Scan(&id, &r.name, &r.parent, &r.retired); err != nil {
			t.Fatal(err)
		}
		got[id] = r
	}
	return got
}

func TestPutLabels(t *testing.T) {
	s, d := newStore(t)
	ctx := t.Context()
	const account, other = "nw-labels", "nw-labels-other"
	putTo := func(t *testing.T, account string, labels ...connect.Label) (int64, int64) {
		t.Helper()
		r := mustOpen(t, s, connect.KindLabels, account)
		upserted, retired, err := s.PutLabels(ctx, r.ID, labels)
		if err != nil {
			t.Fatalf("put labels: %v", err)
		}
		if _, err := s.Succeed(ctx, r.ID, nil, int32(len(labels))); err != nil {
			t.Fatal(err)
		}
		return upserted, retired
	}
	put := func(t *testing.T, labels ...connect.Label) (int64, int64) {
		t.Helper()
		return putTo(t, account, labels...)
	}

	// Another account holds a label with an id the main account later drops, so
	// a replacement that reached past its own account would retire it.
	putTo(t, other, connect.Label{ExternalID: "nw-label-old"}, connect.Label{ExternalID: "nw-label-other"})

	upserted, retired := put(t,
		connect.Label{ExternalID: "nw-label-confidential", Name: ptr("Confidential")},
		connect.Label{ExternalID: "nw-label-pi", Name: ptr("Personal Information"), ParentExternalID: ptr("nw-label-confidential")},
		connect.Label{ExternalID: "nw-label-old", Name: ptr("Northwind Old Label")},
		connect.Label{ExternalID: "nw-label-pi", Name: ptr("Sent twice")},
	)
	if upserted != 3 || retired != 0 {
		t.Errorf("the first catalogue upserted %d and retired %d, want 3 and 0", upserted, retired)
	}
	got := labelRows(t, d, account)
	if pi := got["nw-label-pi"]; pi.parent == nil || *pi.parent != "nw-label-confidential" || *pi.name != "Personal Information" {
		t.Errorf("nw-label-pi is %+v, want named Personal Information under nw-label-confidential", pi)
	}

	upserted, retired = put(t,
		connect.Label{ExternalID: "nw-label-pi", Name: ptr("Personal Information")},
		connect.Label{ExternalID: "nw-label-confidential", Name: ptr("Confidential")},
	)
	if upserted != 2 || retired != 1 {
		t.Errorf("the second catalogue upserted %d and retired %d, want 2 and 1", upserted, retired)
	}
	got = labelRows(t, d, account)
	if !got["nw-label-old"].retired || got["nw-label-pi"].retired {
		t.Errorf("after the second catalogue the labels are %+v, want only nw-label-old retired", got)
	}
	if got["nw-label-pi"].parent != nil {
		t.Errorf("nw-label-pi still has parent %q, though the catalogue now gives it none", *got["nw-label-pi"].parent)
	}

	put(t, connect.Label{ExternalID: "nw-label-pi"}, connect.Label{ExternalID: "nw-label-old"}, connect.Label{ExternalID: "nw-label-confidential"})
	if got := labelRows(t, d, account); got["nw-label-old"].retired {
		t.Error("nw-label-old is still retired after it came back")
	}

	r := mustOpen(t, s, connect.KindLabels, account)
	if _, _, err := s.PutLabels(ctx, r.ID, nil); !errors.Is(err, connect.ErrEmptyCatalogue) {
		t.Errorf("an empty catalogue answered %v, want ErrEmptyCatalogue", err)
	}
	for id, l := range labelRows(t, d, account) {
		if l.retired {
			t.Errorf("%s is retired after an empty catalogue was refused", id)
		}
	}
	if got := labelRows(t, d, other); len(got) != 2 || got["nw-label-old"].retired || got["nw-label-other"].retired {
		t.Errorf("another account's labels are %+v, want both of its own and neither retired", got)
	}
}

// A database that doesn't answer is marked ErrUnavailable, so Connect tries
// again. One that refuses the statement for a lasting reason, here a role with no
// grant on connect's tables, isn't, because retrying won't fix it.
func TestDatabaseErrors(t *testing.T) {
	down, err := pgxpool.New(t.Context(), "postgres://auro_registry@127.0.0.1:1/auro?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(down.Close)
	unreachable := connect.New(down, uuid.Nil)
	if _, err := unreachable.Open(t.Context(), "microsoft", connect.KindAudit, "northwind-tenant"); !errors.Is(err, connect.ErrUnavailable) {
		t.Errorf("with the database down, Open answered %v, want ErrUnavailable", err)
	}
	if _, _, err := unreachable.PutLabels(t.Context(), uuid.Must(uuid.NewV7()), []connect.Label{{ExternalID: "nw-label-pi"}}); !errors.Is(err, connect.ErrUnavailable) {
		t.Errorf("with the database down, PutLabels answered %v, want ErrUnavailable", err)
	}

	d := dbtest.New(t)
	ungranted := connect.New(d.PoolAs(t, "auro_authorizer"), connectID(t, d))
	_, err = ungranted.Open(t.Context(), "microsoft", connect.KindAudit, "northwind-tenant")
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "42501" || errors.Is(err, connect.ErrUnavailable) {
		t.Errorf("without a grant, Open answered %v, want 42501 and not ErrUnavailable", err)
	}
	if err := ungranted.CheckInteractionsRun(t.Context(), uuid.Must(uuid.NewV7())); errors.Is(err, connect.ErrUnavailable) || err == nil {
		t.Errorf("without a grant, CheckInteractionsRun answered %v, want an error that isn't ErrUnavailable", err)
	}
}

// Retiring Connect's principal cuts it off on its next call, mid-run, with nothing
// written, a source row included.
func TestRetiredConnectIsRefused(t *testing.T) {
	s, d := newStore(t)
	ctx := t.Context()
	export := mustOpen(t, s, connect.KindInteractionExport, "nw-retiring")
	labels := mustOpen(t, s, connect.KindLabels, "nw-retiring")
	if _, err := d.Pool.Exec(ctx, `UPDATE registry.principal SET status = 'retired' WHERE key = 'connect'`); err != nil {
		t.Fatal(err)
	}
	fake := &policytest.Fake{}
	refused := map[string]error{}
	_, refused["open"] = s.Open(ctx, "microsoft", connect.KindAudit, "nw-retired-new")
	_, refused["succeed"] = s.Succeed(ctx, export.ID, ptr("nw-cursor"), 1)
	_, refused["fail"] = s.Fail(ctx, labels.ID, "microsoft_throttled", nil)
	_, _, refused["labels"] = s.PutLabels(ctx, labels.ID, []connect.Label{{ExternalID: "nw-label-pi"}})
	refused["check interactions"] = s.CheckInteractionsRun(ctx, export.ID)
	_, refused["interactions"] = s.Record(ctx, export.ID, []connect.Interaction{prompt("nw-msg-retired", "nw-oid-retired")}, fake)
	for op, err := range refused {
		if !errors.Is(err, connect.ErrRetired) || errors.Is(err, connect.ErrUnavailable) {
			t.Errorf("%s answered %v, want ErrRetired", op, err)
		}
	}
	for what, sql := range map[string]string{
		"sources for the new account": `SELECT count(*) FROM connect.source WHERE account_ref = 'nw-retired-new'`,
		"runs no longer running":      `SELECT count(*) FROM connect.sync_run WHERE status <> 'running'`,
		"labels":                      `SELECT count(*) FROM registry.label WHERE account_ref = 'nw-retiring'`,
		"interactions":                `SELECT count(*) FROM connect.interaction`,
	} {
		var n int
		if err := d.Pool.QueryRow(ctx, sql).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d %s, %v, want none", n, what, err)
		}
	}
	if n := len(fake.Requests()); n != 0 {
		t.Errorf("Decide was asked %d times, want none", n)
	}
}
