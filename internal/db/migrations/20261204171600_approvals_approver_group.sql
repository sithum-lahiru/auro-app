-- +goose Up
-- AURO-238: the gate's @approvers group the pool came from, so the console can
-- say who an approval is waiting for. Null on every row from before this
-- migration. auro_authorizer's table-level INSERT grant covers the column.
ALTER TABLE approvals.approval ADD COLUMN approver_group_id uuid REFERENCES registry."group";

-- +goose Down
ALTER TABLE approvals.approval DROP COLUMN approver_group_id;
