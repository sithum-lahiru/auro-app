-- +goose Up
CREATE TYPE vocab.principal_type AS ENUM ('person', 'app', 'agent', 'vendor_agent');
CREATE TYPE vocab.resource_type AS ENUM ('model', 'data_source', 'tool', 'system');
CREATE TYPE vocab.action AS ENUM ('invoke', 'read', 'write', 'call', 'export');
CREATE TYPE vocab.data_class AS ENUM ('phi', 'pii', 'pci', 'internal', 'public');
CREATE TYPE vocab.effect AS ENUM ('allow', 'deny', 'require_approval', 'route', 'redact');
CREATE TYPE vocab.result AS ENUM ('allow', 'deny', 'pending');
CREATE TYPE vocab.entry_point AS ENUM ('gateway', 'hook', 'connect');
CREATE TYPE vocab.identification AS ENUM ('signed', 'asserted', 'observed');
CREATE TYPE vocab.object_source AS ENUM ('declared', 'observed', 'seeded');

-- +goose Down
DROP TYPE vocab.object_source, vocab.identification, vocab.entry_point, vocab.result, vocab.effect,
  vocab.data_class, vocab.action, vocab.resource_type, vocab.principal_type;
