//go:build acceptance

package copilotactivity

import (
	"net/http"
	"testing"
)

// Requirement: The label catalogue is replaced per account.
func TestTheLabelCatalogueIsReplacedPerAccount(t *testing.T) {
	e := newEnv(t, nil)
	s := e.serve(t)
	pi := label{ExternalID: labelPI, Name: "Personal Information"}
	general := label{ExternalID: labelGeneral, Name: "General"}

	t.Run("new and known labels", func(t *testing.T) {
		const account = "northwind-tenant-labels"
		wantStatus(t, s.labelsRun(t, account, []label{general}), http.StatusOK)

		resp := s.labelsRun(t, account, []label{pi, general})
		wantStatus(t, resp, http.StatusOK)
		if got := decode[labelResult](t, resp); got.Upserted != 2 {
			t.Errorf("upserted is %d, want 2", got.Upserted)
		}
		for _, id := range []string{labelPI, labelGeneral} {
			if n := e.labelCount(t, account, id); n != 1 {
				t.Errorf("registry.label holds %d rows for %s under microsoft and %s, want 1", n, id, account)
			}
		}
	})

	t.Run("a label that went away", func(t *testing.T) {
		const account = "northwind-tenant-went-away"
		old := label{ExternalID: "nw-label-old", Name: "Northwind Old Label"}
		wantStatus(t, s.labelsRun(t, account, []label{pi, old}), http.StatusOK)
		if e.labelRetired(t, account, old.ExternalID) {
			t.Fatal("arranging: nw-label-old is retired before the run that leaves it out")
		}

		resp := s.labelsRun(t, account, []label{pi})
		wantStatus(t, resp, http.StatusOK)
		if got := decode[labelResult](t, resp); got.Retired != 1 {
			t.Errorf("retired is %d, want 1", got.Retired)
		}
		if !e.labelRetired(t, account, old.ExternalID) {
			t.Error("nw-label-old has no retired_at")
		}
	})

	t.Run("an empty catalogue", func(t *testing.T) {
		const account = "northwind-tenant-empty"
		wantStatus(t, s.labelsRun(t, account, []label{pi}), http.StatusOK)

		resp := s.labelsRun(t, account, []label{})
		wantProblem(t, resp, http.StatusBadRequest, "invalid-request")
		if e.labelRetired(t, account, labelPI) {
			t.Error("nw-label-pi has retired_at set after an empty catalogue was refused")
		}
	})

	t.Run("labels on the wrong kind of run", func(t *testing.T) {
		r := s.open(t, kindExport, "northwind-tenant-wrong-kind")
		resp := s.putLabels(t, r.ID, []label{pi})
		s.finish(t, r.ID, resp.status, 0)
		wantProblem(t, resp, http.StatusConflict, "wrong-kind")
	})
}
