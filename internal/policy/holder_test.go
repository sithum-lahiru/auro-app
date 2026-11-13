package policy_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

func build(t testing.TB, src policy.Source) *policy.Snapshot {
	t.Helper()
	s, err := policy.Build(src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The 24-hour limit (ADR-031), with the clock injected through Current's now.
func TestHolder(t *testing.T) {
	var h policy.Holder
	if got := h.Current(time.Now()); got != nil {
		t.Fatalf("before the first Swap, Current = %p, want nil", got)
	}

	first := build(t, northwind())
	h.Swap(first)
	for _, age := range []time.Duration{0, time.Hour, 24 * time.Hour} {
		if got := h.Current(first.BuiltAt().Add(age)); got != first {
			t.Errorf("%s after the build, Current = %p, want the snapshot %p", age, got, first)
		}
	}
	late := first.BuiltAt().Add(24*time.Hour + time.Nanosecond)
	if got := h.Current(late); got != nil {
		t.Errorf("over 24 hours after the build, Current = %p, want nil", got)
	}

	// Windows' clock can read the same for two builds in a row.
	second := build(t, northwind())
	for !second.BuiltAt().After(first.BuiltAt()) {
		time.Sleep(time.Millisecond)
		second = build(t, northwind())
	}
	h.Swap(second)
	if got := h.Current(late); got != second {
		t.Errorf("after a new snapshot is swapped in, Current = %p, want it, %p", got, second)
	}
}

// A swap under load: every answer matches the snapshot it read. Run it with
// -race, as the snapshots swap while Evaluate runs on many goroutines.
func TestHolderSwapUnderLoad(t *testing.T) {
	allowing := northwind()
	withRules(&allowing, invokeModels)
	denying := northwind()
	denying.ApplyID = uuid.MustParse("5eed0b00-0000-4000-8000-000000000002")
	a, b := build(t, allowing), build(t, denying)
	want := map[uuid.UUID]policy.Result{a.ApplyID(): policy.ResultAllow, b.ApplyID(): policy.ResultDeny}
	call := policy.Call{EntryPoint: policy.EntryPointGateway, Actor: intake, Action: "invoke", Resource: modelX, DataClasses: []policy.DataClass{"internal"}}

	var h policy.Holder
	h.Swap(a)
	done := make(chan struct{})
	swapped := make(chan int)
	go func() {
		n := 0
		for ; ; n++ {
			select {
			case <-done:
				swapped <- n
				return
			default:
				h.Swap([]*policy.Snapshot{a, b}[n%2])
			}
		}
	}()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 300 {
				s := h.Current(time.Now())
				d := s.Evaluate(call)
				if d.ApplyID != s.ApplyID() || d.Result != want[s.ApplyID()] {
					t.Errorf("read apply %s, answered %s from apply %s; want %s from it", s.ApplyID(), d.Result, d.ApplyID, want[s.ApplyID()])
					return
				}
			}
		})
	}
	wg.Wait()
	close(done)
	if n := <-swapped; n < 2 {
		t.Errorf("swapped %d times while Evaluate ran, want at least 2", n)
	}
}

func TestApproval(t *testing.T) {
	gate := "case-writes-need-approval"
	tests := []struct {
		name, expires string
		want          time.Duration
	}{
		{"a day", `"1d"`, 24 * time.Hour},
		{"hours and minutes", `"2h30m"`, 150 * time.Minute},
		{"the longest a time.Duration holds", `"9223372036854ms"`, 9223372036854 * time.Millisecond},
	}
	for _, tc := range tests {
		t.Run("a gate, "+tc.name, func(t *testing.T) {
			src := northwind()
			editRule(t, &src, gate, `"1d"`, tc.expires)
			approvers, expires, ok := build(t, src).Approval(gate)
			if approvers != "finance-leads" || expires != tc.want || !ok {
				t.Errorf("Approval = %q, %s, %t; want finance-leads, %s, true", approvers, expires, ok, tc.want)
			}
		})
	}

	s := build(t, northwind())
	for _, rule := range []string{"model-approval", "pii-to-approved-model", "no-such-rule"} {
		t.Run("not a gate: "+rule, func(t *testing.T) {
			if approvers, expires, ok := s.Approval(rule); approvers != "" || expires != 0 || ok {
				t.Errorf("Approval = %q, %s, %t; want \"\", 0s, false", approvers, expires, ok)
			}
		})
	}
}
