//go:build acceptance

package testpolicyapply

import (
	"strings"
	"sync"
	"testing"
)

// Requirement: a failed apply changes nothing but its own row.
func TestAFailedApplyChangesNothingButItsOwnRow(t *testing.T) {
	t.Run("a scope naming an unknown group", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)
		scopePolicy(t, c.dir, northwindPolicy, scoped{kind: "group", values: []string{"no-such-group"}})
		sha := c.commit(t, "scope "+northwindPolicy+" to a group nobody registered")
		before := snapshot(t, e.db, ruleTables)
		latest := e.latestApplied(t)
		l := e.listen(t)
		ids := e.applyIDs(t)

		out := e.apply(t, c, sha, jordan)

		row := e.wantFailed(t, out, ids)
		for _, want := range []string{northwindPolicy, "no-such-group"} {
			if !strings.Contains(row.errText, want) {
				t.Errorf("the row's error doesn't name %s: %q", want, row.errText)
			}
		}
		wantSame(t, before, snapshot(t, e.db, ruleTables))
		if now := e.latestApplied(t); now != latest {
			t.Errorf("the latest applied apply is %s, want the one before, %s", now, latest)
		}
		if payload, ok := l.next(t, quietWait); ok {
			t.Errorf("%q arrived on %s, want nothing from a failed apply", payload, applyChannel)
		}
	})

	t.Run("a rule the Authorizer would refuse", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)
		file := addClause(t, c.dir, financeRule, clauseNoAttribute)
		sha := c.commit(t, financeRule+" reads an attribute nothing declares")
		tables := registryTables(t, e.db)
		before := snapshot(t, e.db, tables)
		ids := e.applyIDs(t)
		applies := e.applySnapshot(t, ids)

		out := e.apply(t, c, sha, jordan)

		row := e.wantFailed(t, out, ids)
		if !strings.Contains(row.errText, financeRule) {
			t.Errorf("the row's error doesn't name %s: %q", financeRule, row.errText)
		}
		// The requirement's own sentence: the error holds no rule content. The
		// rule's content is the file's rule source, without its comment lines.
		if strings.Contains(squash(row.errText), squash(ruleSource(file))) {
			t.Errorf("the row's error holds the rule's Cedar, want it to name the rule and no more: %q", row.errText)
		}
		wantSame(t, before, snapshot(t, e.db, tables))
		wantSame(t, applies, e.applySnapshot(t, ids))
	})

	t.Run("two applies at once", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)

		// Two commits, each putting a condition of its own on the same two rules,
		// so a rule's row shows which commit it holds.
		rules := []string{leakRule, financeRule}
		clauses := []string{clauseTrue, clauseNotFalse}
		base := map[string]string{}
		for _, key := range rules {
			base[key] = read(t, c.dir, rulePath(key))
		}
		shas := make([]string, len(clauses))
		clauseOf := map[string]string{}
		for i, clause := range clauses {
			for _, key := range rules {
				write(t, c.dir, rulePath(key), withClause(t, base[key], clause))
			}
			shas[i] = c.commit(t, "both rules "+clause)
			clauseOf[shas[i]] = clause
		}
		ids := e.applyIDs(t)
		bin := auroBinary(t)
		vars := processEnv(t.TempDir(), e.registryURL)

		outs := make([]run, len(shas))
		errs := make([]error, len(shas))
		var wg sync.WaitGroup
		for i, sha := range shas {
			wg.Add(1)
			go func() {
				defer wg.Done()
				outs[i], errs[i] = execBinary(t.Context(), bin, c.dir, vars, applyArgs(sha, jordan)...)
			}()
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("run auro apply --ref %s: %v\n%s", shas[i], err, outs[i].show())
			}
		}

		byCommit := map[string]applyRow{}
		for _, row := range e.newApplies(t, ids) {
			if _, twice := byCommit[row.commit]; twice || clauseOf[row.commit] == "" {
				t.Fatalf("registry.apply gained a row that isn't one of the two applies': %+v", row)
			}
			byCommit[row.commit] = row
		}
		applied := 0
		for i, sha := range shas {
			row, recorded := byCommit[sha]
			other := byCommit[shas[1-i]]
			switch outs[i].code {
			case 0:
				applied++
				if !recorded || row.status != "applied" {
					t.Errorf("the apply of %s exited 0, and its row is %+v, want it applied", sha, row)
				}
			case 1:
				if recorded && row.status != "failed" {
					t.Errorf("the apply of %s exited 1, and its row has status %q, want failed", sha, row.status)
				}
				// It fails naming the apply in progress: the other's id is in its
				// output or in its row's error.
				if other.id == "" || !(strings.Contains(outs[i].all(), other.id) || strings.Contains(row.errText, other.id)) {
					t.Errorf("the apply of %s failed without naming the apply in progress, %q\nerror: %q\n%s",
						sha, other.id, row.errText, outs[i].show())
				}
			default:
				t.Errorf("the apply of %s exited %d, want 0, or 1 naming the apply in progress\n%s",
					sha, outs[i].code, outs[i].show())
			}
		}
		if applied == 0 {
			t.Fatalf("neither apply exited 0, want one applied\n%s\n%s", outs[0].show(), outs[1].show())
		}

		latest := e.latestApplied(t)
		var deciding applyRow
		for _, row := range byCommit {
			if row.id == latest {
				deciding = row
			}
		}
		if deciding.id == "" {
			t.Fatalf("the latest applied apply, %s, is neither of the two applies", latest)
		}
		// Every row holds one commit, the latest applied apply's.
		for _, key := range rules {
			condition := squash(ruleColumn(t, e.db, key, "condition"))
			for _, clause := range clauses {
				if holds := strings.Contains(condition, squash(clause)); holds != (clause == clauseOf[deciding.commit]) {
					t.Errorf("%s's condition holds %q: %t, and the latest applied apply's commit, %s, carries %q",
						key, clause, holds, deciding.commit, clauseOf[deciding.commit])
				}
			}
			if last := ruleColumn(t, e.db, key, "last_apply_id"); last != latest {
				t.Errorf("%s's last_apply_id is %q, want the latest applied apply, %s", key, last, latest)
			}
		}
	})
}

// Requirement: the Authorizer decides with what apply wrote.
func TestTheAuthorizerDecidesWithWhatApplyWrote(t *testing.T) {
	t.Run("apply and test-policy agree", func(t *testing.T) {
		e := newEnv(t, true)
		cases := northwindCases(t)
		c, _ := northwindCheckout(t)
		forbidToPermit(t, c.dir, leakRule)
		sha := c.commit(t, leakRule+" permits")
		ids := e.applyIDs(t)
		row := e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		answers := e.answers(t, northwindCasesFile(t), len(cases))

		// test-policy prints whether a case passes, not its answer. So each case
		// is rewritten to expect exactly what the Authorizer answered, and
		// test-policy agrees when every one of them passes.
		expected := make([]map[string]any, len(cases))
		matched := map[string]bool{}
		moved := 0
		for i, a := range answers {
			if a.ApplyID != "" && a.ApplyID != row.id {
				t.Fatalf("the Authorizer answered under apply %s, want the new apply, %s:\n%s", a.ApplyID, row.id, a.line)
			}
			for _, m := range a.Matched {
				matched[m.Rule] = true
			}
			if field(cases[i], "rule") == leakRule && !(a.Result == "RESULT_DENY" && a.winningRule() == leakRule) {
				moved++
			}
			expected[i] = expecting(cases[i], a)
		}
		if moved == 0 {
			t.Fatalf("after the apply, the Authorizer still denies by %s every case that names it, so it isn't deciding with the commit",
				leakRule)
		}
		// Exit 0 also needs every rule matched by a case, which the Authorizer's
		// own answers show.
		for _, rule := range decidingRules(t, e.db) {
			if !matched[rule] {
				t.Fatalf("setup: at this commit no answer to %s matches %s, so test-policy can't exit 0 for it",
					northwindCasesPath, rule)
			}
		}

		out := e.testPolicy(t, c.dir, ".", "--cases", writeCases(t, expected))

		if out.code != 0 {
			t.Errorf("auro test-policy exited %d on the Authorizer's answers, want 0: every case's answer equal\n%s",
				out.code, out.show())
		}
		wantCaseLines(t, out, caseNames(cases))
	})
}
