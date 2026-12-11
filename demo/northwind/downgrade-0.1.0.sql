-- Reverses upgrade-0.2.0.sql, putting the packs back at 0.1.0, after the final
-- PR's commit is reverted. Run it as auro_migrate:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f demo/northwind/downgrade-0.1.0.sql
-- It runs in one transaction, records its own apply, and refuses, changing
-- nothing, unless the rows are as the 0.2.0 seed or the upgrade left them. It
-- deletes no row, the upgrade's apply included.
BEGIN;

SET LOCAL ROLE auro_migrate;

-- Hold off any apply or console edit until this commits, so the checks below
-- still hold when the rows change.
LOCK TABLE registry.rule, registry.policy, registry.policy_rule, registry.apply IN SHARE ROW EXCLUSIVE MODE;

DO $downgrade$
DECLARE
  starter CONSTANT uuid := '5eed0800-0000-4000-8000-000000000001';
  models  CONSTANT uuid := '5eed0800-0000-4000-8000-000000000002';
  access  CONSTANT uuid := '5eed0800-0000-4000-8000-000000000003';
  run     uuid := gen_random_uuid();
  got     text;
BEGIN
  SELECT string_agg(p.key || '@' || p.version || ':' || coalesce(r.keys, ''), ' ' ORDER BY p.key) INTO got
  FROM registry.policy p
  LEFT JOIN LATERAL (
    SELECT string_agg(ru.key, ',' ORDER BY pr.position) AS keys
    FROM registry.policy_rule pr JOIN registry.rule ru ON ru.id = pr.rule_id
    WHERE pr.policy_id = p.id) r ON true
  WHERE p.id IN (starter, models, access);
  IF got IS DISTINCT FROM
     'approved-models@0.2.0:model-approval,pii-stays-in-canada '
     'northwind-access@0.2.0:intake-agent-uses-models,intake-agent-writes-cases,staff-use-models,finance-reads,'
       'vendor-agents-read-for-a-person,staff-read-public-and-internal,intake-agent-uses-case-tools,'
       'applicant-helper-uses-case-tools,people-call-case-tools-through-an-agent,case-files-stay-in-the-agency,'
       'case-writes-need-approval,case-updates-need-approval,pii-to-approved-model '
     'privacy-act-starter@0.2.0:vendor-agents-act-for-a-person,no-pii-export-by-vendor-agents,no-pii-reads-by-vendor-agents,'
       'reads-only-for-a-held-purpose' THEN
    RAISE EXCEPTION 'downgrade-0.1.0: the policies are not as the 0.2.0 seed left them, so nothing changed: %', got;
  END IF;

  -- Each moved rule's origin, and its Cedar hashed as the seed hashes it. The move
  -- keeps the Cedar, so the hashes are the same either way.
  SELECT string_agg(key || '=' || origin || ':' || encode(sha256(convert_to(condition, 'UTF8')), 'hex'), ',' ORDER BY key)
  INTO got FROM registry.rule
  WHERE key IN ('case-writes-need-approval', 'case-updates-need-approval', 'pii-to-approved-model', 'pii-stays-in-canada');
  IF got IS DISTINCT FROM
     'case-updates-need-approval=custom:134b798323469d201fab782f81c93bd588772477e81d06d090c87719c8ef1750,'
     'case-writes-need-approval=custom:a2711662658a6f06bf1ef65db066e2f0e2f5556fdd11a0f46e665254d750b91e,'
     'pii-stays-in-canada=auro_default:4d64bfcb484ba5400ac1fbaa9dc5b7e86e2328d9026c300b68c2ea8b82599a3a,'
     'pii-to-approved-model=custom:5e2dc03475e3bcc426263273566d63ee494426c8a731bdc63b47d20b41847fe5' THEN
    RAISE EXCEPTION 'downgrade-0.1.0: the moved rules are not the 0.2.0 seed''s, so nothing changed: %', got;
  END IF;

  -- Each grant's Cedar, hashed as the seed hashes it, so any edit on the way refuses.
  SELECT string_agg(key || '=' || encode(sha256(convert_to(condition, 'UTF8')), 'hex'), ',' ORDER BY key) INTO got
  FROM registry.rule
  WHERE key IN ('intake-agent-uses-case-tools', 'applicant-helper-uses-case-tools', 'people-call-case-tools-through-an-agent');
  IF got IS DISTINCT FROM
     'applicant-helper-uses-case-tools=77c6fbf61dceb3b528f3206a1946b1288714e0df063dfc2b8aaac8f3ba289cb7,'
     'intake-agent-uses-case-tools=b993231f0e3ce7bf002df267eee862ffccd8a5d2c9de1deb0fec7d4eaac9de4f,'
     'people-call-case-tools-through-an-agent=1550772dad9b505f3f8ee00fac9d6b33518423c6058095a5e9f532aeed653e99' THEN
    RAISE EXCEPTION 'downgrade-0.1.0: the case-tool grants are not the 0.2.0 seed''s, so nothing changed';
  END IF;

  INSERT INTO registry.apply (id, ref, commit_sha, repo, applied_by_id, started_at, finished_at, status, summary)
  SELECT run, NULL, 'downgrade-0.1.0', 'northwind/policy', NULL, t, t, 'applied', '{"rules": 19, "policies": 3}'
  FROM (SELECT greatest(now(), max(started_at) + interval '1 millisecond') AS t FROM registry.apply) AS latest;

  UPDATE registry.rule SET origin = 'auro_default', last_apply_id = run
  WHERE key IN ('case-writes-need-approval', 'case-updates-need-approval', 'pii-to-approved-model');
  UPDATE registry.rule SET origin = 'custom', last_apply_id = run WHERE key = 'pii-stays-in-canada';

  UPDATE registry.rule SET condition = c.condition, last_apply_id = run,
         content_hash = encode(sha256(convert_to(c.condition, 'UTF8')), 'hex')
  FROM (VALUES
    ('intake-agent-uses-case-tools', $cedar$@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource in system::"case-system");$cedar$),
    ('applicant-helper-uses-case-tools', $cedar$@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource in system::"case-system");$cedar$),
    ('people-call-case-tools-through-an-agent', $cedar$@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource in system::"case-system")
when { context.delegated };$cedar$)
  ) AS c (key, condition)
  WHERE registry.rule.key = c.key;

  UPDATE registry.policy SET version = '0.1.0', last_apply_id = run,
         base_version = CASE WHEN origin = 'auro_default' THEN '0.1.0' END,
         content_hash = encode(sha256(convert_to(key || ' 0.1.0', 'UTF8')), 'hex')
  WHERE id IN (starter, models, access);

  UPDATE registry.policy_rule pr SET policy_id = n.policy_id, position = n.position
  FROM registry.rule ru, (VALUES
    (starter, 'vendor-agents-act-for-a-person', 1), (starter, 'no-pii-export-by-vendor-agents', 2),
    (starter, 'no-pii-reads-by-vendor-agents', 3), (starter, 'reads-only-for-a-held-purpose', 4),
    (starter, 'case-writes-need-approval', 5), (starter, 'case-updates-need-approval', 6),
    (models, 'pii-to-approved-model', 1), (models, 'model-approval', 2),
    (access, 'intake-agent-uses-models', 1), (access, 'intake-agent-writes-cases', 2), (access, 'staff-use-models', 3),
    (access, 'finance-reads', 4), (access, 'vendor-agents-read-for-a-person', 5), (access, 'staff-read-public-and-internal', 6),
    (access, 'pii-stays-in-canada', 7), (access, 'intake-agent-uses-case-tools', 8),
    (access, 'applicant-helper-uses-case-tools', 9), (access, 'people-call-case-tools-through-an-agent', 10),
    (access, 'case-files-stay-in-the-agency', 11)
  ) AS n (policy_id, key, position)
  WHERE ru.key = n.key AND pr.rule_id = ru.id AND pr.policy_id IN (starter, models, access);

  RAISE NOTICE 'downgrade-0.1.0: applied as %', run;
END
$downgrade$;

COMMIT;
