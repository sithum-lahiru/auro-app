-- +goose Up
-- ADR-032: the Authorizer opens an approval and its pool in the pending
-- decision's transaction. It still can't read the pool or the notifications,
-- or change an approval once written.
GRANT INSERT ON approvals.approval, approvals.approver TO auro_authorizer;

-- +goose Down
REVOKE INSERT ON approvals.approval, approvals.approver FROM auro_authorizer;
