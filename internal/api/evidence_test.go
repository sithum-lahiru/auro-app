package api

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/evidence"
)

// A download whose pack row can't be read, because the database is down or the
// caller went away, is not a problem with the pack's files: it goes to api.failed,
// and nothing logs evidence.file_failed.
func TestEvidenceDownloadRowFailureIsNotAFileFailure(t *testing.T) {
	for name, cancelled := range map[string]bool{
		"the database can't be reached": false,
		"the caller went away":          true,
	} {
		t.Run(name, func(t *testing.T) {
			// Nothing listens on port 1, so every query fails.
			pool, err := pgxpool.New(t.Context(), "postgres://auro@127.0.0.1:1/auro?connect_timeout=1")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			packs, err := evidence.New(pool, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			var buf bytes.Buffer
			info := &requestInfo{id: "req-1", log: slog.New(slog.NewJSONHandler(&buf, nil))}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), requestInfoKey{}, info))
			defer cancel()
			if cancelled {
				cancel()
			}

			resp, err := (&Server{Evidence: packs}).EvidencePacksDownload(ctx, generated.EvidencePacksDownloadRequestObject{Id: uuid.New()})
			if err == nil {
				t.Fatalf("got %#v, want the error returned for api.failed", resp)
			}
			if log := buf.String(); strings.Contains(log, "evidence.file_failed") {
				t.Errorf("logged a file failure: %s", log)
			}
		})
	}
}
