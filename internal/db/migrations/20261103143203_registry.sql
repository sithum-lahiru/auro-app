-- +goose Up
CREATE TABLE registry.apply (
  id            uuid PRIMARY KEY,
  ref           text,
  commit_sha    text NOT NULL,
  repo          text,
  applied_by_id uuid,
  started_at    timestamptz NOT NULL,
  finished_at   timestamptz,
  status        text NOT NULL CHECK (status IN ('running', 'applied', 'failed')),
  summary       jsonb,
  error         text
);

CREATE TABLE registry.principal (
  id            uuid PRIMARY KEY,
  type          vocab.principal_type NOT NULL,
  key           text UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  owner_id      uuid REFERENCES registry.principal,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz,
  CHECK (source <> 'declared' OR key IS NOT NULL)
);

ALTER TABLE registry.apply
  ADD FOREIGN KEY (applied_by_id) REFERENCES registry.principal;

CREATE TABLE registry.principal_identity (
  id           uuid PRIMARY KEY,
  principal_id uuid NOT NULL REFERENCES registry.principal,
  issuer       text NOT NULL,
  subject      text NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('oidc', 'vendor')),
  source       vocab.object_source NOT NULL,
  created_at   timestamptz NOT NULL,
  last_seen_at timestamptz,
  UNIQUE (issuer, subject)
);

CREATE TABLE registry."group" (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.group_mapping (
  group_id    uuid REFERENCES registry."group",
  issuer      text,
  claim_value text,
  PRIMARY KEY (group_id, issuer, claim_value)
);

-- One row per source and issuer: apply replaces declared rows, sign-in replaces
-- the observed rows of its issuer, and neither touches the other's. The issuer is
-- on the row so a sign-in still finds a row whose mapping has since been removed.
-- It is '' on rows no issuer asserted. A member is anyone with a row.
CREATE TABLE registry.group_member (
  group_id     uuid REFERENCES registry."group",
  principal_id uuid REFERENCES registry.principal,
  source       vocab.object_source NOT NULL,
  issuer       text NOT NULL DEFAULT '',
  seen_at      timestamptz NOT NULL,
  PRIMARY KEY (group_id, principal_id, source, issuer)
);

CREATE TABLE registry.resource (
  id            uuid PRIMARY KEY,
  type          vocab.resource_type NOT NULL,
  key           text UNIQUE,
  display_name  text,
  source        vocab.object_source NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  system_id     uuid REFERENCES registry.resource,
  data_classes  vocab.data_class[] NOT NULL DEFAULT '{}',
  residency     text,
  coverage      text[],
  owner_id      uuid REFERENCES registry.principal,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz,
  CHECK (source <> 'declared' OR key IS NOT NULL)
);

CREATE TABLE registry.model (
  resource_id     uuid PRIMARY KEY REFERENCES registry.resource,
  family          text NOT NULL,
  provider        text NOT NULL,
  version         text,
  artifact_hash   text,
  kind            text CHECK (kind IN ('frontier_api', 'open_source')),
  deployment_kind text,
  region          text,
  endpoint        text
);

CREATE TABLE registry.tool (
  resource_id uuid PRIMARY KEY REFERENCES registry.resource,
  connector   text NOT NULL,
  tool_name   text NOT NULL,
  UNIQUE (connector, tool_name)
);

CREATE TABLE registry.model_approval (
  id                   uuid PRIMARY KEY,
  resource_id          uuid NOT NULL REFERENCES registry.resource,
  status               text NOT NULL CHECK (status IN ('proposed', 'approved', 'deprecated', 'retired')),
  allowed_data_classes vocab.data_class[] NOT NULL,
  conditions           jsonb NOT NULL DEFAULT '{}',
  licence_source       text,
  eval_ref             text,
  owner_id             uuid REFERENCES registry.principal,
  review_by            date,
  apply_id             uuid REFERENCES registry.apply,
  effective_from       timestamptz NOT NULL,
  effective_to         timestamptz
);
CREATE UNIQUE INDEX model_approval_current ON registry.model_approval (resource_id) WHERE effective_to IS NULL;

CREATE TABLE registry.label (
  id            uuid PRIMARY KEY,
  vendor        text NOT NULL,
  account_ref   text NOT NULL,
  external_id   text NOT NULL,
  name          text,
  priority      int,
  parent_id     uuid REFERENCES registry.label,
  attributes    jsonb NOT NULL DEFAULT '{}',
  first_seen_at timestamptz,
  last_seen_at  timestamptz,
  retired_at    timestamptz,
  UNIQUE (vendor, account_ref, external_id)
);

CREATE TABLE registry.label_mapping (
  id            uuid PRIMARY KEY,
  vendor        text NOT NULL,
  account_ref   text NOT NULL,
  external_id   text NOT NULL,
  data_class    vocab.data_class NOT NULL,
  last_apply_id uuid REFERENCES registry.apply,
  UNIQUE (vendor, account_ref, external_id)
);

CREATE TABLE registry.rule (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  origin        text NOT NULL CHECK (origin IN ('auro_default', 'custom')),
  action        vocab.action,
  effect        vocab.effect,
  condition     text,
  description   text,
  content_hash  text NOT NULL,
  status        text NOT NULL CHECK (status IN ('active', 'retired')),
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.policy (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  name          text,
  origin        text NOT NULL CHECK (origin IN ('auro_default', 'custom')),
  base_version  text,
  version       text,
  maps_to       text[],
  status        text NOT NULL CHECK (status IN ('active', 'not_applied', 'retired')),
  content_hash  text NOT NULL,
  last_apply_id uuid REFERENCES registry.apply,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  retired_at    timestamptz
);

CREATE TABLE registry.policy_rule (
  policy_id uuid REFERENCES registry.policy,
  rule_id   uuid REFERENCES registry.rule,
  position  int,
  PRIMARY KEY (policy_id, rule_id)
);

CREATE TABLE registry.policy_scope (
  id           uuid PRIMARY KEY,
  policy_id    uuid NOT NULL REFERENCES registry.policy,
  target_kind  text NOT NULL CHECK (target_kind IN ('group', 'principal', 'resource', 'data_class', 'principal_type')),
  target_id    uuid,
  target_value text
);

-- Apply and sign-in replace these rows, so the registry role may delete them.
-- Everything else in this schema is retired, never deleted.
GRANT DELETE ON registry.group_mapping, registry.group_member, registry.label_mapping,
  registry.policy_rule, registry.policy_scope TO auro_registry;

-- Row-level security keeps the rule that only apply writes declared rows. The
-- Authorizer may add the actor a decision needs, but only as observed, with no
-- key, and an identity only on an observed principal, so it can't give a declared
-- principal a new way in. A role with no policy sees no rows, so each reader needs
-- one. The owner bypasses all of this, which is how migrations and the seed write.
GRANT INSERT ON registry.principal, registry.principal_identity TO auro_authorizer;

ALTER TABLE registry.principal ENABLE ROW LEVEL SECURITY;
CREATE POLICY registry_all ON registry.principal TO auro_registry USING (true) WITH CHECK (true);
CREATE POLICY authorizer_read ON registry.principal FOR SELECT TO auro_authorizer USING (true);
CREATE POLICY authorizer_insert_observed ON registry.principal FOR INSERT TO auro_authorizer
  WITH CHECK (source = 'observed' AND key IS NULL);

ALTER TABLE registry.principal_identity ENABLE ROW LEVEL SECURITY;
CREATE POLICY registry_all ON registry.principal_identity TO auro_registry USING (true) WITH CHECK (true);
CREATE POLICY authorizer_read ON registry.principal_identity FOR SELECT TO auro_authorizer USING (true);
CREATE POLICY authorizer_insert_observed ON registry.principal_identity FOR INSERT TO auro_authorizer
  WITH CHECK (
    source = 'observed'
    AND EXISTS (SELECT FROM registry.principal p WHERE p.id = principal_id AND p.source = 'observed')
  );

-- +goose Down
-- The policies, grants and index go with their tables.
DROP TABLE registry.policy_scope, registry.policy_rule, registry.policy, registry.rule,
  registry.label_mapping, registry.label, registry.model_approval, registry.tool, registry.model,
  registry.resource, registry.group_member, registry.group_mapping, registry."group",
  registry.principal_identity, registry.principal, registry.apply;
