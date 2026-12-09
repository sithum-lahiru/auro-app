//go:build acceptance

package testpolicyapply

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// noOneRecorded is how the output says the row records no one. The plan's words
// are "no one was recorded", and it fixes no others.
var noOneRecorded = regexp.MustCompile(`(?i)\bno[ -]?one\b|\bnobody\b|\bno person\b`)

// hashedCondition is the seed's rule hash: the bare hex sha256 of the rule's
// condition.
const hashedCondition = `encode(sha256(convert_to(condition, 'UTF8')), 'hex')`

// Requirement: apply reads one commit and refuses what the Authorizer would.
func TestApplyReadsOneCommitAndRefusesWhatTheAuthorizerWould(t *testing.T) {
	t.Run("an uncommitted edit isn't applied", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)
		// The committed file is Northwind's, whose hash the seed already stores
		// (design.md, decision 4).
		committed := ruleColumn(t, e.db, financeRule, "content_hash")
		addClause(t, c.dir, financeRule, clauseTrue)
		if c.git(t, "status", "--porcelain") == "" {
			t.Fatalf("setup: the working tree has no uncommitted edit to %s", rulePath(financeRule))
		}
		ids := e.applyIDs(t)

		row := e.wantApplied(t, e.apply(t, c, "HEAD", jordan), ids)

		if got := ruleColumn(t, e.db, financeRule, "content_hash"); got != committed {
			t.Errorf("%s's content_hash is %s, want the committed file's, %s", financeRule, got, committed)
		}
		if strings.Contains(squash(ruleColumn(t, e.db, financeRule, "condition")), squash(clauseTrue)) {
			t.Errorf("%s's condition holds the working tree's edit, want the commit's file", financeRule)
		}
		if s := readSummary(t, row); s.rules.changed != 0 {
			t.Errorf("the summary changes %d rules, want none:\n%s", s.rules.changed, row.summary)
		}
	})

	t.Run("a ref that doesn't resolve", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)
		ids := e.applyIDs(t)

		out := e.apply(t, c, "no-such-branch", jordan)

		if out.code != 2 {
			t.Errorf("auro apply --ref no-such-branch exited %d, want 2\n%s", out.code, out.show())
		}
		e.wantNoApply(t, ids)
	})
}

// Requirement: each apply is recorded.
func TestEachApplyIsRecorded(t *testing.T) {
	t.Run("Northwind's repo over the seed", func(t *testing.T) {
		e := newEnv(t, true)
		c, sha := northwindCheckout(t)
		jordanID := queryString(t, e.db, `
			SELECT id::text FROM registry.principal WHERE type = 'person' AND key = $1`, jordanKey)
		l := e.listen(t)
		ids := e.applyIDs(t)

		row := e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if row.commit != sha {
			t.Errorf("the row's commit_sha is %q, want the commit, %s", row.commit, sha)
		}
		if row.ref != sha {
			t.Errorf("the row's ref is %q, want the ref as given, %s", row.ref, sha)
		}
		if row.repo != repoName {
			t.Errorf("the row's repo is %q, want %s", row.repo, repoName)
		}
		if row.appliedBy != jordanID {
			t.Errorf("the row's applied_by_id is %q, want Jordan's principal, %s", row.appliedBy, jordanID)
		}
		s := readSummary(t, row)
		if s.rules != (tally{}) {
			t.Errorf("the summary adds %d, changes %d and retires %d rules, want none of each:\n%s",
				s.rules.added, s.rules.changed, s.rules.retired, row.summary)
		}
		if s.policies.added != 0 || s.policies.retired != 0 {
			t.Errorf("the summary adds %d and retires %d policies, want none of either:\n%s",
				s.policies.added, s.policies.retired, row.summary)
		}
		if latest := e.latestApplied(t); latest != row.id {
			t.Errorf("the latest applied apply is %s, want the new row, %s", latest, row.id)
		}
		payload, ok := l.next(t, notifyWait)
		if !ok {
			t.Fatalf("nothing arrived on %s within %s of the apply", applyChannel, notifyWait)
		}
		if payload != row.id {
			t.Errorf("the notification on %s carries %q, want the apply's id, %s", applyChannel, payload, row.id)
		}
	})

	t.Run("an apply by another version of the CLI warns", func(t *testing.T) {
		e := newEnv(t, true)
		const other = "0.0.0-northwind"
		execOne(t, e.db, `
			UPDATE registry.apply
			SET summary = coalesce(summary, '{}'::jsonb) || jsonb_build_object('auro_version', $1::text)
			WHERE id = (SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1)`, other)
		c, sha := northwindCheckout(t)
		ids := e.applyIDs(t)

		out := e.apply(t, c, sha, jordan)

		row := e.wantApplied(t, out, ids)
		version := readSummary(t, row).version
		if version == "" || version == other {
			t.Fatalf("the row's summary records the auro_version %q, want the CLI's own", version)
		}
		if printed := runAuro(t, c.dir, "", "--version"); !strings.Contains(printed.all(), version) {
			t.Errorf("the row's summary records the auro_version %q, which `auro --version` doesn't print:\n%s",
				version, printed.all())
		}
		warnings := linesNaming(out, other)
		if len(warnings) != 1 {
			t.Fatalf("%d lines of the output name the last apply's version, %s, want one warning\n%s",
				len(warnings), other, out.show())
		}
		if !strings.Contains(warnings[0], version) {
			t.Errorf("the warning doesn't name the CLI's version, %s, beside %s:\n%s", version, other, warnings[0])
		}
	})
}

// Requirement: apply records who applied.
func TestApplyRecordsWhoApplied(t *testing.T) {
	t.Run("the first apply to a migrated, unseeded registry", func(t *testing.T) {
		e := newEnv(t, false)
		if n := countRows(t, e.db, `SELECT count(*) FROM registry.principal WHERE key IS NOT NULL`); n != 0 {
			t.Fatalf("setup: the unseeded registry holds %d keyed principals, want none", n)
		}
		// The repo: one of Northwind's rules, which names no registry row, a
		// policy that holds it with no scope, and no default pinned.
		src := northwindSource(t)
		dir := t.TempDir()
		write(t, dir, rulePath(staffRule), read(t, src, rulePath(staffRule)))
		newPolicy(t, src, dir, "staff-models", []string{staffRule})
		unpin(t, src, dir, auroDefaults...)
		c := newCheckout(t, dir)
		sha := c.commit(t, "staff-models, and no default")
		ids := e.applyIDs(t)

		out := e.apply(t, c, sha, "")

		row := e.wantApplied(t, out, ids)
		if row.appliedBy != "" {
			t.Errorf("the row's applied_by_id is %s, want none", row.appliedBy)
		}
		if !noOneRecorded.MatchString(out.all()) {
			t.Errorf("the output doesn't say that no one was recorded\n%s", out.show())
		}
		if deciding := decidingRules(t, e.db); !slices.Equal(deciding, []string{staffRule}) {
			t.Errorf("the active rules of the active policies are %q, want only %s", deciding, staffRule)
		}
		if origin := ruleColumn(t, e.db, staffRule, "origin"); origin != "custom" {
			t.Errorf("%s has origin %q, want custom: it is the repo's, not an Auro default's", staffRule, origin)
		}
		// The Authorizer builds what the registry now holds. Nobody is
		// registered, so the answer itself says nothing of the rules.
		e.answers(t, writeCases(t, []map[string]any{{
			"name":      "Maya asks Model X, in a registry that holds neither",
			"principal": "person:maya.chen", "action": "invoke", "resource": "model:model-x",
			"expect": "deny",
		}}), 1)
	})

	t.Run("who applied is required once people are registered", func(t *testing.T) {
		e := newEnv(t, true)
		c, sha := northwindCheckout(t)
		ids := e.applyIDs(t)
		runs := []struct{ name, by string }{
			{"without --by", ""},
			{"with --by person:no-such-person", "person:no-such-person"},
		}
		for _, r := range runs {
			out := e.apply(t, c, sha, r.by)

			if out.code != 2 {
				t.Errorf("%s: auro apply exited %d, want 2\n%s", r.name, out.code, out.show())
			}
			e.wantNoApply(t, ids)
		}
	})
}

// Requirement: apply writes rules and policies by key.
func TestApplyWritesRulesAndPoliciesByKey(t *testing.T) {
	t.Run("the same commit twice", func(t *testing.T) {
		e := newEnv(t, true)
		c, sha := northwindCheckout(t)
		ids := e.applyIDs(t)
		e.wantApplied(t, e.apply(t, c, sha, jordan), ids)
		ids = e.applyIDs(t)

		second := e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if s := readSummary(t, second); s.rules != (tally{}) || s.policies != (tally{}) {
			t.Errorf("the second apply's summary is %s, want nothing added, changed or retired", second.summary)
		}
		for _, table := range []string{"registry.rule", "registry.policy"} {
			if n := countRows(t, e.db, `SELECT count(*) FROM `+table+` WHERE last_apply_id::text = $1`, second.id); n != 0 {
				t.Errorf("%d rows of %s have the second apply as last_apply_id, want none", n, table)
			}
		}
	})

	t.Run("a changed rule", func(t *testing.T) {
		e := newEnv(t, true)
		c, _ := northwindCheckout(t)
		hash := ruleColumn(t, e.db, leakRule, "content_hash")
		others := lastApplies(t, e.db, "registry.rule", leakRule)
		// Where every seeded rule's hash is sha256 over its condition, the
		// changed rule's has to be too.
		seedHashesConditions := countRows(t, e.db, `
			SELECT count(*) FROM registry.rule WHERE content_hash IS DISTINCT FROM `+hashedCondition) == 0
		file := addClause(t, c.dir, leakRule, clauseTrue)
		sha := c.commit(t, "one more condition on "+leakRule)
		ids := e.applyIDs(t)

		row := e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if s := readSummary(t, row); s.rules != (tally{changed: 1}) {
			t.Errorf("the summary adds %d, changes %d and retires %d rules, want one changed and no other:\n%s",
				s.rules.added, s.rules.changed, s.rules.retired, row.summary)
		}
		// The file's rule source: from its first annotation to the end, less
		// whole-line comments (AURO-74).
		source := ruleSource(file)
		if condition := ruleColumn(t, e.db, leakRule, "condition"); squash(condition) != squash(source) {
			t.Errorf("%s's condition isn't the file's rule source\ncondition:\n%s\nsource:\n%s", leakRule, condition, source)
		}
		got := ruleColumn(t, e.db, leakRule, "content_hash")
		if got == hash {
			t.Errorf("%s's content_hash is still %s, want the changed file's", leakRule, hash)
		}
		if seedHashesConditions {
			if want := queryString(t, e.db, `SELECT `+hashedCondition+` FROM registry.rule WHERE key = $1`, leakRule); got != want {
				t.Errorf("%s's content_hash is %s, want %s, sha256 over its condition as every seeded rule's is",
					leakRule, got, want)
			}
		}
		if last := ruleColumn(t, e.db, leakRule, "last_apply_id"); last != row.id {
			t.Errorf("%s's last_apply_id is %q, want the new apply, %s", leakRule, last, row.id)
		}
		if now := lastApplies(t, e.db, "registry.rule", leakRule); !slices.Equal(now, others) {
			t.Errorf("another rule's last_apply_id changed\nbefore: %q\nafter:  %q", others, now)
		}
	})

	t.Run("a removed rule is retired, not deleted", func(t *testing.T) {
		e := newEnv(t, true)
		cases := northwindCases(t)
		named := func(a answer) bool { return a.names(financeRule) }
		if !slices.ContainsFunc(e.answers(t, northwindCasesFile(t), len(cases)), named) {
			t.Fatalf("setup: over the seed, no answer to %s names %s, so its absence would say nothing",
				northwindCasesPath, financeRule)
		}
		c, _ := northwindCheckout(t)
		removeRuleFromPolicy(t, c.dir, northwindPolicy, financeRule)
		remove(t, c.dir, rulePath(financeRule))
		sha := c.commit(t, "remove "+financeRule)
		ids := e.applyIDs(t)

		e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if n := countRows(t, e.db, `SELECT count(*) FROM registry.rule WHERE key = $1`, financeRule); n != 1 {
			t.Fatalf("registry.rule holds %d rows keyed %s, want it still there", n, financeRule)
		}
		if status := ruleColumn(t, e.db, financeRule, "status"); status != "retired" {
			t.Errorf("%s's status is %q, want retired", financeRule, status)
		}
		if ruleColumn(t, e.db, financeRule, "retired_at") == "" {
			t.Errorf("%s's retired_at is null, want it set", financeRule)
		}
		if n := countRows(t, e.db, `
			SELECT count(*) FROM registry.policy_rule pr JOIN registry.rule r ON r.id = pr.rule_id
			WHERE r.key = $1`, financeRule); n != 0 {
			t.Errorf("%d policy_rule rows name %s, want none", n, financeRule)
		}
		if slices.Contains(decidingRules(t, e.db), financeRule) {
			t.Errorf("%s is still an active rule of an active policy", financeRule)
		}
		for _, a := range e.answers(t, northwindCasesFile(t), len(cases)) {
			if a.names(financeRule) {
				t.Errorf("the Authorizer's next ruleset still holds %s:\n%s", financeRule, a.line)
			}
		}
	})

	t.Run("a scope written from the repo", func(t *testing.T) {
		e := newEnv(t, true)
		const policy = "finance-leads-only"
		c, _ := northwindCheckout(t)
		newPolicy(t, c.dir, c.dir, policy, []string{financeRule},
			scoped{kind: "group", values: []string{"finance-leads"}},
			scoped{kind: "data_class", values: []string{"internal"}})
		sha := c.commit(t, "add "+policy)
		group := queryString(t, e.db, `SELECT id::text FROM registry."group" WHERE key = 'finance-leads'`)
		ids := e.applyIDs(t)

		e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if n := countRows(t, e.db, `SELECT count(*) FROM registry.policy WHERE key = $1`, policy); n != 1 {
			t.Fatalf("registry.policy holds %d rows keyed %s, want 1", n, policy)
		}
		if got := queryString(t, e.db, `SELECT status || ' ' || origin FROM registry.policy WHERE key = $1`, policy); got != "active custom" {
			t.Errorf("%s's status and origin are %q, want active and custom", policy, got)
		}
		// A group's row names its target by id, and a data class's by value.
		scope := allStrings(t, e.db, `
			SELECT s.target_kind || ' ' ||
			       CASE s.target_kind WHEN 'group' THEN coalesce(s.target_id::text, '') ELSE coalesce(s.target_value, '') END
			FROM registry.policy_scope s
			JOIN registry.policy p ON p.id = s.policy_id
			WHERE p.key = $1
			ORDER BY 1`, policy)
		if want := []string{"data_class internal", "group " + group}; !slices.Equal(scope, want) {
			t.Errorf("%s's policy_scope rows are %q, want exactly %q", policy, scope, want)
		}
	})

	t.Run("an unpinned default isn't applied", func(t *testing.T) {
		e := newEnv(t, true)
		cases := northwindCases(t)
		theirs := rulesOnlyIn(t, e.db, modelsPolicy)
		named := func(a answer) bool {
			return slices.ContainsFunc(theirs, a.names)
		}
		if !slices.ContainsFunc(e.answers(t, northwindCasesFile(t), len(cases)), named) {
			t.Fatalf("setup: over the seed, no answer to %s names a rule of %s, so their absence would say nothing",
				northwindCasesPath, modelsPolicy)
		}
		c, _ := northwindCheckout(t)
		unpin(t, c.dir, c.dir, modelsPolicy)
		sha := c.commit(t, "pin only "+starterPolicy)
		ids := e.applyIDs(t)

		e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		if status := queryString(t, e.db, `SELECT status FROM registry.policy WHERE key = $1`, modelsPolicy); status != "not_applied" {
			t.Errorf("%s's status is %q, want not_applied", modelsPolicy, status)
		}
		deciding := decidingRules(t, e.db)
		for _, rule := range theirs {
			if slices.Contains(deciding, rule) {
				t.Errorf("%s, a rule of %s, is still an active rule of an active policy", rule, modelsPolicy)
			}
		}
		for _, a := range e.answers(t, northwindCasesFile(t), len(cases)) {
			if named(a) {
				t.Errorf("the Authorizer's next ruleset still holds a rule of %s:\n%s", modelsPolicy, a.line)
			}
		}
	})
}

// Requirement: apply writes no entity.
func TestApplyWritesNoEntity(t *testing.T) {
	t.Run("declared and observed rows are untouched", func(t *testing.T) {
		e := newEnv(t, true)
		c, sha := northwindCheckout(t)
		before := snapshot(t, e.db, entityTables)
		ids := e.applyIDs(t)

		e.wantApplied(t, e.apply(t, c, sha, jordan), ids)

		wantSame(t, before, snapshot(t, e.db, entityTables))
	})
}
