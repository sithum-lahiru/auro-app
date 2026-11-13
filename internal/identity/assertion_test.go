package identity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// statusFailure is an error that carries a status, with a body in its text, as a
// careless source's might.
type statusFailure struct{ status int }

func (e statusFailure) Error() string   { return fmt.Sprintf("answered %d: northwind-body", e.status) }
func (e statusFailure) HTTPStatus() int { return e.status }

func TestLogged(t *testing.T) {
	logged := func(t *testing.T, src AssertionSource) (string, []map[string]any, string, error) {
		t.Helper()
		var buf bytes.Buffer
		a, err := Logged("northwind_vm", src, slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))).Assertion(t.Context())
		var lines []map[string]any
		for line := range strings.Lines(buf.String()) {
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("a log line isn't JSON: %s", line)
			}
			lines = append(lines, entry)
		}
		return a, lines, buf.String(), err
	}

	t.Run("a success logs nothing", func(t *testing.T) {
		a, lines, _, err := logged(t, fixedSource{assertion: "northwind-assertion"})
		if a != "northwind-assertion" || err != nil {
			t.Errorf("got %q and %v, want the source's assertion", a, err)
		}
		if len(lines) != 0 {
			t.Errorf("a success logged %d lines", len(lines))
		}
	})

	for _, c := range []struct {
		name   string
		err    error
		status any
	}{
		{"a failure with a status", fmt.Errorf("wrapped: %w", statusFailure{status: 404}), float64(404)},
		{"a failure with no status", errors.New("no route: northwind-body"), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, lines, raw, err := logged(t, fixedSource{assertion: "northwind-assertion", err: c.err})
			if !errors.Is(err, c.err) || a != "" {
				t.Errorf("got %q and %v, want no assertion and the source's error", a, err)
			}
			if len(lines) != 1 {
				t.Fatalf("logged %d lines, want 1:\n%s", len(lines), raw)
			}
			line := lines[0]
			if line["msg"] != "identity.assertion_failed" || line["level"] != "WARN" || line["source"] != "northwind_vm" {
				t.Errorf("logged %v, want identity.assertion_failed at WARN from northwind_vm", line)
			}
			if got, ok := line["status"]; c.status == nil && ok || c.status != nil && got != c.status {
				t.Errorf("logged status %v, want %v", got, c.status)
			}
			if strings.Contains(raw, "northwind-body") || strings.Contains(raw, "northwind-assertion") {
				t.Errorf("the log quotes the error or the assertion:\n%s", raw)
			}
		})
	}
}
