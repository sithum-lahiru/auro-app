-- The fictional Northwind Housing Agency (AURO-67), for laptops, tests and the DAE
-- demo. Nothing here is real. It runs as auro_migrate in one transaction after the
-- migrations: make db-reset pipes it to psql, and tests run it through dbtest.Seed.
-- The rows follow the demo scenes in docs/data-model.md. Every source is 'seeded'
-- and every origin 'auro_default'. When `auro apply` exists, the declared objects
-- move to a Northwind policy repo and this file keeps only the observed rows.
--
-- Ids are fixed so rows can point at each other. In 5eedTT00-..., TT is the table:
-- 01 principal, 02 identity, 03 group, 04 resource, 05 model approval, 06 label
-- mapping, 07 rule, 08 policy, 09 policy scope, 0a Connect source, 0b apply,
-- 0c approval, 0d interaction, 0e decision.

-- People are the realm's three users. The agents are Northwind's intake agent and
-- the two vendor agents the hook and Connect scenes meet.
INSERT INTO registry.principal (id, type, key, display_name, source, status, owner_id, created_at, updated_at)
VALUES
  ('5eed0100-0000-4000-8000-000000000001', 'person', 'maya.chen', 'Maya Chen', 'seeded', 'active', NULL, now(), now()),
  ('5eed0100-0000-4000-8000-000000000002', 'person', 'jordan.blake', 'Jordan Blake', 'seeded', 'active', NULL, now(), now()),
  ('5eed0100-0000-4000-8000-000000000003', 'person', 'priya.nair', 'Priya Nair', 'seeded', 'active', NULL, now(), now()),
  ('5eed0100-0000-4000-8000-000000000004', 'agent', 'intake-agent', 'Intake agent', 'seeded', 'active',
   '5eed0100-0000-4000-8000-000000000001', now(), now()),
  ('5eed0100-0000-4000-8000-000000000005', 'vendor_agent', 'applicant-helper', 'Applicant helper', 'seeded', 'active',
   '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0100-0000-4000-8000-000000000006', 'vendor_agent', 'm365-copilot', 'Microsoft 365 Copilot', 'seeded', 'active',
   NULL, now(), now());

-- The subjects are the fixed user ids in config/keycloak/auro-realm.json, which the
-- DAE realm keeps. The issuer is the environment's: DAE and tests set
-- auro.seed_issuer, and a laptop falls back to the local Keycloak.
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
SELECT id::uuid, principal_id::uuid,
       coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
       subject, 'oidc', 'seeded', now()
FROM (VALUES
  ('5eed0200-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000001'),
  ('5eed0200-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),
  ('5eed0200-0000-4000-8000-000000000003', '5eed0100-0000-4000-8000-000000000003', 'a0000000-0000-4000-8000-000000000003')
) AS people (id, principal_id, subject);

-- One group per realm role. The mappings turn the role a sign-in carries into the
-- group, so a seeded person who signs in meets their own groups.
INSERT INTO registry."group" (id, key, display_name, source, status, created_at, updated_at)
VALUES
  ('5eed0300-0000-4000-8000-000000000001', 'administrators', 'Administrators', 'seeded', 'active', now(), now()),
  ('5eed0300-0000-4000-8000-000000000002', 'finance-leads', 'Finance leads', 'seeded', 'active', now(), now()),
  ('5eed0300-0000-4000-8000-000000000003', 'auditors', 'Auditors', 'seeded', 'active', now(), now());

INSERT INTO registry.group_mapping (group_id, issuer, claim_value)
SELECT group_id::uuid,
       coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
       claim_value
FROM (VALUES
  ('5eed0300-0000-4000-8000-000000000001', 'admin'),
  ('5eed0300-0000-4000-8000-000000000002', 'approver'),
  ('5eed0300-0000-4000-8000-000000000003', 'auditor')
) AS mappings (group_id, claim_value);

INSERT INTO registry.group_member (group_id, principal_id, source, seen_at)
VALUES
  ('5eed0300-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000001', 'seeded', now()),
  ('5eed0300-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000002', 'seeded', now()),
  ('5eed0300-0000-4000-8000-000000000003', '5eed0100-0000-4000-8000-000000000003', 'seeded', now());

-- Model X is approved for internal data only, and Model Y, hosted in Canada, for
-- personal information too. The applicant files are the data source scene 1 reads,
-- and the case system is what scene 4 writes to.
INSERT INTO registry.resource (id, type, key, display_name, source, status, data_classes, residency, owner_id, created_at, updated_at)
VALUES
  ('5eed0400-0000-4000-8000-000000000001', 'model', 'model-x', 'Model X', 'seeded', 'active', '{}', 'US',
   '5eed0100-0000-4000-8000-000000000001', now(), now()),
  ('5eed0400-0000-4000-8000-000000000002', 'model', 'model-y', 'Model Y', 'seeded', 'active', '{}', 'CA',
   '5eed0100-0000-4000-8000-000000000001', now(), now()),
  ('5eed0400-0000-4000-8000-000000000003', 'data_source', 'applicant-files', 'Applicant files', 'seeded', 'active', '{pii}', 'CA',
   '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000004', 'system', 'case-system', 'Case system', 'seeded', 'active', '{pii,internal}', 'CA',
   '5eed0100-0000-4000-8000-000000000002', now(), now());

INSERT INTO registry.model (resource_id, family, provider, kind, deployment_kind, region)
VALUES
  ('5eed0400-0000-4000-8000-000000000001', 'gpt-4o', 'openai', 'frontier_api', 'api', 'us'),
  ('5eed0400-0000-4000-8000-000000000002', 'gpt-4o', 'azure-openai', 'frontier_api', 'azure', 'canadacentral');

INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, owner_id, review_by, effective_from)
VALUES
  ('5eed0500-0000-4000-8000-000000000001', '5eed0400-0000-4000-8000-000000000001', 'approved', '{internal,public}',
   '5eed0100-0000-4000-8000-000000000001', current_date + 180, now()),
  ('5eed0500-0000-4000-8000-000000000002', '5eed0400-0000-4000-8000-000000000002', 'approved', '{internal,public,pii}',
   '5eed0100-0000-4000-8000-000000000001', current_date + 180, now());

-- The tenant and label ids are made up. The demo tenant's own go in its policy repo.
INSERT INTO registry.label_mapping (id, vendor, account_ref, external_id, data_class)
VALUES
  ('5eed0600-0000-4000-8000-000000000001', 'microsoft', 'northwind-tenant', 'label-public', 'public'),
  ('5eed0600-0000-4000-8000-000000000002', 'microsoft', 'northwind-tenant', 'label-general', 'internal'),
  ('5eed0600-0000-4000-8000-000000000003', 'microsoft', 'northwind-tenant', 'label-applicant-confidential', 'pii');

-- The Privacy Act starter, one rule per scene. The engine is Cedar (ADR-029), but the
-- YAML syntax is still open, so the conditions are placeholders in the shape the repo
-- will hold.
INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status, created_at, updated_at)
SELECT id::uuid, key, 'auro_default', action::vocab.action, effect::vocab.effect, condition, description,
       encode(sha256(convert_to(condition, 'UTF8')), 'hex'), 'active', now(), now()
FROM (VALUES
  ('5eed0700-0000-4000-8000-000000000001', 'model-approval', 'invoke', 'deny',
   'not (request.data_classes <= resource.approval.allowed_data_classes)',
   'A model may only receive the data classes its current approval allows.'),
  ('5eed0700-0000-4000-8000-000000000002', 'pii-to-approved-model', 'invoke', 'route',
   '''pii'' in request.data_classes and ''pii'' not in resource.approval.allowed_data_classes',
   'Personal information goes to a model approved for it and hosted in Canada.'),
  ('5eed0700-0000-4000-8000-000000000003', 'no-pii-export-by-vendor-agents', 'export', 'deny',
   'actor.type == ''vendor_agent'' and ''pii'' in request.data_classes',
   'A vendor agent may not send personal information outside the agency.'),
  ('5eed0700-0000-4000-8000-000000000004', 'no-pii-reads-by-vendor-agents', 'read', 'deny',
   'actor.type == ''vendor_agent'' and ''pii'' in resource.data_classes',
   'A vendor agent should not read data sources that hold personal information.'),
  ('5eed0700-0000-4000-8000-000000000005', 'case-writes-need-approval', 'write', 'require_approval',
   'resource.key == ''case-system''',
   'Writes to the case system need a Finance lead''s approval.')
) AS rules (id, key, action, effect, condition, description);

INSERT INTO registry.policy (id, key, name, origin, base_version, version, maps_to, status, content_hash, created_at, updated_at)
VALUES
  ('5eed0800-0000-4000-8000-000000000001', 'privacy-act-starter', 'Privacy Act starter', 'auro_default', '0.1.0', '0.1.0',
   '{Privacy Act}', 'active', encode(sha256(convert_to('privacy-act-starter 0.1.0', 'UTF8')), 'hex'), now(), now());

INSERT INTO registry.policy_rule (policy_id, rule_id, position)
SELECT '5eed0800-0000-4000-8000-000000000001', id, row_number() OVER (ORDER BY id)
FROM registry.rule;

-- The starter governs agents, Northwind's own and vendors'.
INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_value)
VALUES
  ('5eed0900-0000-4000-8000-000000000001', '5eed0800-0000-4000-8000-000000000001', 'principal_type', 'agent'),
  ('5eed0900-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000001', 'principal_type', 'vendor_agent');

-- One source per feed of the made-up tenant, switched off, so nothing tries to
-- sync a tenant that doesn't exist.
INSERT INTO connect.source (id, vendor, kind, account_ref, enabled, created_at, updated_at)
VALUES
  ('5eed0a00-0000-4000-8000-000000000001', 'microsoft', 'interaction_export', 'northwind-tenant', false, now(), now()),
  ('5eed0a00-0000-4000-8000-000000000002', 'microsoft', 'audit', 'northwind-tenant', false, now(), now()),
  ('5eed0a00-0000-4000-8000-000000000003', 'microsoft', 'labels', 'northwind-tenant', false, now(), now()),
  ('5eed0a00-0000-4000-8000-000000000004', 'microsoft', 'inventory', 'northwind-tenant', false, now(), now());

-- The ruleset every seeded decision was made under.
INSERT INTO registry.apply (id, ref, commit_sha, repo, applied_by_id, started_at, finished_at, status, summary)
VALUES
  ('5eed0b00-0000-4000-8000-000000000001', 'refs/heads/main', '5eed000000000000000000000000000000000000',
   'northwind/policy', '5eed0100-0000-4000-8000-000000000001', now(), now(), 'applied', '{"rules": 5, "policies": 1}');

-- Scene 4: the intake agent's write to the case system waits for a Finance lead.
INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, resource_id, rule_id, policy_id,
                                apply_id, pending_decision_id, created_at, updated_at)
VALUES
  ('5eed0c00-0000-4000-8000-000000000001', 'pending', now(), now() + interval '1 day',
   '5eed0100-0000-4000-8000-000000000004', 'write', '5eed0400-0000-4000-8000-000000000004',
   '5eed0700-0000-4000-8000-000000000005', '5eed0800-0000-4000-8000-000000000001',
   '5eed0b00-0000-4000-8000-000000000001', '5eed0e00-0000-4000-8000-000000000005', now(), now());

INSERT INTO approvals.approver (approval_id, principal_id, added_at)
VALUES ('5eed0c00-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000002', now());

-- Scene 1: Copilot read an applicant file for Maya, and the audit record confirmed it.
INSERT INTO connect.interaction (id, vendor, account_ref, thread_ref, message_ref, agent_id, person_id, occurred_at,
                                 status, match_method, items, provisional_decision_id, confirmed_decision_id,
                                 first_seen_at, confirmed_at, updated_at)
VALUES
  ('5eed0d00-0000-4000-8000-000000000001', 'microsoft', 'northwind-tenant', 'thread-0001', 'message-0001',
   '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001', now() - interval '2 hours',
   'confirmed', 'ids',
   '[{"ref": "applicant-file-0001", "resource_id": "5eed0400-0000-4000-8000-000000000003", "label_at_check": "label-applicant-confidential"}]',
   '5eed0e00-0000-4000-8000-000000000001', '5eed0e00-0000-4000-8000-000000000004',
   now() - interval '2 hours', now() - interval '30 minutes', now());

-- The decisions, oldest first so seq follows time. Each is stamped some minutes ago
-- but never before this UTC month began, so it lands in this month's partition. The
-- log refuses updates, so every link is written with its row.
INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, on_behalf_of_id, identification, action,
                                resource_id, routed_to_id, data_classes, result, reason, winning_rule_id,
                                winning_policy_id, matched, apply_id, approval_id, supersedes_id, interaction_id,
                                refs, findings)
VALUES
  -- Scene 1: Copilot reads an applicant file for Maya, flagged until the audit record arrives.
  ('5eed0e00-0000-4000-8000-000000000001', nextval('decisions.decision_seq'),
   greatest(now() - interval '120 minutes', date_trunc('month', now(), 'UTC')),
   'connect', 'observation', '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001',
   'observed', 'read', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Flagged by no-pii-reads-by-vendor-agents in the Privacy Act starter: a vendor agent read a data source that holds personal information. Provisional until the audit record arrives.',
   '5eed0700-0000-4000-8000-000000000004', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000004", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, '5eed0d00-0000-4000-8000-000000000001',
   '{"thread_id": "thread-0001", "message_id": "message-0001"}',
   '{"label_ids": ["label-applicant-confidential"], "provisional": true}'),
  -- Scene 2: the Applicant helper, acting for Jordan, is stopped from emailing an applicant file.
  ('5eed0e00-0000-4000-8000-000000000002', nextval('decisions.decision_seq'),
   greatest(now() - interval '90 minutes', date_trunc('month', now(), 'UTC')),
   'hook', 'decision', '5eed0100-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002',
   'asserted', 'export', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Blocked by no-pii-export-by-vendor-agents in the Privacy Act starter: a vendor agent may not send personal information outside the agency.',
   '5eed0700-0000-4000-8000-000000000003', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000003", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, NULL,
   '{"correlation_id": "correlation-0001", "conversation_id": "conversation-0001"}',
   '{"recipient_domains": ["example.com"], "label_ids": ["label-applicant-confidential"]}'),
  -- Scene 3: the intake agent asks Model X about an applicant, and the route rule sends it to Model Y.
  ('5eed0e00-0000-4000-8000-000000000003', nextval('decisions.decision_seq'),
   greatest(now() - interval '60 minutes', date_trunc('month', now(), 'UTC')),
   'gateway', 'decision', '5eed0100-0000-4000-8000-000000000004', NULL,
   'signed', 'invoke', '5eed0400-0000-4000-8000-000000000001', '5eed0400-0000-4000-8000-000000000002', '{pii}', 'allow',
   'Routed by pii-to-approved-model in the Privacy Act starter: personal information went to Model Y, which is approved for it.',
   '5eed0700-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000002", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "route"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, NULL, '{}', '{}'),
  -- Scene 1 again: the audit record confirms the flag, superseding the first row.
  ('5eed0e00-0000-4000-8000-000000000004', nextval('decisions.decision_seq'),
   greatest(now() - interval '30 minutes', date_trunc('month', now(), 'UTC')),
   'connect', 'observation', '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001',
   'observed', 'read', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Confirmed by the audit record: no-pii-reads-by-vendor-agents in the Privacy Act starter flags a vendor agent reading a data source that holds personal information.',
   '5eed0700-0000-4000-8000-000000000004', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000004", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, '5eed0e00-0000-4000-8000-000000000001',
   '5eed0d00-0000-4000-8000-000000000001',
   '{"thread_id": "thread-0001", "message_id": "message-0001"}',
   '{"label_ids": ["label-applicant-confidential"], "provisional": false}'),
  -- Scene 4: the pending decision behind the approval above.
  ('5eed0e00-0000-4000-8000-000000000005', nextval('decisions.decision_seq'),
   greatest(now() - interval '15 minutes', date_trunc('month', now(), 'UTC')),
   'gateway', 'decision', '5eed0100-0000-4000-8000-000000000004', NULL,
   'signed', 'write', '5eed0400-0000-4000-8000-000000000004', NULL, '{pii}', 'pending',
   'Waiting for approval under case-writes-need-approval in the Privacy Act starter: writes to the case system need a Finance lead.',
   '5eed0700-0000-4000-8000-000000000005', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000005", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "require_approval"}]',
   '5eed0b00-0000-4000-8000-000000000001', '5eed0c00-0000-4000-8000-000000000001', NULL, NULL, '{}', '{}');
