-- Upgrades a registry seeded before AURO-146 to the client-neutral packs at 0.2.0.
-- Run it once on DAE and UAT after the deploy, as auro_migrate:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f demo/northwind/upgrade-0.2.0.sql
-- It runs in one transaction. It refuses, changing nothing, unless the rows are
-- as the 0.1.0 seed left them, so a second run is harmless. It deletes no row and
-- touches no decision, approval or session. downgrade-0.1.0.sql reverses it.
BEGIN;

SET LOCAL ROLE auro_migrate;

-- Hold off any apply or console edit until this commits, so the checks below
-- still hold when the rows change.
LOCK TABLE registry.rule, registry.policy, registry.policy_rule, registry.apply IN SHARE ROW EXCLUSIVE MODE;

DO $upgrade$
DECLARE
  starter CONSTANT uuid := '5eed0800-0000-4000-8000-000000000001';
  models  CONSTANT uuid := '5eed0800-0000-4000-8000-000000000002';
  access  CONSTANT uuid := '5eed0800-0000-4000-8000-000000000003';
  run     uuid := gen_random_uuid();
  got     text;
BEGIN
  -- The rows must be the 0.1.0 seed's: each policy's version and its rules in order,
  -- the four moved rules' origins and Cedar, and the three grants' Cedar.
  SELECT string_agg(p.key || '@' || p.version || ':' || coalesce(r.keys, ''), ' ' ORDER BY p.key) INTO got
  FROM registry.policy p
  LEFT JOIN LATERAL (
    SELECT string_agg(ru.key, ',' ORDER BY pr.position) AS keys
    FROM registry.policy_rule pr JOIN registry.rule ru ON ru.id = pr.rule_id
    WHERE pr.policy_id = p.id) r ON true
  WHERE p.id IN (starter, models, access);
  IF got IS DISTINCT FROM
     'approved-models@0.1.0:pii-to-approved-model,model-approval '
     'northwind-access@0.1.0:intake-agent-uses-models,intake-agent-writes-cases,staff-use-models,finance-reads,'
       'vendor-agents-read-for-a-person,staff-read-public-and-internal,pii-stays-in-canada,intake-agent-uses-case-tools,'
       'applicant-helper-uses-case-tools,people-call-case-tools-through-an-agent,case-files-stay-in-the-agency '
     'privacy-act-starter@0.1.0:vendor-agents-act-for-a-person,no-pii-export-by-vendor-agents,no-pii-reads-by-vendor-agents,'
       'reads-only-for-a-held-purpose,case-writes-need-approval,case-updates-need-approval' THEN
    RAISE EXCEPTION 'upgrade-0.2.0: the policies are not as the 0.1.0 seed left them, so nothing changed: %', got;
  END IF;

  -- Each moved rule's origin, and its Cedar hashed as the seed hashes it. The move
  -- keeps the Cedar, so the hashes are the same either way.
  SELECT string_agg(key || '=' || origin || ':' || encode(sha256(convert_to(condition, 'UTF8')), 'hex'), ',' ORDER BY key)
  INTO got FROM registry.rule
  WHERE key IN ('case-writes-need-approval', 'case-updates-need-approval', 'pii-to-approved-model', 'pii-stays-in-canada');
  IF got IS DISTINCT FROM
     'case-updates-need-approval=auro_default:134b798323469d201fab782f81c93bd588772477e81d06d090c87719c8ef1750,'
     'case-writes-need-approval=auro_default:a2711662658a6f06bf1ef65db066e2f0e2f5556fdd11a0f46e665254d750b91e,'
     'pii-stays-in-canada=custom:4d64bfcb484ba5400ac1fbaa9dc5b7e86e2328d9026c300b68c2ea8b82599a3a,'
     'pii-to-approved-model=auro_default:5e2dc03475e3bcc426263273566d63ee494426c8a731bdc63b47d20b41847fe5' THEN
    RAISE EXCEPTION 'upgrade-0.2.0: the moved rules are not the 0.1.0 seed''s, so nothing changed: %', got;
  END IF;

  -- Each grant's Cedar, hashed as the seed hashes it, so any edit on the way refuses.
  SELECT string_agg(key || '=' || encode(sha256(convert_to(condition, 'UTF8')), 'hex'), ',' ORDER BY key) INTO got
  FROM registry.rule
  WHERE key IN ('intake-agent-uses-case-tools', 'applicant-helper-uses-case-tools', 'people-call-case-tools-through-an-agent');
  IF got IS DISTINCT FROM
     'applicant-helper-uses-case-tools=a8e916a68e66c2e0e7274be4c1cd9844104f40c6ba96a8290d7bf560d6b3a88a,'
     'intake-agent-uses-case-tools=8e52d016eb7028082d579d356f6ac2fdc2531759776945ab08f0380c06aea634,'
     'people-call-case-tools-through-an-agent=d4e378a8a1b2876779603d094a8d8ed6385d9796cc0c4d19bc85db533ac9834a' THEN
    RAISE EXCEPTION 'upgrade-0.2.0: the case-tool grants are not the 0.1.0 seed''s, so nothing changed';
  END IF;

  -- The upgrade's own apply. The Authorizer stamps decisions with the newest
  -- applied row, so it starts after every other, even under a pinned seed clock.
  INSERT INTO registry.apply (id, ref, commit_sha, repo, applied_by_id, started_at, finished_at, status, summary)
  SELECT run, NULL, 'upgrade-0.2.0', 'northwind/policy', NULL, t, t, 'applied', '{"rules": 19, "policies": 3}'
  FROM (SELECT greatest(now(), max(started_at) + interval '1 millisecond') AS t FROM registry.apply) AS latest;

  UPDATE registry.rule SET origin = 'custom', last_apply_id = run
  WHERE key IN ('case-writes-need-approval', 'case-updates-need-approval', 'pii-to-approved-model');
  UPDATE registry.rule SET origin = 'auro_default', last_apply_id = run WHERE key = 'pii-stays-in-canada';

  UPDATE registry.rule SET condition = c.condition, last_apply_id = run,
         content_hash = encode(sha256(convert_to(c.condition, 'UTF8')), 'hex')
  FROM (VALUES
    ('intake-agent-uses-case-tools', $cedar$@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$),
    ('applicant-helper-uses-case-tools', $cedar$@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$),
    ('people-call-case-tools-through-an-agent', $cedar$@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource)
when { context.delegated && resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };$cedar$)
  ) AS c (key, condition)
  WHERE registry.rule.key = c.key;

  UPDATE registry.policy SET version = '0.2.0', last_apply_id = run,
         base_version = CASE WHEN origin = 'auro_default' THEN '0.2.0' END,
         content_hash = encode(sha256(convert_to(key || ' 0.2.0', 'UTF8')), 'hex')
  WHERE id IN (starter, models, access);

  -- Each policy's rules in their 0.2.0 order. Rows move between policies by
  -- policy_id, so none is deleted.
  UPDATE registry.policy_rule pr SET policy_id = n.policy_id, position = n.position
  FROM registry.rule ru, (VALUES
    (starter, 'vendor-agents-act-for-a-person', 1), (starter, 'no-pii-export-by-vendor-agents', 2),
    (starter, 'no-pii-reads-by-vendor-agents', 3), (starter, 'reads-only-for-a-held-purpose', 4),
    (models, 'model-approval', 1), (models, 'pii-stays-in-canada', 2),
    (access, 'intake-agent-uses-models', 1), (access, 'intake-agent-writes-cases', 2), (access, 'staff-use-models', 3),
    (access, 'finance-reads', 4), (access, 'vendor-agents-read-for-a-person', 5), (access, 'staff-read-public-and-internal', 6),
    (access, 'intake-agent-uses-case-tools', 7), (access, 'applicant-helper-uses-case-tools', 8),
    (access, 'people-call-case-tools-through-an-agent', 9), (access, 'case-files-stay-in-the-agency', 10),
    (access, 'case-writes-need-approval', 11), (access, 'case-updates-need-approval', 12), (access, 'pii-to-approved-model', 13)
  ) AS n (policy_id, key, position)
  WHERE ru.key = n.key AND pr.rule_id = ru.id AND pr.policy_id IN (starter, models, access);

  RAISE NOTICE 'upgrade-0.2.0: applied as %', run;
END
$upgrade$;

COMMIT;
