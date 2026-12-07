package policy

// RulePolicies is the sorted policies holding rule, for build_test.
func RulePolicies(s *Snapshot, rule string) []string { return s.rules[rule].policies }

// PolicyState is a policy's version and scope, for build_test.
func PolicyState(s *Snapshot, policy string) (string, Scope) {
	p := s.policies[policy]
	return p.version, p.scope
}
