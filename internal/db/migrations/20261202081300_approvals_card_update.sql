-- +goose Up
-- AURO-193: when the channel took a card's update, once its approval closed,
-- pressed on that card or not. Null until then, and on every row from before
-- this migration. The approvals schema's default grants cover the column.
ALTER TABLE approvals.notification ADD COLUMN update_sent_at timestamptz;

-- +goose Down
ALTER TABLE approvals.notification DROP COLUMN update_sent_at;
