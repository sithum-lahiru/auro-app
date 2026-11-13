//go:build acceptance

package cedarevaluator

import "testing"

// Requirement: The binary answers a case file from the registry.
func TestTheBinaryAnswersACaseFileFromTheRegistry(t *testing.T) {
	e := newEnv(t)

	t.Run("Northwind's demo cases", func(t *testing.T) {
		f := readCaseFile(t, northwindCasesPath)
		out := e.runNorthwind(t)
		if out.code != 0 {
			t.Fatalf("authorizer -cases %s exited %d, want 0\nstderr:\n%s\nstdout:\n%s",
				northwindCasesPath, out.code, out.stderr, out.stdout)
		}
		answers := parseAnswers(t, out.stdout, len(f.Cases))
		for i, c := range f.Cases {
			wantAnswer(t, c, answers[i])
		}
	})

	t.Run("the scenes", func(t *testing.T) {
		e.wantCases(t,
			policyCase{
				Name:      "scene 3: personal information meant for Model X goes to Model Y",
				Principal: "agent:intake-agent", Action: "invoke", Resource: "model:model-x",
				DataClasses: []string{"pii"},
				Expect:      "allow", ReasonCode: "routed", Rule: "pii-to-approved-model", RoutedTo: "model:model-y",
			},
			policyCase{
				Name:      "scene 4: the intake agent writes personal information to the case system",
				Principal: "agent:intake-agent", Action: "write", Resource: "system:case-system",
				DataClasses: []string{"pii"},
				Expect:      "pending", ReasonCode: "approval_required", Rule: "case-writes-need-approval",
			},
			policyCase{
				Name:      "scene 4, approved: the same write with an approval",
				Principal: "agent:intake-agent", Action: "write", Resource: "system:case-system",
				DataClasses: []string{"pii"}, Approved: true,
				Expect: "allow",
			},
			policyCase{
				Name:       "scene 2: the applicant helper exports personal information for Jordan",
				EntryPoint: "hook",
				Principal:  "vendor_agent:applicant-helper", OnBehalfOf: "person:jordan.blake",
				Action: "export", Resource: "data_source:applicant-files", DataClasses: []string{"pii"},
				Expect: "deny", ReasonCode: "forbidden", Rule: "no-pii-export-by-vendor-agents",
			},
			policyCase{
				Name:       "scene 1: Copilot reads personal information for Maya",
				EntryPoint: "connect",
				Principal:  "vendor_agent:m365-copilot", OnBehalfOf: "person:maya.chen",
				Action: "read", Resource: "data_source:applicant-files", DataClasses: []string{"pii"},
				Expect: "deny", ReasonCode: "forbidden", Rule: "no-pii-reads-by-vendor-agents",
			},
		)
	})
}
