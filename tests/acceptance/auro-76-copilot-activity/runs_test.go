//go:build acceptance

package copilotactivity

import (
	"net/http"
	"slices"
	"sync"
	"testing"
)

// Requirement: Runs open and close one at a time per source.
func TestRunsOpenAndCloseOneAtATimePerSource(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)

	t.Run("the first run of a source", func(t *testing.T) {
		if n := e.sourceCount(t, kindExport, tenant); n != 0 {
			t.Fatalf("connect.source already holds %d rows for this source, so this proves nothing", n)
		}
		resp := s.tryOpen(t, kindExport, tenant)
		wantStatus(t, resp, http.StatusCreated)
		got := decode[run](t, resp)
		if got.Status != "running" {
			t.Errorf("the run's status is %q, want running", got.Status)
		}
		if got.Cursor != nil {
			t.Errorf("the run has cursor %q, want none on a source's first run", *got.Cursor)
		}
		if got.ID == "" || got.SourceID == "" {
			t.Errorf("the run has id %q and sourceId %q, want both", got.ID, got.SourceID)
		}
		if got.Kind != kindExport {
			t.Errorf("the run's kind is %q, want %s", got.Kind, kindExport)
		}
		if n := e.sourceCount(t, kindExport, tenant); n != 1 {
			t.Errorf("connect.source holds %d rows for microsoft, %s and %s, want 1", n, kindExport, tenant)
		}
	})

	t.Run("a second run while one is running", func(t *testing.T) {
		const account = "northwind-tenant-second"
		s.open(t, kindExport, account)
		wantProblem(t, s.tryOpen(t, kindExport, account), http.StatusConflict, "run-in-progress")
		if got := e.runStatuses(t, kindExport, account); len(got) != 1 {
			t.Errorf("connect.sync_run holds %d rows for the source, want 1", len(got))
		}
	})

	t.Run("two runs opened at once", func(t *testing.T) {
		const account = "northwind-tenant-race"
		const n = 10
		start := make(chan struct{})
		answers := make([]response, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				<-start
				answers[i], errs[i] = s.r.send(t.Context(), http.MethodPost, runsPath, bearer(e.token), runCreate(kindExport, account))
			})
		}
		close(start)
		wg.Wait()

		created, inProgress := 0, 0
		for i := range n {
			switch {
			case errs[i] != nil:
				t.Errorf("call %d: %v", i, errs[i])
			case answers[i].status == http.StatusCreated:
				created++
			case answers[i].status == http.StatusConflict && problemType(answers[i]) == "run-in-progress":
				inProgress++
			default:
				t.Errorf("call %d answered %d:\n%s", i, answers[i].status, answers[i].body)
			}
		}
		if created != 1 || inProgress != n-1 {
			t.Errorf("%d calls answered 201 and %d answered 409 run-in-progress, want 1 and %d", created, inProgress, n-1)
		}
		if got := e.runStatuses(t, kindExport, account); !slices.Equal(got, []string{"running"}) {
			t.Errorf("the source's runs are %q, want one running", got)
		}
	})

	t.Run("an abandoned run", func(t *testing.T) {
		const account = "northwind-tenant-abandoned"
		old := s.open(t, kindExport, account)
		// More than 1 hour, with room for the container's clock.
		mustExec(t, e.db, `UPDATE connect.sync_run SET started_at = now() - interval '65 minutes' WHERE id = $1`, old.ID)

		wantStatus(t, s.tryOpen(t, kindExport, account), http.StatusCreated)
		got := e.syncRun(t, old.ID)
		if got.status != "failed" || got.errText != "abandoned" || !got.finished {
			t.Errorf("the old run is %q with error %q and finished_at set %t, want failed, abandoned and true",
				got.status, got.errText, got.finished)
		}
		wantProblem(t, s.succeed(t, old.ID, "", 0), http.StatusConflict, "run-not-running")
	})

	t.Run("success moves the cursor", func(t *testing.T) {
		const account = "northwind-tenant-cursor"
		const cursor = "2026-11-06T08:05:00Z"
		r := s.open(t, kindExport, account)
		resp := s.succeed(t, r.ID, cursor, 3)
		wantStatus(t, resp, http.StatusOK)
		closed := decode[run](t, resp)
		if closed.Status != "succeeded" {
			t.Errorf("the run's status is %q, want succeeded", closed.Status)
		}
		if closed.FinishedAt == nil || *closed.FinishedAt == "" {
			t.Error("the run has no finishedAt")
		}
		if got := e.syncRun(t, r.ID); got.status != "succeeded" || !got.finished {
			t.Errorf("connect.sync_run is %q with finished_at set %t, want succeeded and true", got.status, got.finished)
		}
		if got := e.sourceCursor(t, kindExport, account); got != cursor {
			t.Errorf("the source's cursor is %q, want %q", got, cursor)
		}
		next := s.open(t, kindExport, account)
		if next.Cursor == nil || *next.Cursor != cursor {
			t.Errorf("the next run's cursor is %v, want %q", next.Cursor, cursor)
		}
	})

	t.Run("failure keeps the cursor", func(t *testing.T) {
		const account = "northwind-tenant-throttled"
		const cursor = "2026-11-06T08:00:00Z"
		first := s.open(t, kindExport, account)
		wantStatus(t, s.succeed(t, first.ID, cursor, 1), http.StatusOK)
		if got := e.sourceCursor(t, kindExport, account); got != cursor {
			t.Fatalf("arranging the cursor: it is %q, want %q", got, cursor)
		}

		r := s.open(t, kindExport, account)
		resp := s.fail(t, r.ID, "microsoft_throttled")
		wantStatus(t, resp, http.StatusOK)
		if got := decode[run](t, resp).Status; got != "failed" {
			t.Errorf("the run's status is %q, want failed", got)
		}
		if got := e.syncRun(t, r.ID); got.status != "failed" || got.errText != "microsoft_throttled" {
			t.Errorf("connect.sync_run is %q with error %q, want failed and microsoft_throttled", got.status, got.errText)
		}
		if got := e.sourceCursor(t, kindExport, account); got != cursor {
			t.Errorf("the source's cursor is %q, want it still %q", got, cursor)
		}
	})

	t.Run("writing to a finished run", func(t *testing.T) {
		const account = "northwind-tenant-finished"
		succeeded := s.open(t, kindExport, account)
		wantStatus(t, s.succeed(t, succeeded.ID, "", 0), http.StatusOK)
		failed := s.open(t, kindExport, account)
		wantStatus(t, s.fail(t, failed.ID, "microsoft_throttled"), http.StatusOK)

		body := batchOf(prompt("nw-thread-finished", "nw-msg-finished", newPerson("finished"), at(0), atCheck("a1b2", labelPI)))
		for _, finished := range []struct{ name, id string }{
			{"succeeded", succeeded.ID},
			{"failed", failed.ID},
		} {
			t.Run("interactions on a "+finished.name+" run", func(t *testing.T) {
				wantProblem(t, s.putInteractions(t, finished.id, body), http.StatusConflict, "run-not-running")
			})
			t.Run("succeed on a "+finished.name+" run", func(t *testing.T) {
				wantProblem(t, s.succeed(t, finished.id, "", 0), http.StatusConflict, "run-not-running")
			})
		}
	})

	t.Run("an unknown run", func(t *testing.T) {
		id := newUUID()
		body := batchOf(prompt("nw-thread-unknown", "nw-msg-unknown", newPerson("unknown-run"), at(0), atCheck("a1b2", labelPI)))
		for _, c := range []struct {
			name string
			resp response
		}{
			{"labels", s.putLabels(t, id, []label{{ExternalID: labelPI, Name: "Personal Information"}})},
			{"interactions", s.putInteractions(t, id, body)},
			{"succeed", s.succeed(t, id, "", 0)},
			{"fail", s.fail(t, id, "microsoft_throttled")},
		} {
			t.Run(c.name, func(t *testing.T) {
				wantProblem(t, c.resp, http.StatusNotFound, "not-found")
			})
		}
	})
}
