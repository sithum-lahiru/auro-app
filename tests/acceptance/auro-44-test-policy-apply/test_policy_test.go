//go:build acceptance

package testpolicyapply

import (
	"net"
	"slices"
	"strings"
	"testing"
)

// said is what the run printed about one case, without the case's own name, so
// a word of the name can't pass for a word of the report.
func said(about map[string]string, name string) string {
	return strings.ReplaceAll(about[name], name, "")
}

// refusingURL is a DATABASE_URL naming a local port nothing listens on.
func refusingURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find a free port: %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("free the port: %v", err)
	}
	return "postgres://northwind:northwind@" + addr + "/auro?sslmode=disable&connect_timeout=5"
}

// Requirement: test-policy runs a repo's cases with the Authorizer's evaluator.
func TestTestPolicyRunsAReposCasesWithTheAuthorizersEvaluator(t *testing.T) {
	e := newEnv(t, true)
	names := caseNames(northwindCases(t))

	t.Run("Northwind's repo passes", func(t *testing.T) {
		before := countRows(t, e.db, `SELECT count(*) FROM decisions.decision`)

		// As the scenario writes it, from the repository root.
		out := e.testPolicy(t, root(t), northwindPolicyPath, "--cases", northwindCasesPath)

		// Exit 0 is also "names no rule as matched by no case": a rule that no
		// case matches fails the run.
		if out.code != 0 {
			t.Fatalf("auro test-policy %s --cases %s exited %d, want 0\n%s",
				northwindPolicyPath, northwindCasesPath, out.code, out.show())
		}
		wantCaseLines(t, out, names)
		if after := countRows(t, e.db, `SELECT count(*) FROM decisions.decision`); after != before {
			t.Errorf("decisions.decision holds %d rows, want the %d it held before: test-policy writes no decision row",
				after, before)
		}
	})

	t.Run("a refused repo names its file", func(t *testing.T) {
		dir := northwindRepo(t)
		addRuleToPolicy(t, dir, northwindPolicy, "no-such-rule")

		out := e.testPolicy(t, dir, ".", "--cases", northwindCasesFile(t))

		if out.code != 1 {
			t.Errorf("auro test-policy exited %d, want 1, the repo refused\n%s", out.code, out.show())
		}
		wantNoCaseLines(t, out, names)
		for _, want := range []string{policyPath(northwindPolicy), "no-such-rule"} {
			if !strings.Contains(out.all(), want) {
				t.Errorf("the error doesn't name %s\n%s", want, out.show())
			}
		}
	})

	t.Run("no database", func(t *testing.T) {
		runs := []struct{ name, dbURL string }{
			{"DATABASE_URL unset", ""},
			{"DATABASE_URL names a server that refuses the connection", refusingURL(t)},
		}
		for _, r := range runs {
			out := runAuro(t, root(t), r.dbURL, "test-policy", northwindPolicyPath, "--cases", northwindCasesPath)
			if out.code != 2 {
				t.Errorf("%s: auro test-policy exited %d, want 2\n%s", r.name, out.code, out.show())
			}
			wantNoCaseLines(t, out, names)
		}
	})
}

// Requirement: test-policy compares each answer with its case.
func TestTestPolicyComparesEachAnswerWithItsCase(t *testing.T) {
	e := newEnv(t, true)

	t.Run("a broken rule fails", func(t *testing.T) {
		cases := northwindCases(t)
		names := caseNames(cases)
		dir := northwindRepo(t)
		forbidToPermit(t, dir, leakRule)

		out := e.testPolicy(t, dir, ".", "--cases", northwindCasesFile(t))

		if out.code != 1 {
			t.Errorf("auro test-policy exited %d, want 1, a case failed\n%s", out.code, out.show())
		}
		about := reports(out, names)
		expected, moved := 0, 0
		for _, c := range cases {
			if field(c, "rule") != leakRule || field(c, "expect") != "deny" || field(c, "known_failure") != "" {
				continue
			}
			expected++
			name := field(c, "name")
			if about[name] == "" {
				t.Errorf("the output doesn't name %q, which expected %s to deny", name, leakRule)
				continue
			}
			// "With deny expected and the result it got": deny is in what the
			// run says of the case, beside the result that came back.
			report := strings.ToLower(said(about, name))
			if !strings.Contains(report, "deny") {
				t.Errorf("the output names %q without the deny it expected:\n%s", name, about[name])
			}
			if strings.Contains(report, "allow") || strings.Contains(report, "pending") {
				moved++
			}
		}
		if expected == 0 {
			t.Fatalf("setup: no case of %s expects %s to deny", northwindCasesPath, leakRule)
		}
		if moved == 0 {
			t.Errorf("no case that expected %s to deny is reported with a result other than deny, though the rule now permits\n%s",
				leakRule, out.show())
		}
	})

	t.Run("each kind of mismatch is reported", func(t *testing.T) {
		// Scenes 1, 2 and 3 of cedar-evaluator's "the scenes", each with one field
		// that isn't Northwind's answer. The names hold none of the words the
		// checks below look for.
		mismatches := []struct {
			c     map[string]any
			field string // the field that differs, as loose reads it
			want  string // what the case expects
			got   string // what Northwind's rules answer
		}{
			{
				c: map[string]any{
					"name":        "Northwind mismatch one: Copilot reads the applicant files for Maya",
					"entry_point": "connect", "principal": "vendor_agent:m365-copilot", "on_behalf_of": "person:maya.chen",
					"action": "read", "resource": "data_source:applicant-files", "data_classes": []string{"pii"},
					"expect": "deny", "reason_code": "forbidden", "rule": "no-pii-export-by-vendor-agents",
				},
				field: "rule", want: "no-pii-export-by-vendor-agents", got: "no-pii-reads-by-vendor-agents",
			},
			{
				c: map[string]any{
					"name":        "Northwind mismatch two: the applicant helper sends the applicant files out for Jordan",
					"entry_point": "hook", "principal": "vendor_agent:applicant-helper", "on_behalf_of": "person:jordan.blake",
					"action": "export", "resource": "data_source:applicant-files", "data_classes": []string{"pii"},
					"expect": "deny", "reason_code": "no_permit", "rule": "no-pii-export-by-vendor-agents",
				},
				field: "reasoncode", want: "no_permit", got: "forbidden",
			},
			{
				c: map[string]any{
					"name":      "Northwind mismatch three: the intake agent sends personal information",
					"principal": "agent:intake-agent", "action": "invoke", "resource": "model:model-x",
					"data_classes": []string{"pii"},
					"expect":       "allow", "reason_code": "routed", "rule": "pii-to-approved-model", "routed_to": "model:model-x",
				},
				field: "routedto", want: "model-x", got: "model-y",
			},
		}
		cases := make([]map[string]any, len(mismatches))
		for i, m := range mismatches {
			cases[i] = m.c
		}
		names := caseNames(cases)

		out := e.testPolicy(t, root(t), northwindPolicyPath, "--cases", writeCases(t, cases))

		if out.code != 1 {
			t.Errorf("auro test-policy exited %d, want 1, three cases failed\n%s", out.code, out.show())
		}
		about := reports(out, names)
		for _, m := range mismatches {
			name := field(m.c, "name")
			if about[name] == "" {
				t.Errorf("the output doesn't name %q\n%s", name, out.show())
				continue
			}
			report := said(about, name)
			if !strings.Contains(loose(report), m.field) {
				t.Errorf("the output names %q without the field that differs, %s:\n%s", name, m.field, about[name])
			}
			if !strings.Contains(report, m.want) {
				t.Errorf("the output names %q without what it expected, %s:\n%s", name, m.want, about[name])
			}
			if !strings.Contains(report, m.got) {
				t.Errorf("the output names %q without what came back, %s:\n%s", name, m.got, about[name])
			}
		}
	})
}

// Requirement: a known failure that passes fails the run.
//
// A run fails when a rule is matched by no case, so a case file with one case
// can't exit 0 against Northwind's nineteen rules. Each scenario's case file is
// therefore Northwind's whole file with the mark on one of its cases, which is
// then the file's one marked change, and every rule keeps a case.
func TestAKnownFailureThatPassesFailsTheRun(t *testing.T) {
	e := newEnv(t, true)
	cases := northwindCases(t)
	names := caseNames(cases)
	const mark = "fixed by AURO-0"

	// A Northwind case that passes, and whose expect has an opposite.
	at := slices.IndexFunc(cases, func(c map[string]any) bool {
		expect := field(c, "expect")
		return field(c, "known_failure") == "" && (expect == "allow" || expect == "deny") &&
			!strings.Contains(loose(field(c, "name")), "known")
	})
	if at < 0 {
		t.Fatalf("setup: %s has no unmarked case that expects allow or deny", northwindCasesPath)
	}
	name := names[at]

	// marked is Northwind's case file with those fields set on that one case.
	marked := func(t *testing.T, fields map[string]any) string {
		t.Helper()
		changed := slices.Clone(cases)
		changed[at] = withFields(cases[at], fields)
		return writeCases(t, changed)
	}
	// "As a known failure": what the run says of the case says "known".
	wantKnownFailure := func(t *testing.T, out run) {
		t.Helper()
		about := reports(out, names)
		if about[name] == "" {
			t.Errorf("the output doesn't name %q\n%s", name, out.show())
			return
		}
		if !strings.Contains(loose(said(about, name)), "known") {
			t.Errorf("the output names %q, but not as a known failure:\n%s", name, about[name])
		}
	}

	t.Run("the mark outlives the bug", func(t *testing.T) {
		out := e.testPolicy(t, root(t), northwindPolicyPath, "--cases", marked(t, map[string]any{"known_failure": mark}))

		// Northwind's file exits 0 without the mark ("Northwind's repo passes"),
		// so the mark is all this exit 1 can come from.
		if out.code != 1 {
			t.Errorf("auro test-policy exited %d, want 1: %q is marked known_failure and passes\n%s", out.code, name, out.show())
		}
		wantKnownFailure(t, out)
	})

	t.Run("a known failure still failing", func(t *testing.T) {
		reversed := map[string]string{"allow": "deny", "deny": "allow"}[field(cases[at], "expect")]

		out := e.testPolicy(t, root(t), northwindPolicyPath, "--cases",
			marked(t, map[string]any{"known_failure": mark, "expect": reversed}))

		if out.code != 0 {
			t.Errorf("auro test-policy exited %d, want 0: %q is marked known_failure and still answers wrongly\n%s",
				out.code, name, out.show())
		}
		wantKnownFailure(t, out)
	})
}

// Requirement: a rule that no case matches fails the run.
func TestARuleThatNoCaseMatchesFailsTheRun(t *testing.T) {
	e := newEnv(t, true)
	cases := northwindCases(t)
	names := caseNames(cases)
	for _, c := range cases {
		if field(c, "purpose") == sundayPurpose {
			t.Fatalf("setup: the case %q states the purpose %s, which %s is meant never to meet",
				field(c, "name"), sundayPurpose, sundayRule)
		}
	}

	t.Run("a rule with no case", func(t *testing.T) {
		dir := northwindRepo(t)
		addSundayRule(t, dir)

		out := e.testPolicy(t, dir, ".", "--cases", northwindCasesFile(t))

		if out.code != 1 {
			t.Errorf("auro test-policy exited %d, want 1: no case matches %s\n%s", out.code, sundayRule, out.show())
		}
		// A refused repo answers no case, so a line for every case says the rule
		// was loaded and built, and is named for having no case.
		wantCaseLines(t, out, names)
		if len(linesNaming(out, sundayRule)) == 0 {
			t.Errorf("the output doesn't name %s as matched by no case\n%s", sundayRule, out.show())
		}
	})

	t.Run("an unapplied default's rules need no case", func(t *testing.T) {
		unapplied := rulesOnlyIn(t, e.db, modelsPolicy)
		dir := northwindRepo(t)
		unpin(t, dir, dir, modelsPolicy)

		out := e.testPolicy(t, dir, ".", "--cases", northwindCasesFile(t))

		// The cases that expect approved-models' rules now fail and name them, so
		// the run may exit 1. It has to answer them, though, not refuse the repo.
		if out.code == 2 {
			t.Fatalf("auro test-policy exited 2, want the cases answered\n%s", out.show())
		}
		wantCaseLines(t, out, names)

		// The plan doesn't fix the words that name a rule as matched by no case.
		// So the same repo gets a rule no case can match, and the lines that
		// name it show the words.
		addSundayRule(t, dir)
		probe := e.testPolicy(t, dir, ".", "--cases", northwindCasesFile(t))
		unmatched := linesNaming(probe, sundayRule)
		if len(unmatched) == 0 {
			t.Fatalf("the output doesn't name %s as matched by no case, so it can't show how one is named\n%s",
				sundayRule, probe.show())
		}
		printed := append(splitLines(out.all()), splitLines(probe.all())...)
		for _, line := range unmatched {
			for _, rule := range unapplied {
				// One line for every such rule would hold it beside sundayRule.
				if strings.Contains(line, rule) {
					t.Errorf("%s, a rule of %s, is named as matched by no case:\n%s", rule, modelsPolicy, line)
				}
				// One line for each would be this line with the rule's key.
				if as := strings.ReplaceAll(line, sundayRule, rule); slices.Contains(printed, as) {
					t.Errorf("%s, a rule of %s, is named as matched by no case:\n%s", rule, modelsPolicy, as)
				}
			}
		}
	})
}
