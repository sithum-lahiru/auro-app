-- The fictional Northwind Housing Agency (AURO-67), for laptops, tests and the DAE
-- demo. Nothing here is real. It runs as auro_migrate in one transaction after the
-- migrations: make db-reset pipes it to psql, and tests run it through dbtest.Seed.
-- The rows follow the demo scenes in docs/data-model.md. Every source is 'seeded',
-- and every origin 'auro_default' but northwind-access and its rules, which are
-- Northwind's own, 'custom'. When `auro apply` exists, the declared objects
-- move to a Northwind policy repo and this file keeps only the observed rows.
--
-- Ids are fixed so rows can point at each other. In 5eedTT00-..., TT is the table:
-- 01 principal, 02 identity, 03 group, 04 resource, 05 model approval, 06 label
-- mapping, 07 rule, 08 policy, 09 policy scope, 0a Connect source, 0b apply,
-- 0c approval, 0d interaction, 0e decision, 0f evidence pack. Rows built from the
-- auro.seed_microsoft_* settings take random ids, since nothing points at them.

-- The seed's clock (AURO-63). Every time below is read from it, so tests can set
-- auro.seed_now to seed on a fixed date. Nothing else sets it, so it's now(). The
-- function lives in this session's temporary schema and goes when the seed ends.
CREATE FUNCTION pg_temp.seed_now() RETURNS timestamptz LANGUAGE sql STABLE AS $$
  SELECT coalesce(nullif(current_setting('auro.seed_now', true), '')::timestamptz, now())
$$;

-- People are the realm's six users. Sam, Lena and Arjun have no role and no group,
-- so they approve nothing (AURO-185). The agents are Northwind's intake agent and
-- the two vendor agents the hook and Connect scenes meet.
INSERT INTO registry.principal (id, type, key, display_name, source, status, owner_id, created_at, updated_at)
VALUES
  ('5eed0100-0000-4000-8000-000000000001', 'person', 'maya.chen', 'Maya Chen', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000002', 'person', 'jordan.blake', 'Jordan Blake', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000003', 'person', 'priya.nair', 'Priya Nair', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000004', 'agent', 'intake-agent', 'Intake agent', 'seeded', 'active',
   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000005', 'vendor_agent', 'applicant-helper', 'Applicant helper', 'seeded', 'active',
   '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000006', 'vendor_agent', 'm365-copilot', 'Microsoft 365 Copilot', 'seeded', 'active',
   NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000008', 'person', 'sam.okafor', 'Sam Okafor', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-000000000009', 'person', 'lena.ortiz', 'Lena Ortiz', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0100-0000-4000-8000-00000000000a', 'person', 'arjun.mehta', 'Arjun Mehta', 'seeded', 'active', NULL, pg_temp.seed_now(), pg_temp.seed_now());

-- The subjects are the fixed user ids in config/keycloak/auro-realm.json, which the
-- DAE realm keeps. The issuer is the environment's: DAE and tests set
-- auro.seed_issuer, and a laptop falls back to the local Keycloak.
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
SELECT id::uuid, principal_id::uuid,
       coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
       subject, 'oidc', 'seeded', pg_temp.seed_now()
FROM (VALUES
  ('5eed0200-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000001'),
  ('5eed0200-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),
  ('5eed0200-0000-4000-8000-000000000003', '5eed0100-0000-4000-8000-000000000003', 'a0000000-0000-4000-8000-000000000003'),
  ('5eed0200-0000-4000-8000-000000000008', '5eed0100-0000-4000-8000-000000000008', 'a0000000-0000-4000-8000-000000000004'),
  ('5eed0200-0000-4000-8000-000000000009', '5eed0100-0000-4000-8000-000000000009', 'a0000000-0000-4000-8000-000000000005'),
  ('5eed0200-0000-4000-8000-00000000000a', '5eed0100-0000-4000-8000-00000000000a', 'a0000000-0000-4000-8000-000000000006')
) AS people (id, principal_id, subject);

-- Microsoft 365 Copilot as Connect names it (AURO-76). It's a vendor's identity,
-- but the seed declares it, so it isn't observed.
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
VALUES ('5eed0200-0000-4000-8000-000000000004', '5eed0100-0000-4000-8000-000000000006',
        'urn:auro:microsoft:copilot', 'microsoft-365-copilot', 'vendor', 'seeded', pg_temp.seed_now());

-- Northwind's people as the demo tenant's Entra knows them (AURO-76).
-- auro.seed_microsoft_tenant names the tenant, and auro.seed_microsoft_people
-- pairs each person key with an object id, as maya.chen=<object id>,... Neither
-- is in the repo, and without both nothing is added. A key that names no seeded
-- person fails the seed, which names the key and never an object id.
DO $$
DECLARE
  tenant text := nullif(current_setting('auro.seed_microsoft_tenant', true), '');
  people text := nullif(current_setting('auro.seed_microsoft_people', true), '');
  pair text;
  person_key text;
  object_id text;
  person uuid;
  n int := 0;
BEGIN
  IF tenant IS NULL OR people IS NULL THEN
    RETURN;
  END IF;
  FOREACH pair IN ARRAY string_to_array(people, ',') LOOP
    CONTINUE WHEN btrim(pair) = ''; -- a trailing or doubled comma
    n := n + 1;
    person_key := btrim(split_part(pair, '=', 1));
    object_id := btrim(split_part(pair, '=', 2));
    SELECT id INTO person FROM registry.principal WHERE key = person_key AND type = 'person';
    -- A key missing or swapped would put the object id here, so only a key's shape is echoed.
    IF person IS NULL AND person_key ~ '^[a-z]+(\.[a-z]+)*$' THEN
      RAISE EXCEPTION 'auro.seed_microsoft_people names %, which is no seeded person', person_key;
    ELSIF person IS NULL THEN
      RAISE EXCEPTION 'auro.seed_microsoft_people pair % has no seeded person key before its =', n;
    END IF;
    IF object_id = '' THEN
      RAISE EXCEPTION 'auro.seed_microsoft_people gives % no object id', person_key;
    END IF;
    -- Postgres's own error would print the key, the tenant and the object id.
    BEGIN
      INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
      VALUES (gen_random_uuid(), person, 'https://login.microsoftonline.com/' || tenant || '/v2.0', object_id,
              'oidc', 'seeded', pg_temp.seed_now());
    EXCEPTION WHEN unique_violation THEN
      RAISE EXCEPTION 'auro.seed_microsoft_people gives % an object id that already has an identity', person_key;
    END;
  END LOOP;
END
$$;

-- An agent is named by its token's client, the claim the deployment's
-- AGENTGATEWAY_AGENT_CLAIM names: azp, for Keycloak and Entra (AURO-8). The intake
-- agent's subject is its realm client, under the same issuer. The Applicant helper
-- has no realm client, so on a laptop only a test token names it. UAT sets
-- auro.seed_intake_agent_client_id to the intake agent app's client ID, and
-- auro.seed_applicant_helper_client_id to the Applicant helper's connector app's,
-- because an Entra token carries those instead. 5eed0200-...0004 is left for
-- Microsoft 365 Copilot's identity (AURO-76).
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
VALUES
  ('5eed0200-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000004',
   coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
   coalesce(nullif(current_setting('auro.seed_intake_agent_client_id', true), ''), 'intake-agent'),
   'oidc', 'seeded', pg_temp.seed_now()),
  ('5eed0200-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000005',
   coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
   coalesce(nullif(current_setting('auro.seed_applicant_helper_client_id', true), ''), 'applicant-helper'),
   'oidc', 'seeded', pg_temp.seed_now());

-- One group per realm role. The mappings turn the role a sign-in carries into the
-- group, so a seeded person who signs in meets their own groups.
INSERT INTO registry."group" (id, key, display_name, source, status, created_at, updated_at)
VALUES
  ('5eed0300-0000-4000-8000-000000000001', 'administrators', 'Administrators', 'seeded', 'active', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0300-0000-4000-8000-000000000002', 'finance-leads', 'Finance leads', 'seeded', 'active', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0300-0000-4000-8000-000000000003', 'auditors', 'Auditors', 'seeded', 'active', pg_temp.seed_now(), pg_temp.seed_now());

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
  ('5eed0300-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000001', 'seeded', pg_temp.seed_now()),
  ('5eed0300-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000002', 'seeded', pg_temp.seed_now()),
  ('5eed0300-0000-4000-8000-000000000003', '5eed0100-0000-4000-8000-000000000003', 'seeded', pg_temp.seed_now());

-- Model X is approved for internal data only, and Model Y, hosted in Canada East,
-- for personal information too. Model C is Claude, in the US, approved for
-- internal data only, like Model X (ADR-036, AURO-210). Model E, in the US, is
-- approved for personal information, so pii-stays-in-canada has a case to deny:
-- the route moves every other model's personal information to Model Y first
-- (AURO-44). The gateway has no target for Model E, so nothing calls it.
-- The applicant files are the data source scene 1 reads, and the case system is
-- what scene 4 writes to.
-- The applicant files sit in the case system, held only for assessing
-- applications, and so do its three tools, with the system's data classes. The
-- case-tool grants name search-cases and update-case one by one, so a tool added
-- later is closed until a grant names it. The case decisions sit there too, held
-- for no one purpose.
-- Northwind names no contractual requirements, so every coverage is empty, never
-- null. 5eed0400-...0005 to 0008 are left for what Connect reads in Microsoft 365
-- (AURO-76).
INSERT INTO registry.resource (id, type, key, display_name, source, status, system_id, data_classes, residency, coverage,
                               attributes, owner_id, created_at, updated_at)
VALUES
  ('5eed0400-0000-4000-8000-000000000001', 'model', 'model-x', 'Model X', 'seeded', 'active', NULL, '{}', 'US', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000002', 'model', 'model-y', 'Model Y', 'seeded', 'active', NULL, '{}', 'CA', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-00000000000f', 'model', 'model-c', 'Model C', 'seeded', 'active', NULL, '{}', 'US', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000010', 'model', 'model-e', 'Model E', 'seeded', 'active', NULL, '{}', 'US', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000003', 'data_source', 'applicant-files', 'Applicant files', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii}', 'CA', '{}',
   '{"purposes": ["application_assessment"]}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000004', 'system', 'case-system', 'Case system', 'seeded', 'active', NULL, '{pii,internal}', 'CA', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000009', 'tool', 'case-system.search-cases', 'Search cases', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-00000000000a', 'tool', 'case-system.update-case', 'Update a case', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-00000000000b', 'tool', 'case-system.send-case-file', 'Send a case file', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-00000000000c', 'data_source', 'case-decisions', 'Case decisions', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now());

-- HR payroll, a system of its own with one data source, which no agent may read.
-- No rule names it: an agent has no permit to read a data source, and a vendor
-- agent is denied one that holds personal information, even for a Finance lead.
INSERT INTO registry.resource (id, type, key, display_name, source, status, system_id, data_classes, residency, coverage,
                               attributes, owner_id, created_at, updated_at)
VALUES
  ('5eed0400-0000-4000-8000-00000000000d', 'system', 'hr-payroll', 'HR payroll', 'seeded', 'active', NULL, '{pii,internal}', 'CA', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-00000000000e', 'data_source', 'payroll', 'Payroll', 'seeded', 'active',
   '5eed0400-0000-4000-8000-00000000000d', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now());

-- Scene 4 and the demo's beats call the case system's tools over MCP, through the
-- gateway's route. The connector is the route's target name, and each tool_name is
-- what the case system's tools/list offers (AURO-114, AURO-117).
INSERT INTO registry.tool (resource_id, connector, tool_name)
VALUES
  ('5eed0400-0000-4000-8000-000000000009', 'case-system', 'search_cases'),
  ('5eed0400-0000-4000-8000-00000000000a', 'case-system', 'update_case'),
  ('5eed0400-0000-4000-8000-00000000000b', 'case-system', 'send_case_file');

-- What Connect reads in Microsoft 365 (AURO-76): one system, and data sources in
-- it, since D-002's loader refuses a data source that belongs to no system. The
-- policy library holds internal files. The SharePoint and OneDrive catch-alls
-- declare no class, so a file's own labels decide. Each has a residency and a
-- coverage, empty since Northwind names no contractual requirements, because
-- the Authorizer refuses a ruleset with a resource that lacks either (AURO-19).
INSERT INTO registry.resource (id, type, key, display_name, source, status, data_classes, residency, coverage, system_id,
                               owner_id, created_at, updated_at)
VALUES
  ('5eed0400-0000-4000-8000-000000000005', 'system', 'northwind-m365', 'Northwind Microsoft 365', 'seeded', 'active', '{}', 'CA', '{}', NULL,
   '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000006', 'data_source', 'policy-library', 'Staff policies library', 'seeded', 'active', '{internal}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000007', 'data_source', 'northwind-sharepoint', 'Northwind SharePoint', 'seeded', 'active', '{}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0400-0000-4000-8000-000000000008', 'data_source', 'northwind-onedrive', 'Northwind OneDrive', 'seeded', 'active', '{}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now(), pg_temp.seed_now());

INSERT INTO registry.model (resource_id, family, provider, kind, deployment_kind, region)
VALUES
  ('5eed0400-0000-4000-8000-000000000001', 'gpt-4o', 'openai', 'frontier_api', 'api', 'us'),
  ('5eed0400-0000-4000-8000-000000000002', 'gpt-4o', 'azure-openai', 'frontier_api', 'azure', 'canadaeast'),
  ('5eed0400-0000-4000-8000-000000000010', 'gpt-4o', 'openai', 'frontier_api', 'api', 'us');

-- Model C names its version: the id the gateway sends Anthropic.
INSERT INTO registry.model (resource_id, family, provider, version, kind, deployment_kind, region)
VALUES ('5eed0400-0000-4000-8000-00000000000f', 'claude-sonnet-5.5', 'anthropic',
        'claude-sonnet-5-5', 'frontier_api', 'api', 'us');

INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, owner_id, review_by, effective_from)
VALUES
  ('5eed0500-0000-4000-8000-000000000001', '5eed0400-0000-4000-8000-000000000001', 'approved', '{internal,public}',
   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now()::date + 180, pg_temp.seed_now()),
  ('5eed0500-0000-4000-8000-000000000002', '5eed0400-0000-4000-8000-000000000002', 'approved', '{internal,public,pii}',
   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now()::date + 180, pg_temp.seed_now()),
  ('5eed0500-0000-4000-8000-000000000003', '5eed0400-0000-4000-8000-00000000000f', 'approved', '{internal,public}',
   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now()::date + 180, pg_temp.seed_now()),
  ('5eed0500-0000-4000-8000-000000000004', '5eed0400-0000-4000-8000-000000000010', 'approved', '{internal,public,pii}',
   '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now()::date + 180, pg_temp.seed_now());

-- The tenant and label ids are made up. The demo tenant's own go in its policy repo.
INSERT INTO registry.label_mapping (id, vendor, account_ref, external_id, data_class)
VALUES
  ('5eed0600-0000-4000-8000-000000000001', 'microsoft', 'northwind-tenant', 'label-public', 'public'),
  ('5eed0600-0000-4000-8000-000000000002', 'microsoft', 'northwind-tenant', 'label-general', 'internal'),
  ('5eed0600-0000-4000-8000-000000000003', 'microsoft', 'northwind-tenant', 'label-applicant-confidential', 'pii');

-- The demo tenant's own labels (AURO-76), from auro.seed_microsoft_tenant and
-- auro.seed_microsoft_labels, a list of <label id>=<data class> pairs. Without
-- both nothing is added. An unknown data class or a label mapped twice fails
-- the seed, and the error names neither the tenant nor a label id.
DO $$
DECLARE
  tenant text := nullif(current_setting('auro.seed_microsoft_tenant', true), '');
  labels text := nullif(current_setting('auro.seed_microsoft_labels', true), '');
  pair text;
  data_class text;
  n int := 0;
BEGIN
  IF tenant IS NULL OR labels IS NULL THEN
    RETURN;
  END IF;
  FOREACH pair IN ARRAY string_to_array(labels, ',') LOOP
    CONTINUE WHEN btrim(pair) = ''; -- a trailing or doubled comma
    n := n + 1;
    data_class := btrim(split_part(pair, '=', 2));
    IF btrim(split_part(pair, '=', 1)) = '' THEN
      RAISE EXCEPTION 'auro.seed_microsoft_labels pair % has no label id', n;
    END IF;
    BEGIN
      INSERT INTO registry.label_mapping (id, vendor, account_ref, external_id, data_class)
      VALUES (gen_random_uuid(), 'microsoft', tenant, btrim(split_part(pair, '=', 1)), data_class::vocab.data_class);
    EXCEPTION
      -- A swapped pair would put the label id here, so only a data class's shape is echoed.
      WHEN invalid_text_representation THEN
        IF data_class ~ '^[a-z_]+$' THEN
          RAISE EXCEPTION 'auro.seed_microsoft_labels pair % gives the data class "%", which isn''t one', n, data_class;
        END IF;
        RAISE EXCEPTION 'auro.seed_microsoft_labels pair % has no data class after its =', n;
      WHEN unique_violation THEN
        RAISE EXCEPTION 'auro.seed_microsoft_labels maps one label id twice, or one the seed already maps';
    END;
  END LOOP;
END
$$;

-- Three policies: the Privacy Act starter and Approved models, Auro's defaults,
-- and Northwind's own access rules. Each condition is one rule file, copied from
-- packs/rules/ or demo/northwind/policy/rules/ less its comment lines, its @id the
-- rule's key and its @rule the description. A unit test fails if a copy differs
-- from its file.
INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status, created_at, updated_at)
SELECT id::uuid, key, origin, action::vocab.action, effect::vocab.effect, condition, description,
       encode(sha256(convert_to(condition, 'UTF8')), 'hex'), 'active', pg_temp.seed_now(), pg_temp.seed_now()
FROM (VALUES
  ('5eed0700-0000-4000-8000-000000000006', 'vendor-agents-act-for-a-person', 'auro_default', NULL, 'deny',
   $cedar$@id("vendor-agents-act-for-a-person")
@rule("A vendor agent acts only for a person.")
forbid (principal is vendor_agent, action, resource)
unless { context.delegated };$cedar$,
   'A vendor agent acts only for a person.'),
  ('5eed0700-0000-4000-8000-000000000003', 'no-pii-export-by-vendor-agents', 'auro_default', 'export', 'deny',
   $cedar$@id("no-pii-export-by-vendor-agents")
@rule("A vendor agent may not send personal information outside the agency.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source)
when { context.data_classes.contains(data_class::"pii") };$cedar$,
   'A vendor agent may not send personal information outside the agency.'),
  ('5eed0700-0000-4000-8000-000000000004', 'no-pii-reads-by-vendor-agents', 'auro_default', 'read', 'deny',
   $cedar$@id("no-pii-reads-by-vendor-agents")
@rule("A vendor agent should not read data sources that hold personal information.")
forbid (principal is vendor_agent, action == Action::"read", resource is data_source)
when {
  resource.data_classes.contains(data_class::"pii") ||
  context.data_classes.contains(data_class::"pii")
};$cedar$,
   'A vendor agent should not read data sources that hold personal information.'),
  ('5eed0700-0000-4000-8000-000000000007', 'reads-only-for-a-held-purpose', 'auro_default', 'read', 'deny',
   $cedar$@id("reads-only-for-a-held-purpose")
@rule("A data source is read only for a purpose it is held for.")
forbid (principal, action == Action::"read", resource is data_source)
when {
  (principal is agent || principal is vendor_agent) &&
  context.purpose != "" &&
  !resource.purposes.isEmpty() &&
  !resource.purposes.contains(context.purpose)
};$cedar$,
   'A data source is read only for a purpose it is held for.'),
  ('5eed0700-0000-4000-8000-000000000005', 'case-writes-need-approval', 'custom', 'write', 'require_approval',
   $cedar$@id("case-writes-need-approval")
@rule("An agent's writes to the case system need a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system")
when { principal is agent || principal is vendor_agent }
unless { context.approved };$cedar$,
   'An agent''s writes to the case system need a Finance lead''s approval.'),
  ('5eed0700-0000-4000-8000-00000000000f', 'case-updates-need-approval', 'custom', 'call', 'require_approval',
   $cedar$@id("case-updates-need-approval")
@rule("Updating a case needs a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"call", resource == tool::"case-system.update-case")
when { principal is agent || principal is vendor_agent }
unless { context.approved };$cedar$,
   'Updating a case needs a Finance lead''s approval.'),
  ('5eed0700-0000-4000-8000-000000000002', 'pii-to-approved-model', 'custom', 'invoke', 'route',
   $cedar$@id("pii-to-approved-model")
@rule("Personal information goes to a model approved for it.")
@outcome("route")
@route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  !resource.allowed_data_classes.contains(data_class::"pii")
};$cedar$,
   'Personal information goes to a model approved for it.'),
  ('5eed0700-0000-4000-8000-000000000001', 'model-approval', 'auro_default', 'invoke', 'deny',
   $cedar$@id("model-approval")
@rule("A model takes traffic only while it is approved, and only the data classes its approval allows.")
forbid (principal, action == Action::"invoke", resource is model)
unless {
  resource.approval == "approved" &&
  resource.allowed_data_classes.containsAll(context.data_classes)
};$cedar$,
   'A model takes traffic only while it is approved, and only the data classes its approval allows.'),
  ('5eed0700-0000-4000-8000-000000000008', 'intake-agent-uses-models', 'custom', 'invoke', 'allow',
   $cedar$@id("intake-agent-uses-models")
@rule("The intake agent may call any model.")
permit (principal == agent::"intake-agent", action == Action::"invoke", resource is model);$cedar$,
   'The intake agent may call any model.'),
  ('5eed0700-0000-4000-8000-000000000009', 'intake-agent-writes-cases', 'custom', 'write', 'allow',
   $cedar$@id("intake-agent-writes-cases")
@rule("The intake agent may write to the case system.")
permit (principal == agent::"intake-agent", action == Action::"write", resource == system::"case-system");$cedar$,
   'The intake agent may write to the case system.'),
  ('5eed0700-0000-4000-8000-00000000000a', 'staff-use-models', 'custom', 'invoke', 'allow',
   $cedar$@id("staff-use-models")
@rule("Northwind staff may call any model.")
permit (principal is person, action == Action::"invoke", resource is model);$cedar$,
   'Northwind staff may call any model.'),
  ('5eed0700-0000-4000-8000-00000000000b', 'finance-reads', 'custom', 'read', 'allow',
   $cedar$@id("finance-reads")
@rule("Finance leads may read any data source.")
permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);$cedar$,
   'Finance leads may read any data source.'),
  ('5eed0700-0000-4000-8000-00000000000c', 'vendor-agents-read-for-a-person', 'custom', 'read', 'allow',
   $cedar$@id("vendor-agents-read-for-a-person")
@rule("A vendor agent may read data sources for the person it acts for; that person's own access still decides.")
permit (principal is vendor_agent, action == Action::"read", resource is data_source);$cedar$,
   'A vendor agent may read data sources for the person it acts for; that person''s own access still decides.'),
  ('5eed0700-0000-4000-8000-00000000000d', 'staff-read-public-and-internal', 'custom', 'read', 'allow',
   $cedar$@id("staff-read-public-and-internal")
@rule("Northwind staff may read data sources that hold only public or internal data.")
permit (principal is person, action == Action::"read", resource is data_source)
when {
  [data_class::"public", data_class::"internal"].containsAll(resource.data_classes) &&
  [data_class::"public", data_class::"internal"].containsAll(context.data_classes)
};$cedar$,
   'Northwind staff may read data sources that hold only public or internal data.'),
  ('5eed0700-0000-4000-8000-00000000000e', 'pii-stays-in-canada', 'auro_default', 'invoke', 'deny',
   $cedar$@id("pii-stays-in-canada")
@rule("Personal information goes only to models hosted in Canada.")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  resource.residency != "CA"
};$cedar$,
   'Personal information goes only to models hosted in Canada.'),
  ('5eed0700-0000-4000-8000-000000000010', 'intake-agent-uses-case-tools', 'custom', 'call', 'allow',
   $cedar$@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$,
   'The intake agent may call the case system''s tools.'),
  ('5eed0700-0000-4000-8000-000000000011', 'applicant-helper-uses-case-tools', 'custom', 'call', 'allow',
   $cedar$@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$,
   'The Applicant helper may call the case system''s tools for the person it acts for.'),
  ('5eed0700-0000-4000-8000-000000000012', 'people-call-case-tools-through-an-agent', 'custom', 'call', 'allow',
   $cedar$@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource)
when { context.delegated && resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$,
   'A person may call the case system''s tools through an agent acting for them.'),
  ('5eed0700-0000-4000-8000-000000000013', 'case-files-stay-in-the-agency', 'custom', 'call', 'deny',
   $cedar$@id("case-files-stay-in-the-agency")
@rule("A case file is never sent outside the agency.")
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");$cedar$,
   'A case file is never sent outside the agency.')
) AS rules (id, key, origin, action, effect, condition, description);

INSERT INTO registry.policy (id, key, name, origin, base_version, version, maps_to, status, content_hash, created_at, updated_at)
VALUES
  ('5eed0800-0000-4000-8000-000000000001', 'privacy-act-starter', 'Privacy Act starter', 'auro_default', '0.2.0', '0.2.0',
   '{Privacy Act}', 'active', encode(sha256(convert_to('privacy-act-starter 0.2.0', 'UTF8')), 'hex'), pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0800-0000-4000-8000-000000000002', 'approved-models', 'Approved models', 'auro_default', '0.2.0', '0.2.0',
   '{}', 'active', encode(sha256(convert_to('approved-models 0.2.0', 'UTF8')), 'hex'), pg_temp.seed_now(), pg_temp.seed_now()),
  ('5eed0800-0000-4000-8000-000000000003', 'northwind-access', 'Northwind access', 'custom', NULL, '0.2.0',
   '{}', 'active', encode(sha256(convert_to('northwind-access 0.2.0', 'UTF8')), 'hex'), pg_temp.seed_now(), pg_temp.seed_now());

-- Each policy's rules in its policies/<key>.yaml order.
INSERT INTO registry.policy_rule (policy_id, rule_id, position)
VALUES
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000006', 1),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000003', 2),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000004', 3),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000007', 4),
  ('5eed0800-0000-4000-8000-000000000002', '5eed0700-0000-4000-8000-000000000001', 1),
  ('5eed0800-0000-4000-8000-000000000002', '5eed0700-0000-4000-8000-00000000000e', 2),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000008', 1),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000009', 2),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000a', 3),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000b', 4),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000c', 5),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000d', 6),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000010', 7),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000011', 8),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000012', 9),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000013', 10),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000005', 11),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000f', 12),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000002', 13);

-- The starter governs agents, Northwind's own and vendors', and each of its rules
-- says so itself. The other two packs govern every principal.
INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_value)
VALUES
  ('5eed0900-0000-4000-8000-000000000001', '5eed0800-0000-4000-8000-000000000001', 'principal_type', 'agent'),
  ('5eed0900-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000001', 'principal_type', 'vendor_agent');

-- No connect.source rows: Connect creates each source on its first run (AURO-76).

-- The ruleset every seeded decision was made under.
INSERT INTO registry.apply (id, ref, commit_sha, repo, applied_by_id, started_at, finished_at, status, summary)
VALUES
  ('5eed0b00-0000-4000-8000-000000000001', 'refs/heads/main', '5eed000000000000000000000000000000000000',
   'northwind/policy', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now(), pg_temp.seed_now(), 'applied', '{"rules": 19, "policies": 3}');

-- The console's Policies screen shows the commit that last wrote each policy
-- (AURO-162). The policies are inserted before the apply, so the foreign key
-- needs this after it.
UPDATE registry.policy SET last_apply_id = '5eed0b00-0000-4000-8000-000000000001'
WHERE key IN ('privacy-act-starter', 'approved-models', 'northwind-access');

-- Scene 4: the intake agent's write to the case system waits for a Finance lead.
INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, resource_id, rule_id, policy_id,
                                apply_id, pending_decision_id, approver_group_id, created_at, updated_at)
VALUES
  ('5eed0c00-0000-4000-8000-000000000001', 'pending', pg_temp.seed_now(), pg_temp.seed_now() + interval '1 day',
   '5eed0100-0000-4000-8000-000000000004', 'write', '5eed0400-0000-4000-8000-000000000004',
   '5eed0700-0000-4000-8000-000000000005', '5eed0800-0000-4000-8000-000000000003',
   '5eed0b00-0000-4000-8000-000000000001', '5eed0e00-0000-4000-8000-000000000005', '5eed0300-0000-4000-8000-000000000002',
   pg_temp.seed_now(), pg_temp.seed_now());

INSERT INTO approvals.approver (approval_id, principal_id, added_at)
VALUES ('5eed0c00-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000002', pg_temp.seed_now());

-- Already sent, so the notifier's first tick after a reset sends Jordan no card
-- for seeded history (AURO-28, decision 8).
INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
VALUES ('5eed0c10-0000-4000-8000-000000000001', '5eed0c00-0000-4000-8000-000000000001',
        '5eed0100-0000-4000-8000-000000000002', 'teams', '{}', pg_temp.seed_now(), pg_temp.seed_now());

-- Scene 1: Copilot read an applicant file for Maya, and the audit record confirmed it.
INSERT INTO connect.interaction (id, vendor, account_ref, thread_ref, message_ref, agent_id, person_id, occurred_at,
                                 status, match_method, items, provisional_decision_id, confirmed_decision_id,
                                 first_seen_at, confirmed_at, updated_at)
VALUES
  ('5eed0d00-0000-4000-8000-000000000001', 'microsoft', 'northwind-tenant', 'thread-0001', 'message-0001',
   '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001', pg_temp.seed_now() - interval '2 hours',
   'confirmed', 'ids',
   '[{"ref": "applicant-file-0001", "resource_id": "5eed0400-0000-4000-8000-000000000003", "label_at_check": "label-applicant-confidential"}]',
   '5eed0e00-0000-4000-8000-000000000001', '5eed0e00-0000-4000-8000-000000000004',
   pg_temp.seed_now() - interval '2 hours', pg_temp.seed_now() - interval '30 minutes', pg_temp.seed_now());

-- The seeded week (AURO-63, AURO-158): six working days of history before the
-- scenes, in Ottawa's business hours. They're Monday to Friday and a Saturday,
-- each the latest of its weekday before the clock's Ottawa date. On a Sunday
-- reset the Saturday is the one 8 days back, so the week still starts at least
-- 6 days before the scenes, and yesterday stays empty. Each row is keyed to a
-- weekday, 1 Monday to 6 Saturday, so every reset holds the same rows and only
-- their dates move. Its id is 1000 + weekday × 100 + slot. The functions go
-- when the seed ends, like seed_now.
CREATE FUNCTION pg_temp.week_id(prefix text, n int) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT (prefix || '-0000-4000-8000-' || lpad(n::text, 12, '0'))::uuid
$$;
CREATE FUNCTION pg_temp.week_date(weekday int) RETURNS date LANGUAGE sql STABLE AS $$
  SELECT today - ((extract(isodow FROM today)::int - weekday + 6) % 7 + 1)
         - CASE WHEN extract(isodow FROM today) = 7 AND weekday = 6 THEN 7 ELSE 0 END
  FROM (SELECT (pg_temp.seed_now() AT TIME ZONE 'America/Toronto')::date AS today) AS clock
$$;
-- A slot's time: 09:00 in Ottawa on its weekday, plus its base minutes, plus 0
-- to 25 minutes from md5, which every Postgres version computes alike.
CREATE FUNCTION pg_temp.week_at(weekday int, slot int, minutes int) RETURNS timestamptz LANGUAGE sql STABLE AS $$
  SELECT (pg_temp.week_date(weekday) + time '09:00'
          + make_interval(mins => minutes + ('x' || substr(md5(weekday::text || ':' || slot::text), 1, 7))::bit(28)::int % 26))
         AT TIME ZONE 'America/Toronto'
$$;

-- Monday to Friday the intake agent updates a case, and Jordan answers in Teams:
-- approved, but for Wednesday's, denied. So scene 4's stays the one pending
-- approval, and the notifier sends no card for the week. Each approval's times
-- are its hold's: the card goes 1 minute after it, Jordan answers at 10 and the
-- retry comes at 15, so the answer always falls between the hold and the retry.
INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id, actor_id, action,
                                resource_id, rule_id, policy_id, apply_id, pending_decision_id, approver_group_id,
                                created_at, updated_at)
SELECT pg_temp.week_id('5eed0c00', 1000 + w * 100 + 4), CASE w WHEN 3 THEN 'denied' ELSE 'approved' END,
       pg_temp.week_at(w, 4, 120), pg_temp.week_at(w, 4, 120) + interval '1 day',
       pg_temp.week_at(w, 4, 120) + interval '10 minutes',
       '5eed0100-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000004', 'call',
       '5eed0400-0000-4000-8000-00000000000a', '5eed0700-0000-4000-8000-00000000000f',
       '5eed0800-0000-4000-8000-000000000003', '5eed0b00-0000-4000-8000-000000000001',
       pg_temp.week_id('5eed0e00', 1000 + w * 100 + 4), '5eed0300-0000-4000-8000-000000000002', pg_temp.week_at(w, 4, 120),
       pg_temp.week_at(w, 4, 120) + interval '10 minutes'
FROM generate_series(1, 5) AS w;

INSERT INTO approvals.approver (approval_id, principal_id, added_at)
SELECT pg_temp.week_id('5eed0c00', 1000 + w * 100 + 4), '5eed0100-0000-4000-8000-000000000002', pg_temp.week_at(w, 4, 120)
FROM generate_series(1, 5) AS w;

INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, delivered_at, responded_at,
                                    response, created_at)
SELECT pg_temp.week_id('5eed0c10', 1000 + w * 100 + 4), pg_temp.week_id('5eed0c00', 1000 + w * 100 + 4),
       '5eed0100-0000-4000-8000-000000000002', 'teams', '{}',
       pg_temp.week_at(w, 4, 120) + interval '1 minute', pg_temp.week_at(w, 4, 120) + interval '1 minute',
       pg_temp.week_at(w, 4, 120) + interval '10 minutes',
       jsonb_build_object('verb', CASE w WHEN 3 THEN 'deny' ELSE 'approve' END,
                          'answer_ref', 'answer-' || (1000 + w * 100 + 4), 'conversation_ref', 'conversation-' || (1000 + w * 100 + 4)),
       pg_temp.week_at(w, 4, 120)
FROM generate_series(1, 5) AS w;

-- On Thursday the Applicant helper, acting for Maya, updates a case through the
-- gateway, as the demo's live beat does, and Jordan approves it in Teams. Like a
-- live approval it names the person and carries the reason. It has no token, so
-- it can't let the demo's own update through without Jordan.
INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id, actor_id, on_behalf_of_id,
                                action, resource_id, rule_id, policy_id, apply_id, context, pending_decision_id,
                                approver_group_id, created_at, updated_at)
VALUES (pg_temp.week_id('5eed0c00', 1408), 'approved',
        pg_temp.week_at(4, 8, 230), pg_temp.week_at(4, 8, 230) + interval '1 day',
        pg_temp.week_at(4, 8, 230) + interval '10 minutes',
        '5eed0100-0000-4000-8000-000000000002', '5eed0100-0000-4000-8000-000000000005',
        '5eed0100-0000-4000-8000-000000000001', 'call', '5eed0400-0000-4000-8000-00000000000a',
        '5eed0700-0000-4000-8000-00000000000f', '5eed0800-0000-4000-8000-000000000003',
        '5eed0b00-0000-4000-8000-000000000001',
        jsonb_build_object('reason', 'Waiting for approval under case-updates-need-approval in Northwind access: updating a case needs a Finance lead.'),
        pg_temp.week_id('5eed0e00', 1408), '5eed0300-0000-4000-8000-000000000002', pg_temp.week_at(4, 8, 230),
        pg_temp.week_at(4, 8, 230) + interval '10 minutes');

INSERT INTO approvals.approver (approval_id, principal_id, added_at)
VALUES (pg_temp.week_id('5eed0c00', 1408), '5eed0100-0000-4000-8000-000000000002', pg_temp.week_at(4, 8, 230));

INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, delivered_at, responded_at,
                                    response, created_at)
VALUES (pg_temp.week_id('5eed0c10', 1408), pg_temp.week_id('5eed0c00', 1408), '5eed0100-0000-4000-8000-000000000002',
        'teams', '{}', pg_temp.week_at(4, 8, 230) + interval '1 minute', pg_temp.week_at(4, 8, 230) + interval '1 minute',
        pg_temp.week_at(4, 8, 230) + interval '10 minutes',
        '{"verb": "approve", "answer_ref": "answer-1408", "conversation_ref": "conversation-1408"}',
        pg_temp.week_at(4, 8, 230));

-- Every working day Copilot reads something for a different person, confirmed by
-- its audit record 90 minutes on (AURO-185). Monday, Wednesday and Friday's file
-- is labelled applicant-confidential, so it's flagged. Tuesday, Thursday and
-- Saturday's is labelled general, so it's allowed:
--   Monday     Maya   applicant files       Thursday  Jordan  OneDrive
--   Tuesday    Sam    the policy library    Friday    Arjun   OneDrive
--   Wednesday  Lena   SharePoint            Saturday  Priya   SharePoint
CREATE FUNCTION pg_temp.copilot_person(weekday int) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT (ARRAY['5eed0100-0000-4000-8000-000000000001', '5eed0100-0000-4000-8000-000000000008',
                '5eed0100-0000-4000-8000-000000000009', '5eed0100-0000-4000-8000-000000000002',
                '5eed0100-0000-4000-8000-00000000000a', '5eed0100-0000-4000-8000-000000000003']::uuid[])[weekday]
$$;
CREATE FUNCTION pg_temp.copilot_resource(weekday int) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT (ARRAY['5eed0400-0000-4000-8000-000000000003', '5eed0400-0000-4000-8000-000000000006',
                '5eed0400-0000-4000-8000-000000000007', '5eed0400-0000-4000-8000-000000000008',
                '5eed0400-0000-4000-8000-000000000008', '5eed0400-0000-4000-8000-000000000007']::uuid[])[weekday]
$$;

INSERT INTO connect.interaction (id, vendor, account_ref, thread_ref, message_ref, agent_id, person_id, occurred_at,
                                 status, match_method, items, provisional_decision_id, confirmed_decision_id,
                                 first_seen_at, confirmed_at, updated_at)
SELECT pg_temp.week_id('5eed0d00', 1000 + w * 100 + 6), 'microsoft', 'northwind-tenant',
       'thread-' || (1000 + w * 100 + 6), 'message-' || (1000 + w * 100 + 6),
       '5eed0100-0000-4000-8000-000000000006', pg_temp.copilot_person(w),
       pg_temp.week_at(w, 6, 180), 'confirmed', 'ids',
       CASE w % 2
         WHEN 1 THEN jsonb_build_array(jsonb_build_object('ref', 'applicant-file-' || (1000 + w * 100 + 6),
           'resource_id', pg_temp.copilot_resource(w), 'label_at_check', 'label-applicant-confidential'))
         ELSE jsonb_build_array(jsonb_build_object('ref', 'policy-file-' || (1000 + w * 100 + 6),
           'resource_id', pg_temp.copilot_resource(w), 'label_at_check', 'label-general'))
       END,
       pg_temp.week_id('5eed0e00', 1000 + w * 100 + 6), pg_temp.week_id('5eed0e00', 1000 + w * 100 + 7),
       pg_temp.week_at(w, 6, 180), pg_temp.week_at(w, 6, 180) + interval '90 minutes',
       pg_temp.week_at(w, 6, 180) + interval '90 minutes'
FROM generate_series(1, 6) AS w;

-- The months the seed's decisions fall in, from the seed's clock less 9 days, which
-- is before a Sunday reset's Saturday, to the clock. The migration makes the month it ran in and the next three, so a reset
-- months later would otherwise put the week in decision_default. These are
-- ensure_partitions's own two statements, so a month made here is like any other.
DO $$
DECLARE
  this_month date := date_trunc('month', (pg_temp.seed_now() - interval '9 days') AT TIME ZONE 'UTC')::date;
  last_month date := date_trunc('month', pg_temp.seed_now() AT TIME ZONE 'UTC')::date;
  next_month date;
  part text;
BEGIN
  WHILE this_month <= last_month LOOP
    next_month := (this_month + interval '1 month')::date;
    part := 'decision_' || to_char(this_month, 'YYYY_MM');
    IF NOT EXISTS (
      SELECT FROM pg_inherits
      WHERE inhparent = 'decisions.decision'::regclass
        AND inhrelid = to_regclass('decisions.' || part)
    ) THEN
      EXECUTE format('CREATE TABLE decisions.%I (LIKE decisions.decision INCLUDING ALL)', part);
      EXECUTE format(
        'ALTER TABLE decisions.decision ATTACH PARTITION decisions.%I FOR VALUES FROM (%L) TO (%L)',
        part, this_month::text || ' 00:00:00+00', next_month::text || ' 00:00:00+00');
    END IF;
    this_month := next_month;
  END LOOP;
END
$$;

-- The week's decisions, as design.md's table keys them to weekdays. Monday to
-- Friday: a route to Model Y, a case search, the case update and its retry once
-- approved, and the Applicant helper's search through the hook. Every working
-- day: Copilot's read, flagged or allowed and then confirmed, and the helper's
-- search for Maya through the gateway. Monday and Tuesday add Model X for
-- internal data, Thursday the helper's update for Maya, held and then retried,
-- and the helper stopped from sending her case file, as the demo's live deny is,
-- and Friday the helper stopped from exporting one through the hook. Wednesday
-- adds the intake agent stopped from sending personal information to Model E,
-- hosted in the US (AURO-185). The Authorizer decides before the gateway picks a
-- target, so a live call makes that row, in the Authorizer's words. Neither the
-- hook nor Connect is live in this deployment, so every hook and Copilot row's
-- reason starts "Illustrative:", the scenes' too. Metadata only (ADR-022).
-- They're numbered in time order, so seq follows at and the scene rows below
-- stay the newest.
WITH week (n, "at", entry_point, actor_id, on_behalf_of_id, action, resource_id, routed_to_id, data_classes, result,
           reason, rule_id, policy_id, effect, approval_id, supersedes_id, interaction_id, refs, findings) AS (
  SELECT 1000 + w * 100 + 1, pg_temp.week_at(w, 1, 0), 'gateway', '5eed0100-0000-4000-8000-000000000004', NULL,
         'invoke', '5eed0400-0000-4000-8000-000000000001', '5eed0400-0000-4000-8000-000000000002', '{pii}', 'allow',
         'Routed by pii-to-approved-model in Northwind access: personal information went to Model Y, which is approved for it.',
         '5eed0700-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000003', 'route',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 5) AS w
  UNION ALL
  SELECT 1000 + w * 100 + 2, pg_temp.week_at(w, 2, 40), 'gateway', '5eed0100-0000-4000-8000-000000000004', NULL,
         'call', '5eed0400-0000-4000-8000-000000000009', NULL, '{}', 'allow',
         'Allowed by intake-agent-uses-case-tools in Northwind access: the intake agent may call the case system''s tools.',
         '5eed0700-0000-4000-8000-000000000010', '5eed0800-0000-4000-8000-000000000003', 'allow',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 5) AS w
  UNION ALL
  SELECT 1000 + w * 100 + 3, pg_temp.week_at(w, 3, 80), 'gateway', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000001', 'call', '5eed0400-0000-4000-8000-000000000009', NULL, '{}', 'allow',
         'Allowed by applicant-helper-uses-case-tools in Northwind access: the Applicant helper may call the case system''s tools for the person it acts for.',
         '5eed0700-0000-4000-8000-000000000011', '5eed0800-0000-4000-8000-000000000003', 'allow',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 6) AS w
  UNION ALL
  SELECT 1000 + w * 100 + 4, pg_temp.week_at(w, 4, 120), 'gateway', '5eed0100-0000-4000-8000-000000000004', NULL,
         'call', '5eed0400-0000-4000-8000-00000000000a', NULL, '{}', 'pending',
         'Waiting for approval under case-updates-need-approval in Northwind access: updating a case needs a Finance lead.',
         '5eed0700-0000-4000-8000-00000000000f', '5eed0800-0000-4000-8000-000000000003', 'require_approval',
         pg_temp.week_id('5eed0c00', 1000 + w * 100 + 4), NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 5) AS w
  UNION ALL
  SELECT 1000 + w * 100 + 5, pg_temp.week_at(w, 4, 120) + interval '15 minutes', 'gateway',
         '5eed0100-0000-4000-8000-000000000004', NULL,
         'call', '5eed0400-0000-4000-8000-00000000000a', NULL, '{}', 'allow',
         'Allowed by intake-agent-uses-case-tools in Northwind access: a Finance lead approved the update.',
         '5eed0700-0000-4000-8000-000000000010', '5eed0800-0000-4000-8000-000000000003', 'allow',
         pg_temp.week_id('5eed0c00', 1000 + w * 100 + 4), NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 5) AS w
  WHERE w <> 3
  UNION ALL
  SELECT 1408, pg_temp.week_at(4, 8, 230), 'gateway', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000001', 'call', '5eed0400-0000-4000-8000-00000000000a', NULL, '{}', 'pending',
         'Waiting for approval under case-updates-need-approval in Northwind access: updating a case needs a Finance lead.',
         '5eed0700-0000-4000-8000-00000000000f', '5eed0800-0000-4000-8000-000000000003', 'require_approval',
         pg_temp.week_id('5eed0c00', 1408), NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  UNION ALL
  SELECT 1409, pg_temp.week_at(4, 8, 230) + interval '15 minutes', 'gateway', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000001', 'call', '5eed0400-0000-4000-8000-00000000000a', NULL, '{}', 'allow',
         'Allowed by applicant-helper-uses-case-tools in Northwind access: a Finance lead approved the update.',
         '5eed0700-0000-4000-8000-000000000011', '5eed0800-0000-4000-8000-000000000003', 'allow',
         pg_temp.week_id('5eed0c00', 1408), NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  UNION ALL
  SELECT 1000 + w * 100 + slot,
         pg_temp.week_at(w, 6, 180) + CASE slot WHEN 7 THEN interval '90 minutes' ELSE interval '0' END, 'connect',
         '5eed0100-0000-4000-8000-000000000006', pg_temp.copilot_person(w)::text,
         'read', pg_temp.copilot_resource(w)::text,
         NULL, CASE w % 2 WHEN 1 THEN '{pii}' ELSE '{internal}' END, CASE w % 2 WHEN 1 THEN 'deny' ELSE 'allow' END,
         'Illustrative: ' || CASE
           WHEN w % 2 = 1 AND slot = 6 THEN 'Flagged by no-pii-reads-by-vendor-agents in the Privacy Act starter: a vendor agent read a data source that holds personal information. Provisional until the audit record arrives.'
           WHEN w % 2 = 1 THEN 'Confirmed by the audit record: no-pii-reads-by-vendor-agents in the Privacy Act starter flags a vendor agent reading a data source that holds personal information.'
           WHEN slot = 6 THEN 'Allowed by vendor-agents-read-for-a-person in Northwind access: a vendor agent read internal files for a person who may read them. Provisional until the audit record arrives.'
           ELSE 'Confirmed by the audit record: vendor-agents-read-for-a-person in Northwind access allows a vendor agent to read internal files for a person who may read them.'
         END,
         CASE w % 2 WHEN 1 THEN '5eed0700-0000-4000-8000-000000000004' ELSE '5eed0700-0000-4000-8000-00000000000c' END,
         CASE w % 2 WHEN 1 THEN '5eed0800-0000-4000-8000-000000000001' ELSE '5eed0800-0000-4000-8000-000000000003' END,
         CASE w % 2 WHEN 1 THEN 'deny' ELSE 'allow' END,
         NULL::uuid, CASE slot WHEN 7 THEN pg_temp.week_id('5eed0e00', 1000 + w * 100 + 6) END,
         pg_temp.week_id('5eed0d00', 1000 + w * 100 + 6),
         jsonb_build_object('thread_id', 'thread-' || (1000 + w * 100 + 6),
                            'message_id', 'message-' || (1000 + w * 100 + 6)),
         jsonb_build_object('label_ids', jsonb_build_array(CASE w % 2 WHEN 1 THEN 'label-applicant-confidential' ELSE 'label-general' END),
                            'provisional', slot = 6)
  FROM generate_series(1, 6) AS w, generate_series(6, 7) AS slot
  UNION ALL
  SELECT 1000 + w * 100 + 10, pg_temp.week_at(w, 10, 310), 'hook', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000001', 'call', '5eed0400-0000-4000-8000-000000000009', NULL, '{}', 'allow',
         'Illustrative: Allowed by applicant-helper-uses-case-tools in Northwind access: the Applicant helper may call the case system''s tools for the person it acts for.',
         '5eed0700-0000-4000-8000-000000000011', '5eed0800-0000-4000-8000-000000000003', 'allow',
         NULL::uuid, NULL::uuid, NULL::uuid,
         jsonb_build_object('correlation_id', 'correlation-' || (1000 + w * 100 + 10), 'conversation_id', 'conversation-' || (1000 + w * 100 + 10)),
         '{}'::jsonb
  FROM generate_series(1, 5) AS w
  UNION ALL
  SELECT 1000 + w * 100 + 11, pg_temp.week_at(w, 11, 350), 'gateway', '5eed0100-0000-4000-8000-000000000004', NULL,
         'invoke', '5eed0400-0000-4000-8000-000000000001', NULL, '{internal}', 'allow',
         'Allowed by intake-agent-uses-models in Northwind access: internal data went to Model X, which is approved for it.',
         '5eed0700-0000-4000-8000-000000000008', '5eed0800-0000-4000-8000-000000000003', 'allow',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  FROM generate_series(1, 2) AS w
  UNION ALL
  SELECT 1314, pg_temp.week_at(3, 14, 270), 'gateway', '5eed0100-0000-4000-8000-000000000004', NULL,
         'invoke', '5eed0400-0000-4000-8000-000000000010', NULL, '{pii}', 'deny',
         'Blocked by pii-stays-in-canada in approved-models: Personal information goes only to models hosted in Canada.',
         '5eed0700-0000-4000-8000-00000000000e', '5eed0800-0000-4000-8000-000000000002', 'deny',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  UNION ALL
  SELECT 1412, pg_temp.week_at(4, 12, 390), 'gateway', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000001',
         'call', '5eed0400-0000-4000-8000-00000000000b', NULL, '{}', 'deny',
         'Blocked by case-files-stay-in-the-agency in Northwind access: a case file is never sent outside the agency.',
         '5eed0700-0000-4000-8000-000000000013', '5eed0800-0000-4000-8000-000000000003', 'deny',
         NULL::uuid, NULL::uuid, NULL::uuid, '{}'::jsonb, '{}'::jsonb
  UNION ALL
  SELECT 1513, pg_temp.week_at(5, 13, 390), 'hook', '5eed0100-0000-4000-8000-000000000005',
         '5eed0100-0000-4000-8000-000000000002', 'export', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
         'Illustrative: Blocked by no-pii-export-by-vendor-agents in the Privacy Act starter: a vendor agent may not send personal information outside the agency.',
         '5eed0700-0000-4000-8000-000000000003', '5eed0800-0000-4000-8000-000000000001', 'deny',
         NULL::uuid, NULL::uuid, NULL::uuid,
         '{"correlation_id": "correlation-1513", "conversation_id": "conversation-1513"}'::jsonb,
         '{"recipient_domains": ["example.com"], "label_ids": ["label-applicant-confidential"]}'::jsonb
),
in_order AS MATERIALIZED (SELECT * FROM week ORDER BY "at")
INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, on_behalf_of_id, identification, action,
                                resource_id, routed_to_id, data_classes, result, reason, winning_rule_id,
                                winning_policy_id, matched, apply_id, approval_id, supersedes_id, interaction_id,
                                refs, findings)
SELECT pg_temp.week_id('5eed0e00', n), nextval('decisions.decision_seq'), "at", entry_point::vocab.entry_point,
       CASE entry_point WHEN 'connect' THEN 'observation' ELSE 'decision' END,
       actor_id::uuid, on_behalf_of_id::uuid,
       (CASE entry_point WHEN 'gateway' THEN 'signed' WHEN 'hook' THEN 'asserted' ELSE 'observed' END)::vocab.identification,
       action::vocab.action, resource_id::uuid, routed_to_id::uuid, data_classes::vocab.data_class[], result::vocab.result,
       reason, rule_id::uuid, policy_id::uuid,
       jsonb_build_array(jsonb_build_object('rule_id', rule_id, 'policy_id', policy_id, 'effect', effect)),
       '5eed0b00-0000-4000-8000-000000000001', approval_id, supersedes_id, interaction_id, refs, findings
FROM in_order;

-- The scenes' decisions, oldest first so seq follows time, each some minutes before the
-- seed's clock. The log refuses updates, so every link is written with its row.
INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, on_behalf_of_id, identification, action,
                                resource_id, routed_to_id, data_classes, result, reason, winning_rule_id,
                                winning_policy_id, matched, apply_id, approval_id, supersedes_id, interaction_id,
                                refs, findings)
VALUES
  -- Scene 1: Copilot reads an applicant file for Maya, flagged until the audit record arrives.
  ('5eed0e00-0000-4000-8000-000000000001', nextval('decisions.decision_seq'),
   pg_temp.seed_now() - interval '120 minutes',
   'connect', 'observation', '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001',
   'observed', 'read', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Illustrative: Flagged by no-pii-reads-by-vendor-agents in the Privacy Act starter: a vendor agent read a data source that holds personal information. Provisional until the audit record arrives.',
   '5eed0700-0000-4000-8000-000000000004', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000004", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, '5eed0d00-0000-4000-8000-000000000001',
   '{"thread_id": "thread-0001", "message_id": "message-0001"}',
   '{"label_ids": ["label-applicant-confidential"], "provisional": true}'),
  -- Scene 2: the Applicant helper, acting for Jordan, is stopped from emailing an applicant file.
  ('5eed0e00-0000-4000-8000-000000000002', nextval('decisions.decision_seq'),
   pg_temp.seed_now() - interval '90 minutes',
   'hook', 'decision', '5eed0100-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002',
   'asserted', 'export', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Illustrative: Blocked by no-pii-export-by-vendor-agents in the Privacy Act starter: a vendor agent may not send personal information outside the agency.',
   '5eed0700-0000-4000-8000-000000000003', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000003", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, NULL,
   '{"correlation_id": "correlation-0001", "conversation_id": "conversation-0001"}',
   '{"recipient_domains": ["example.com"], "label_ids": ["label-applicant-confidential"]}'),
  -- Scene 3: the intake agent asks Model X about an applicant, and the route rule sends it to Model Y.
  ('5eed0e00-0000-4000-8000-000000000003', nextval('decisions.decision_seq'),
   pg_temp.seed_now() - interval '60 minutes',
   'gateway', 'decision', '5eed0100-0000-4000-8000-000000000004', NULL,
   'signed', 'invoke', '5eed0400-0000-4000-8000-000000000001', '5eed0400-0000-4000-8000-000000000002', '{pii}', 'allow',
   'Routed by pii-to-approved-model in Northwind access: personal information went to Model Y, which is approved for it.',
   '5eed0700-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000003',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000002", "policy_id": "5eed0800-0000-4000-8000-000000000003", "effect": "route"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, NULL, NULL, '{}', '{}'),
  -- Scene 1 again: the audit record confirms the flag, superseding the first row.
  ('5eed0e00-0000-4000-8000-000000000004', nextval('decisions.decision_seq'),
   pg_temp.seed_now() - interval '30 minutes',
   'connect', 'observation', '5eed0100-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000001',
   'observed', 'read', '5eed0400-0000-4000-8000-000000000003', NULL, '{pii}', 'deny',
   'Illustrative: Confirmed by the audit record: no-pii-reads-by-vendor-agents in the Privacy Act starter flags a vendor agent reading a data source that holds personal information.',
   '5eed0700-0000-4000-8000-000000000004', '5eed0800-0000-4000-8000-000000000001',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000004", "policy_id": "5eed0800-0000-4000-8000-000000000001", "effect": "deny"}]',
   '5eed0b00-0000-4000-8000-000000000001', NULL, '5eed0e00-0000-4000-8000-000000000001',
   '5eed0d00-0000-4000-8000-000000000001',
   '{"thread_id": "thread-0001", "message_id": "message-0001"}',
   '{"label_ids": ["label-applicant-confidential"], "provisional": false}'),
  -- Scene 4: the pending decision behind the approval above.
  ('5eed0e00-0000-4000-8000-000000000005', nextval('decisions.decision_seq'),
   pg_temp.seed_now() - interval '15 minutes',
   'gateway', 'decision', '5eed0100-0000-4000-8000-000000000004', NULL,
   'signed', 'write', '5eed0400-0000-4000-8000-000000000004', NULL, '{pii}', 'pending',
   'Waiting for approval under case-writes-need-approval in Northwind access: writes to the case system need a Finance lead.',
   '5eed0700-0000-4000-8000-000000000005', '5eed0800-0000-4000-8000-000000000003',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000005", "policy_id": "5eed0800-0000-4000-8000-000000000003", "effect": "require_approval"}]',
   '5eed0b00-0000-4000-8000-000000000001', '5eed0c00-0000-4000-8000-000000000001', NULL, NULL, '{}', '{}');

-- Scene 5: the evidence pack to download (AURO-64). The file is in
-- demo/northwind/evidence, read through AURO_EVIDENCE_DIR, and sha256 is its hash.
-- demo/northwind/evidence-pack.py builds it from the week's figures (AURO-158), so a
-- change to the week's rows means running it again and changing this hash.
-- Each rebuild takes a new name, as AURO-185's -2 does. The old file stays in
-- each volume, so a rolled-back seed still finds its own.
-- TestNorthwindWeek reads the PDF and fails until its figures match the week's.
-- V-003's generator replaces it. On a database seeded before this row,
-- docs/DEPLOYMENT.md inserts it on its own, and that insert keeps the current
-- month as its period. Here the period runs from the week's first working day to
-- the clock's day, so it covers every seeded decision.
INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at)
VALUES
  ('5eed0f00-0000-4000-8000-000000000001', 'privacy-act-starter',
   (SELECT min(pg_temp.week_date(w)) FROM generate_series(1, 6) AS w),
   (pg_temp.seed_now() AT TIME ZONE 'UTC')::date,
   'ready', 'northwind/policy-evidence-pack-2.pdf',
   decode('512a304cdb68b0f35617ae084d8ada295134a5e5b2f68a10835371a99b6b3a19', 'hex'), pg_temp.seed_now(), pg_temp.seed_now());
