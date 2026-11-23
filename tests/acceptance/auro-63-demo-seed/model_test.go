//go:build acceptance

package demoseed

import (
	"slices"
	"testing"
)

// Requirement: Model Y is in Canada East.
func TestModelYIsInCanadaEast(t *testing.T) {
	s := seedToday(t)

	t.Run("Model Y's region", func(t *testing.T) {
		got := allStrings(t, s.db, `
			SELECT coalesce(m.region, '<null>')
			FROM registry.model m
			JOIN registry.resource r ON r.id = m.resource_id
			WHERE r.key = 'model-y'`)
		if !slices.Equal(got, []string{"canadaeast"}) {
			t.Errorf("registry.model for model-y has the regions %q, want one row, canadaeast", got)
		}
	})
}
