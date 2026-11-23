//go:build acceptance

package demoseed

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Requirement: The seed holds a week of history on any date.
func TestTheSeedHoldsAWeekOfHistoryOnAnyDate(t *testing.T) {
	today := seedToday(t)
	demo := seedAt(t, demoDay)
	june := seedAt(t, juneDay)
	all := []seeded{today, demo, june}

	t.Run("a reset on the demo's day", func(t *testing.T) {
		wantOnItsClock(t, demo)
		oldest, _ := oldestAndNewest(t, demo)
		if limit := time.Date(2026, 11, 25, 0, 30, 0, 0, time.UTC); oldest.After(limit) {
			t.Errorf("the oldest seeded decision is at %s, want at or before %s", show(oldest), show(limit))
		}
		wantDefaultEmpty(t, demo)
	})

	t.Run("a reset in a month the migration didn't create", func(t *testing.T) {
		wantOnItsClock(t, june)
		got := partitions(t, june.db)
		may := time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)
		for _, month := range []struct {
			partition string
			from, to  time.Time
		}{
			{"decision_2027_05", may, may.AddDate(0, 1, 0)},
			{"decision_2027_06", may.AddDate(0, 1, 0), may.AddDate(0, 2, 0)},
		} {
			name := month.from.Format("January 2006")
			if !slices.Contains(got, month.partition) {
				t.Errorf("decisions.%s isn't a partition of decisions.decision; the partitions are %q", month.partition, got)
				continue
			}
			dated := countRows(t, june.db, `
				SELECT count(*) FROM decisions.decision WHERE "at" >= $1 AND "at" < $2`, month.from, month.to)
			if dated == 0 {
				t.Errorf("no seeded decision is dated in %s", name)
				continue
			}
			held := countRows(t, june.db, `
				SELECT count(*) FROM decisions.`+month.partition+` WHERE "at" >= $1 AND "at" < $2`, month.from, month.to)
			if held != dated {
				t.Errorf("decisions.%s holds %d of the %d seeded decisions dated in %s, want all of them",
					month.partition, held, dated, name)
			}
		}
		wantDefaultEmpty(t, june)
	})

	t.Run("the order follows time", func(t *testing.T) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				oldestAndNewest(t, s) // fails on an empty log
				backwards := allStrings(t, s.db, `
					SELECT format('seq %s at %s comes after seq %s at %s', seq, "at", prev_seq, prev_at)
					FROM (
					  SELECT seq, "at", lag(seq) OVER w AS prev_seq, lag("at") OVER w AS prev_at
					  FROM decisions.decision
					  WINDOW w AS (ORDER BY seq)
					) s
					WHERE "at" < prev_at
					ORDER BY seq
					LIMIT 5`)
				if len(backwards) > 0 {
					t.Errorf("read in seq order, at goes back in time:\n%s", strings.Join(backwards, "\n"))
				}
			})
		}
	})

	t.Run("one pending decision and one pack", func(t *testing.T) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				if n := countRows(t, s.db, `SELECT count(*) FROM approvals.approval WHERE status = 'pending'`); n != 1 {
					t.Errorf("%d rows of approvals.approval are pending, want exactly one", n)
				}

				links := allStrings(t, s.db, `
					SELECT d.id::text || ' ' || coalesce(a.status, 'no-approval')
					FROM decisions.decision d
					LEFT JOIN approvals.approval a ON a.id = d.approval_id
					WHERE d.result = 'pending'
					ORDER BY d.seq`)
				toPending := 0
				for _, link := range links {
					id, status, _ := strings.Cut(link, " ")
					switch status {
					case "pending":
						toPending++
					case "approved", "denied":
					default:
						t.Errorf("the pending decision %s links to %s, want an approval that is approved or denied", id, status)
					}
				}
				if toPending != 1 {
					t.Errorf("%d pending decisions link to a pending approval, want exactly one, and every other one decided", toPending)
				}

				packs := allStrings(t, s.db, `
					SELECT period_start::text || ' ' || period_end::text FROM evidence.pack WHERE status = 'ready'`)
				if len(packs) != 1 {
					t.Errorf("%d rows of evidence.pack are ready, want exactly one", len(packs))
					return
				}
				start, end, _ := strings.Cut(packs[0], " ")
				oldest, _ := oldestAndNewest(t, s)
				if d := day(oldest); d < start || d > end {
					t.Errorf("the ready pack's period is %s to %s, want it to cover %s, the oldest seeded decision's day",
						start, end, d)
				}
			})
		}
	})

	t.Run("a partition the seed adds behaves like the others", func(t *testing.T) {
		wantOnItsClock(t, june)
		d := june.db
		const added = "decision_2027_05"
		if !slices.Contains(partitions(t, d), added) {
			t.Fatalf("decisions.%s isn't a partition of decisions.decision", added)
		}

		ids := allStrings(t, d, `SELECT id::text FROM decisions.`+added+` ORDER BY seq LIMIT 1`)
		if len(ids) == 0 {
			t.Fatalf("decisions.%s holds no seeded row to update", added)
		}
		before := rowJSON(t, d, ids[0])
		err := statement(t, d, roleMigrate, `UPDATE decisions.`+added+` SET reason = 'rewritten' WHERE id = $1`, ids[0])
		wantCode(t, err, codeRestrictViolation)
		if after := rowJSON(t, d, ids[0]); after != before {
			t.Errorf("the seeded decision %s changed:\nbefore %s\n after %s", ids[0], before, after)
		}

		// ensure_partitions adds a month in a transaction that rolls back, and
		// both shapes are read inside it.
		ctx := t.Context()
		var fromSeed, fromFunction shape
		var made string
		err = d.AsRole(t, roleRegistry, func(tx pgx.Tx) error {
			states, err := selectStrings(ctx, tx, `
				SELECT "month"::text || ' ' || state FROM decisions.ensure_partitions(24) ORDER BY 1`)
			if err != nil {
				return fmt.Errorf("decisions.ensure_partitions(24): %w", err)
			}
			for _, line := range states {
				month, state, _ := strings.Cut(line, " ")
				if state == "created" && len(month) >= 7 {
					made = "decision_" + strings.ReplaceAll(month[:7], "-", "_")
					break
				}
			}
			if made == "" {
				return fmt.Errorf("decisions.ensure_partitions(24) created no month, so there's nothing to compare with: %q", states)
			}
			if fromSeed, err = shapeOf(ctx, tx, added); err != nil {
				return err
			}
			fromFunction, err = shapeOf(ctx, tx, made)
			return err
		})
		if err != nil {
			t.Fatalf("as %s: %v", roleRegistry, err)
		}
		for _, part := range []struct {
			what               string
			bySeed, byFunction []string
		}{
			{"columns", fromSeed.columns, fromFunction.columns},
			{"indexes", fromSeed.indexes, fromFunction.indexes},
			{"constraints", fromSeed.constraints, fromFunction.constraints},
		} {
			if !slices.Equal(part.bySeed, part.byFunction) {
				t.Errorf("the %s of decisions.%s differ from those of decisions.%s, which ensure_partitions added:\n seed:     %q\n function: %q",
					part.what, added, made, part.bySeed, part.byFunction)
			}
		}
	})

	t.Run("the week has each entry point", func(t *testing.T) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				dayBefore := s.clock.Add(-24 * time.Hour)
				got := allStrings(t, s.db, `
					SELECT DISTINCT entry_point::text FROM decisions.decision WHERE "at" < $1 ORDER BY 1`, dayBefore)
				for _, want := range []string{"connect", "gateway", "hook"} {
					if !slices.Contains(got, want) {
						t.Errorf("no seeded decision before %s has entry_point %s; those older than a day have %q",
							show(dayBefore), want, got)
					}
				}
			})
		}
	})

	t.Run("no content in the log", func(t *testing.T) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				rows := allStrings(t, s.db, `
					SELECT id::text || ' refs ' || refs::text FROM decisions.decision
					UNION ALL
					SELECT id::text || ' findings ' || findings::text FROM decisions.decision`)
				if len(rows) == 0 {
					t.Fatal("the seed wrote no decisions")
				}
				for _, row := range rows {
					id, rest, _ := strings.Cut(row, " ")
					column, doc, _ := strings.Cut(rest, " ")
					var v any
					if err := json.Unmarshal([]byte(doc), &v); err != nil {
						t.Fatalf("decision %s's %s is not JSON: %v\n%s", id, column, err, doc)
					}
					if found := contentKeys(v, column); len(found) > 0 {
						t.Errorf("decision %s holds the content keys %q, want none of %q", id, found, contentWords)
					}
				}
			})
		}
	})

	t.Run("not a scenario: six days before the newest row, in real partitions, on any date", func(t *testing.T) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				wantOnItsClock(t, s)
				oldest, newest := oldestAndNewest(t, s)
				if span := newest.Sub(oldest); span < 6*24*time.Hour {
					t.Errorf("the seeded decisions run from %s to %s, %s, want at least 6 days", show(oldest), show(newest), span)
				}
				wantDefaultEmpty(t, s)
			})
		}
	})
}

// contentWords are the keys the spec says no refs or findings may hold.
var contentWords = []string{"prompt", "body", "text", "content", "answer"}

// contentKeys lists the paths of the keys in v, at any depth, that are a content
// word in any case.
func contentKeys(v any, path string) []string {
	var found []string
	switch x := v.(type) {
	case map[string]any:
		for key, inner := range x {
			at := path + "." + key
			if slices.Contains(contentWords, strings.ToLower(key)) {
				found = append(found, at)
			}
			found = append(found, contentKeys(inner, at)...)
		}
	case []any:
		for i, inner := range x {
			found = append(found, contentKeys(inner, fmt.Sprintf("%s[%d]", path, i))...)
		}
	}
	slices.Sort(found)
	return found
}

// shape is what the partition scenario compares: a partition's columns, indexes
// and constraints, each without the partition's own name.
type shape struct {
	columns, indexes, constraints []string
}

// Each column's name, type, nullability and default.
const columnsSQL = `
	SELECT format('%s %s not_null=%s default=%s', a.attname, pg_catalog.format_type(a.atttypid, a.atttypmod),
	              a.attnotnull, coalesce(pg_catalog.pg_get_expr(d.adbin, d.adrelid), 'none'))
	FROM pg_catalog.pg_attribute a
	LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
	WHERE a.attrelid = $1::text::regclass AND a.attnum > 0 AND NOT a.attisdropped
	ORDER BY 1`

// Each index's uniqueness, the parent index it is attached to, and its method,
// columns and predicate. Its own name and its table's are left out.
const indexesSQL = `
	SELECT format('unique=%s primary=%s attached_to=%s %s', i.indisunique, i.indisprimary,
	              coalesce((SELECT h.inhparent::regclass::text FROM pg_catalog.pg_inherits h
	                        WHERE h.inhrelid = i.indexrelid), 'none'),
	              regexp_replace(pg_catalog.pg_get_indexdef(i.indexrelid), '^.* USING ', 'USING '))
	FROM pg_catalog.pg_index i
	WHERE i.indrelid = $1::text::regclass
	ORDER BY 1`

// Each constraint's kind and definition. Its name is left out.
const constraintsSQL = `
	SELECT format('%s %s', c.contype, pg_catalog.pg_get_constraintdef(c.oid))
	FROM pg_catalog.pg_constraint c
	WHERE c.conrelid = $1::text::regclass
	ORDER BY 1`

// shapeOf reads a partition's shape. It returns rather than fails, so it can run
// inside an AsRole.
func shapeOf(ctx context.Context, q querier, partition string) (shape, error) {
	rel := "decisions." + partition
	var s shape
	var err error
	if s.columns, err = selectStrings(ctx, q, columnsSQL, rel); err != nil {
		return s, fmt.Errorf("the columns of %s: %w", rel, err)
	}
	if len(s.columns) == 0 {
		return s, fmt.Errorf("%s has no columns", rel)
	}
	if s.indexes, err = selectStrings(ctx, q, indexesSQL, rel); err != nil {
		return s, fmt.Errorf("the indexes of %s: %w", rel, err)
	}
	if s.constraints, err = selectStrings(ctx, q, constraintsSQL, rel); err != nil {
		return s, fmt.Errorf("the constraints of %s: %w", rel, err)
	}
	return s, nil
}
