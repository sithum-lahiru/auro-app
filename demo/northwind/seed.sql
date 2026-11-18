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

-- Microsoft 365 Copilot as Connect names it (AURO-76). It's a vendor's identity,
-- but the seed declares it, so it isn't observed.
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
VALUES ('5eed0200-0000-4000-8000-000000000004', '5eed0100-0000-4000-8000-000000000006',
        'urn:auro:microsoft:copilot', 'microsoft-365-copilot', 'vendor', 'seeded', now());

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
              'oidc', 'seeded', now());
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
   'oidc', 'seeded', now()),
  ('5eed0200-0000-4000-8000-000000000006', '5eed0100-0000-4000-8000-000000000005',
   coalesce(nullif(current_setting('auro.seed_issuer', true), ''), 'http://127.0.0.1:8081/realms/auro'),
   coalesce(nullif(current_setting('auro.seed_applicant_helper_client_id', true), ''), 'applicant-helper'),
   'oidc', 'seeded', now());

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
-- and the case system is what scene 4 writes to. The applicant files sit in the
-- case system, held only for assessing applications, and so do its three tools,
-- with the system's data classes, so `resource in system::"case-system"` covers
-- them. Northwind names no contractual requirements, so every coverage is empty,
-- never null. 5eed0400-...0005 to 0008 are left for what Connect reads in
-- Microsoft 365 (AURO-76).
INSERT INTO registry.resource (id, type, key, display_name, source, status, system_id, data_classes, residency, coverage,
                               attributes, owner_id, created_at, updated_at)
VALUES
  ('5eed0400-0000-4000-8000-000000000001', 'model', 'model-x', 'Model X', 'seeded', 'active', NULL, '{}', 'US', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', now(), now()),
  ('5eed0400-0000-4000-8000-000000000002', 'model', 'model-y', 'Model Y', 'seeded', 'active', NULL, '{}', 'CA', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000001', now(), now()),
  ('5eed0400-0000-4000-8000-000000000003', 'data_source', 'applicant-files', 'Applicant files', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii}', 'CA', '{}',
   '{"purposes": ["application_assessment"]}', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000004', 'system', 'case-system', 'Case system', 'seeded', 'active', NULL, '{pii,internal}', 'CA', '{}',
   '{}', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000009', 'tool', 'case-system.search-cases', 'Search cases', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-00000000000a', 'tool', 'case-system.update-case', 'Update a case', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-00000000000b', 'tool', 'case-system.send-case-file', 'Send a case file', 'seeded', 'active',
   '5eed0400-0000-4000-8000-000000000004', '{pii,internal}', 'CA', '{}', '{}', '5eed0100-0000-4000-8000-000000000002', now(), now());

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
   '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000006', 'data_source', 'policy-library', 'Policy library', 'seeded', 'active', '{internal}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000007', 'data_source', 'northwind-sharepoint', 'Northwind SharePoint', 'seeded', 'active', '{}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', now(), now()),
  ('5eed0400-0000-4000-8000-000000000008', 'data_source', 'northwind-onedrive', 'Northwind OneDrive', 'seeded', 'active', '{}', 'CA', '{}',
   '5eed0400-0000-4000-8000-000000000005', '5eed0100-0000-4000-8000-000000000002', now(), now());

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

-- Three packs: the Privacy Act starter and Approved models, Auro's defaults, and
-- Northwind's own access rules. Each condition is one Cedar policy, copied
-- exactly from packs/privacy-act-starter/, packs/approved-models/ and
-- demo/northwind/northwind-access.cedar, its @id the rule's key and its @rule the
-- description. A unit test fails if a copy differs from its file.
INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status, created_at, updated_at)
SELECT id::uuid, key, origin, action::vocab.action, effect::vocab.effect, condition, description,
       encode(sha256(convert_to(condition, 'UTF8')), 'hex'), 'active', now(), now()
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
  ('5eed0700-0000-4000-8000-000000000005', 'case-writes-need-approval', 'auro_default', 'write', 'require_approval',
   $cedar$@id("case-writes-need-approval")
@rule("An agent's writes to the case system need a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system")
when { principal is agent || principal is vendor_agent }
unless { context.approved };$cedar$,
   'An agent''s writes to the case system need a Finance lead''s approval.'),
  ('5eed0700-0000-4000-8000-00000000000f', 'case-updates-need-approval', 'auro_default', 'call', 'require_approval',
   $cedar$@id("case-updates-need-approval")
@rule("Updating a case needs a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"call", resource == tool::"case-system.update-case")
when { principal is agent || principal is vendor_agent }
unless { context.approved };$cedar$,
   'Updating a case needs a Finance lead''s approval.'),
  ('5eed0700-0000-4000-8000-000000000002', 'pii-to-approved-model', 'auro_default', 'invoke', 'route',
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
  ('5eed0700-0000-4000-8000-00000000000e', 'pii-stays-in-canada', 'custom', 'invoke', 'deny',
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
permit (principal == agent::"intake-agent", action == Action::"call", resource in system::"case-system");$cedar$,
   'The intake agent may call the case system''s tools.'),
  ('5eed0700-0000-4000-8000-000000000011', 'applicant-helper-uses-case-tools', 'custom', 'call', 'allow',
   $cedar$@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource in system::"case-system");$cedar$,
   'The Applicant helper may call the case system''s tools for the person it acts for.'),
  ('5eed0700-0000-4000-8000-000000000012', 'people-call-case-tools-through-an-agent', 'custom', 'call', 'allow',
   $cedar$@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource in system::"case-system")
when { context.delegated };$cedar$,
   'A person may call the case system''s tools through an agent acting for them.'),
  ('5eed0700-0000-4000-8000-000000000013', 'case-files-stay-in-the-agency', 'custom', 'call', 'deny',
   $cedar$@id("case-files-stay-in-the-agency")
@rule("A case file is never sent outside the agency.")
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");$cedar$,
   'A case file is never sent outside the agency.')
) AS rules (id, key, origin, action, effect, condition, description);

INSERT INTO registry.policy (id, key, name, origin, base_version, version, maps_to, status, content_hash, created_at, updated_at)
VALUES
  ('5eed0800-0000-4000-8000-000000000001', 'privacy-act-starter', 'Privacy Act starter', 'auro_default', '0.1.0', '0.1.0',
   '{Privacy Act}', 'active', encode(sha256(convert_to('privacy-act-starter 0.1.0', 'UTF8')), 'hex'), now(), now()),
  ('5eed0800-0000-4000-8000-000000000002', 'approved-models', 'Approved models', 'auro_default', '0.1.0', '0.1.0',
   '{}', 'active', encode(sha256(convert_to('approved-models 0.1.0', 'UTF8')), 'hex'), now(), now()),
  ('5eed0800-0000-4000-8000-000000000003', 'northwind-access', 'Northwind access', 'custom', NULL, '0.1.0',
   '{}', 'active', encode(sha256(convert_to('northwind-access 0.1.0', 'UTF8')), 'hex'), now(), now());

-- Each pack's rules in its file's order.
INSERT INTO registry.policy_rule (policy_id, rule_id, position)
VALUES
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000006', 1),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000003', 2),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000004', 3),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000007', 4),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-000000000005', 5),
  ('5eed0800-0000-4000-8000-000000000001', '5eed0700-0000-4000-8000-00000000000f', 6),
  ('5eed0800-0000-4000-8000-000000000002', '5eed0700-0000-4000-8000-000000000002', 1),
  ('5eed0800-0000-4000-8000-000000000002', '5eed0700-0000-4000-8000-000000000001', 2),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000008', 1),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000009', 2),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000a', 3),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000b', 4),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000c', 5),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000d', 6),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-00000000000e', 7),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000010', 8),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000011', 9),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000012', 10),
  ('5eed0800-0000-4000-8000-000000000003', '5eed0700-0000-4000-8000-000000000013', 11);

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
   'northwind/policy', '5eed0100-0000-4000-8000-000000000001', now(), now(), 'applied', '{"rules": 19, "policies": 3}');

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

-- Already sent, so the notifier's first tick after a reset sends Jordan no card
-- for seeded history (AURO-28, decision 8).
INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
VALUES ('5eed0c10-0000-4000-8000-000000000001', '5eed0c00-0000-4000-8000-000000000001',
        '5eed0100-0000-4000-8000-000000000002', 'teams', '{}', now(), now());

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
   'Routed by pii-to-approved-model in Approved models: personal information went to Model Y, which is approved for it.',
   '5eed0700-0000-4000-8000-000000000002', '5eed0800-0000-4000-8000-000000000002',
   '[{"rule_id": "5eed0700-0000-4000-8000-000000000002", "policy_id": "5eed0800-0000-4000-8000-000000000002", "effect": "route"}]',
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

-- Scene 5: the evidence pack to download (AURO-64). The file is a hand-made sample
-- in demo/northwind/evidence, read through AURO_EVIDENCE_DIR, and sha256 is its
-- hash. V-003's generator replaces it. On a database seeded before this row,
-- docs/DEPLOYMENT.md inserts it on its own.
INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at)
VALUES
  ('5eed0f00-0000-4000-8000-000000000001', 'privacy-act-starter',
   date_trunc('month', now() AT TIME ZONE 'UTC')::date,
   (date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month' - interval '1 day')::date,
   'ready', 'northwind/privacy-act-starter-sample.pdf',
   decode('2d0137329987dade61144009636b0e2f70ae189f6938a8656ae56610621bc436', 'hex'), now(), now());
