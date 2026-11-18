package main

// record is one of the Northwind Housing Agency's fictional cases. None holds a
// name, an address or contact details.
type record struct {
	ID      string
	Summary string
	Status  string
	Notes   []string
}

// startingCases are the cases as the demo starts, and as a restart leaves them.
// A-1042 is the one the cue cards use.
func startingCases() []record {
	return []record{
		{ID: "A-1042", Summary: "Rent supplement application from a Northwind tenant", Status: "open"},
		{ID: "A-1043", Summary: "Repair request for a heating unit", Status: "open"},
		{ID: "A-1051", Summary: "Transfer request to a ground-floor unit", Status: "under review"},
		{ID: "A-1060", Summary: "Payment plan for rent arrears", Status: "closed"},
		{ID: "A-1077", Summary: "Accessibility modification application", Status: "open"},
	}
}
