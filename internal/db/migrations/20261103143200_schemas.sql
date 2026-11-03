-- +goose Up
CREATE SCHEMA vocab;
CREATE SCHEMA registry;
CREATE SCHEMA jobs;
CREATE SCHEMA approvals;
CREATE SCHEMA connect;
CREATE SCHEMA decisions;
CREATE SCHEMA auth;
CREATE SCHEMA evidence;

-- +goose Down
DROP SCHEMA evidence, auth, decisions, connect, approvals, jobs, registry, vocab;
