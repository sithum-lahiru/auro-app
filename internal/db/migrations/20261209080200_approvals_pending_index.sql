-- +goose Up
-- AURO-262: the Pending tab walks this from its newest approval and stops at
-- the page's limit. CountPending, ExpireDue and the notifier's pending reads
-- use it too. Decided and All send other statuses, so they still scan and
-- sort (design.md, non-goals).
CREATE INDEX approval_pending_requested ON approvals.approval (requested_at DESC, id DESC) WHERE status = 'pending';

-- +goose Down
DROP INDEX approvals.approval_pending_requested;
