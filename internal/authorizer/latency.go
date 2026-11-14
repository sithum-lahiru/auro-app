package authorizer

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// kept is how many of an entry point's decisions the summary looks back over.
const kept = 4096

// window is one entry point's time from receipt to answer: how many it has
// decided since start, and the last kept of them.
type window struct {
	count  int
	logged int // count when the last summary ran
	last   []time.Duration
}

// observe notes one decision's time from receipt to answer (decision 11).
func (s *Service) observe(e policy.EntryPoint, took time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.latency[e]
	if w == nil {
		w = &window{}
		s.latency[e] = w
	}
	if len(w.last) < kept {
		w.last = append(w.last, took)
	} else {
		w.last[w.count%kept] = took
	}
	w.count++
}

// Summary logs authorizer.latency, one line per entry point: its count since
// start, and the p50, p95 and maximum of its last 4,096 decisions. With all
// false it skips an entry point that has decided nothing since the last
// summary. cmd/authorizer calls it every minute with all false, and at
// shutdown with all true.
func (s *Service) Summary(all bool) {
	for _, e := range []policy.EntryPoint{policy.EntryPointGateway, policy.EntryPointHook, policy.EntryPointConnect} {
		s.mu.Lock()
		w := s.latency[e]
		if w == nil {
			w = &window{}
			s.latency[e] = w
		}
		count, quiet, sorted := w.count, w.count == w.logged, slices.Sorted(slices.Values(w.last))
		w.logged = w.count
		s.mu.Unlock()
		if quiet && !all {
			continue
		}
		s.c.Logger.LogAttrs(context.Background(), slog.LevelInfo, "authorizer.latency",
			slog.String("entry_point", string(e)), slog.Int("count", count),
			slog.Float64("p50_ms", percentile(sorted, 50)), slog.Float64("p95_ms", percentile(sorted, 95)),
			slog.Float64("max_ms", percentile(sorted, 100)))
	}
}

// percentile is the p-th percentile of sorted by nearest rank, in milliseconds,
// and 0 when there is nothing to rank.
func percentile(sorted []time.Duration, p int) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil(float64(p) * float64(len(sorted)) / 100))
	return float64(sorted[max(rank, 1)-1]) / float64(time.Millisecond)
}
