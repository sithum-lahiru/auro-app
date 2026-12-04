package approvals

import "time"

// SetWait sets n.after, the hook watch_internal_test.go already sets, so the
// external tests can make Run and Watch wait on wait instead of time.After.
func SetWait(n *Notifier, wait func(time.Duration) <-chan time.Time) { n.after = wait }
