package authorizer_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// slow is the fake's rules, with time passing while they evaluate.
type slow struct {
	*fake
	tick func()
}

func (s slow) Current(time.Time) (authorizer.Ruleset, bool) { return s, true }

func (s slow) Evaluate(r policy.Request, approved bool) authorizer.Evaluation {
	s.tick()
	return s.fake.Evaluate(r, approved)
}

func TestSummary(t *testing.T) {
	var out bytes.Buffer
	var took time.Duration
	start := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	now := start
	f := &fake{ev: allowed()}
	// Each decision takes took: the clock moves while the rules evaluate, so
	// it holds however many times Decide reads it.
	rules := slow{fake: f, tick: func() { now = start.Add(took) }}
	s := authorizer.New(authorizer.Config{
		Rules: rules, Log: f, Deferred: f, Logger: slog.New(slog.NewJSONHandler(&out, nil)),
		Now: func() time.Time { return now },
	})
	decide := func(n int, each func(i int) time.Duration) {
		t.Helper()
		for i := range n {
			took, now = each(i), start
			if _, err := s.Decide(t.Context(), hook()); err != nil {
				t.Fatal(err)
			}
		}
	}
	// summary runs Summary and returns each entry point's line, less the decided lines.
	summary := func(all bool) map[string]map[string]any {
		t.Helper()
		out.Reset()
		s.Summary(all)
		lines := map[string]map[string]any{}
		for line := range strings.Lines(out.String()) {
			var l map[string]any
			if err := json.Unmarshal([]byte(line), &l); err != nil || l["msg"] != "authorizer.latency" {
				t.Fatalf("Summary logged %q, %v", line, err)
			}
			lines[l["entry_point"].(string)] = l
		}
		return lines
	}
	want := func(l map[string]any, count, p50, p95, highest float64) {
		t.Helper()
		if l["count"] != count || l["p50_ms"] != p50 || l["p95_ms"] != p95 || l["max_ms"] != highest || l["level"] != "INFO" {
			t.Errorf("the summary is %v, want count %v, then %v, %v and %v", l, count, p50, p95, highest)
		}
	}

	decide(100, func(i int) time.Duration { return time.Duration(i+1) * time.Millisecond })
	lines := summary(false)
	if len(lines) != 1 {
		t.Errorf("%d entry points were summarised, want only the hook, which decided", len(lines))
	}
	want(lines["hook"], 100, 50, 95, 100)

	if lines := summary(false); len(lines) != 0 {
		t.Errorf("a quiet minute logged %v, want nothing", lines)
	}
	lines = summary(true)
	want(lines["hook"], 100, 50, 95, 100)
	want(lines["gateway"], 0, 0, 0, 0)
	want(lines["connect"], 0, 0, 0, 0)

	// The count is since start, and the percentiles are of the last 4,096, so
	// the slower first hundred have all left the window.
	decide(4096, func(int) time.Duration { return 500 * time.Microsecond })
	want(summary(false)["hook"], 4196, 0.5, 0.5, 0.5)
}
