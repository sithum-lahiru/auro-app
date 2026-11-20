-- +goose Up
ALTER TABLE auth.session ADD COLUMN id_token text, ADD COLUMN logout_hint text;

-- +goose Down
ALTER TABLE auth.session DROP COLUMN logout_hint, DROP COLUMN id_token;
