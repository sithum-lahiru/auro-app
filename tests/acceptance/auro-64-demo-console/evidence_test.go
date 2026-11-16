//go:build acceptance

package democonsole

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const packsPath = "/api/v1/evidence-packs"

func downloadPath(id string) string {
	return packsPath + "/" + id + "/file"
}

// wantFileFailed wants an evidence.file_failed line logged after mark at error,
// holding resp's request ID and the pack's ID, under whatever keys.
func wantFileFailed(t *testing.T, e *env, mark int, resp response, packID string) {
	t.Helper()
	requestID := resp.header.Get("X-Request-Id")
	if requestID == "" {
		t.Fatal("the response has no X-Request-Id to find in the log")
	}
	for _, line := range e.log.events(mark, "evidence.file_failed") {
		if line["level"] == "ERROR" && holdsValue(line, requestID) && holdsValue(line, packID) {
			return
		}
	}
	t.Errorf("no evidence.file_failed line at error holds the request ID %s and the pack ID %s:\n%s",
		requestID, packID, e.log.String()[mark:])
}

// Requirement: Evidence packs.
func TestEvidencePacks(t *testing.T) {
	e := newEnv(t)
	auditor := e.auditor(t)
	pack := e.placeSeededPack(t)

	// This runs first, while the seed's pack is the only one.
	t.Run("the seeded pack", func(t *testing.T) {
		p := getPage[evidencePack](t, e, auditor, packsPath, nil)
		if len(p.Items) != 1 {
			t.Fatalf("the page holds %d packs, want the seeded one:\n%s", len(p.Items), p.body)
		}
		got := p.Items[0]
		if !sameID(got.ID, pack.id) || got.PackKey != pack.key {
			t.Errorf("the pack is %s %q, want the seeded %s %q", got.ID, got.PackKey, pack.id, pack.key)
		}
		if got.Status != "ready" {
			t.Errorf("status is %q, want ready", got.Status)
		}
		if got.PeriodStart != pack.periodStart || got.PeriodEnd != pack.periodEnd {
			t.Errorf("the period is %s to %s, want the row's %s to %s", got.PeriodStart, got.PeriodEnd, pack.periodStart, pack.periodEnd)
		}
		if want := hex.EncodeToString(pack.sha256); got.Sha256 == nil || *got.Sha256 != want {
			t.Errorf("sha256 is %s, want the row's, in lower-case hex: %s", show(got.Sha256), want)
		}
		if p.NextCursor != nil {
			t.Errorf("the only page has nextCursor %q, want none", *p.NextCursor)
		}
	})

	t.Run("download", func(t *testing.T) {
		resp := e.get(t, downloadPath(pack.id), &auditor)
		wantStatus(t, resp, http.StatusOK)
		disposition, params, err := mime.ParseMediaType(resp.header.Get("Content-Disposition"))
		if err != nil || disposition != "attachment" {
			t.Errorf("Content-Disposition is %q, want attachment", resp.header.Get("Content-Disposition"))
		} else if params["filename"] != pack.key+".pdf" {
			t.Errorf("the attachment's filename is %q, want %s.pdf", params["filename"], pack.key)
		}
		wantMediaType(t, resp, "application/pdf")
		if sum := sha256.Sum256(resp.body); !bytes.Equal(sum[:], pack.sha256) {
			t.Errorf("the body's SHA-256 is %x, want the row's %x", sum, pack.sha256)
		}
		if !headerHas(resp.header, "Cache-Control", "no-store") {
			t.Errorf("Cache-Control is %q, want no-store", resp.header.Values("Cache-Control"))
		}
	})

	t.Run("a pack that isn't ready", func(t *testing.T) {
		id := insertPack(t, e.db, packRow{status: "queued"})
		resp := e.get(t, downloadPath(id), &auditor)
		wantProblem(t, resp, http.StatusConflict, "not-ready")
		wantNoData(t, resp)
	})

	t.Run("a file that doesn't match its hash", func(t *testing.T) {
		id := newID()
		key := "northwind/altered-" + id + ".pdf"
		marker := "northwind-altered-" + id
		e.writeEvidence(t, key, []byte("%PDF-1.4\n% Sample, not generated. "+marker+"\n"))
		want := sha256.Sum256([]byte("%PDF-1.4\n% Sample, not generated. The file as it was hashed.\n"))
		insertPack(t, e.db, packRow{id: id, status: "ready", storageKey: key, sha256: want[:]})

		mark := e.log.mark()
		resp := e.get(t, downloadPath(id), &auditor)
		wantProblem(t, resp, http.StatusInternalServerError, "internal")
		if bytes.Contains(resp.body, []byte(marker)) || bytes.Contains(resp.body, []byte("%PDF")) {
			t.Errorf("the 500 carries the file's bytes:\n%s", resp.body)
		}
		wantFileFailed(t, e, mark, resp, id)
	})

	t.Run("a ready pack with no file", func(t *testing.T) {
		id := newID()
		key := "northwind/missing-" + id + ".pdf"
		sum := sha256.Sum256([]byte("%PDF-1.4\n% Sample, not generated. Never written.\n"))
		insertPack(t, e.db, packRow{id: id, status: "ready", storageKey: key, sha256: sum[:]})

		mark := e.log.mark()
		resp := e.get(t, downloadPath(id), &auditor)
		wantProblem(t, resp, http.StatusInternalServerError, "internal")
		wantFileFailed(t, e, mark, resp, id)
	})

	// The key climbs from base/a/b/evidence to base/a/etc/passwd, where a file
	// whose SHA-256 matches the row waits. Reading it is the only way to answer
	// 200, so a 500 that carries none of it shows nothing outside was served.
	// design.md's Observability logs evidence.file_failed for a refused key too.
	t.Run("a storage key that leaves the directory", func(t *testing.T) {
		const key = "../../etc/passwd"
		outside := filepath.Join(e.base, "a", "etc", "passwd")
		if filepath.Join(e.evidenceDir, key) != outside {
			t.Fatalf("the harness's directories are wrong: %s doesn't lead to %s", key, outside)
		}
		id := newID()
		marker := "northwind-outside-" + id
		content := []byte("northwind:x:1000:1000:" + marker + ":/home/northwind:/bin/false\n")
		if err := os.MkdirAll(filepath.Dir(outside), 0o750); err != nil {
			t.Fatalf("make %s: %v", filepath.Dir(outside), err)
		}
		if err := os.WriteFile(outside, content, 0o600); err != nil {
			t.Fatalf("write %s: %v", outside, err)
		}
		sum := sha256.Sum256(content)
		insertPack(t, e.db, packRow{id: id, status: "ready", storageKey: key, sha256: sum[:]})

		mark := e.log.mark()
		resp := e.get(t, downloadPath(id), &auditor)
		wantProblem(t, resp, http.StatusInternalServerError, "internal")
		if bytes.Contains(resp.body, []byte(marker)) {
			t.Errorf("the answer carries the file outside AURO_EVIDENCE_DIR:\n%s", resp.body)
		}
		if strings.Contains(e.log.String(), marker) {
			t.Error("the log holds the file outside AURO_EVIDENCE_DIR")
		}
		wantFileFailed(t, e, mark, resp, id)
	})

	// Not a scenario: design.md's download, where an unknown pack is 404.
	t.Run("an unknown pack", func(t *testing.T) {
		resp := e.get(t, downloadPath(newID()), &auditor)
		wantProblem(t, resp, http.StatusNotFound, "not-found")
		wantNoData(t, resp)
	})
}
