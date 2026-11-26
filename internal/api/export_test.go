package api

import "time"

// SetClock gives s a test's clock, for the summary's default range.
func SetClock(s *Server, now func() time.Time) { s.now = now }

// SetSummaryTimeout gives s a test's deadline on the summary's reads.
func SetSummaryTimeout(s *Server, d time.Duration) { s.summaryTimeout = d }
