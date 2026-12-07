-- The approvals inbox (ADR-028). `make generate` turns these into internal/queries,
-- which nothing outside this area can import. Both queries select the same
-- columns, so a GetApproval row converts to a ListApprovals row. They read only
-- the registry columns a reference needs: ids, types, names, keys, descriptions
-- and versions (AURO-64's design.md).

-- name: ListApprovals :many
-- Newest first, with any of statuses (AURO-162), so the Decided and All tabs
-- page across several. paged is false on the first page, and the after values
-- are then ignored.
-- can_decide is IsApprover's rule for viewer_id, on a pending approval unexpired
-- at at (AURO-238), so a page is still one query.
SELECT a.id, a.status, a.requested_at, a.expires_at, a.decided_at, a.action::text AS action, a.pending_decision_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version,
       grp.id AS approver_group_id, grp.key AS approver_group_key, grp.display_name AS approver_group_name,
       (a.status = 'pending' AND a.expires_at > @at::timestamptz AND EXISTS (
          SELECT 1 FROM approvals.approver ap
          JOIN registry.principal p ON p.id = ap.principal_id
          WHERE ap.approval_id = a.id AND ap.principal_id = @viewer_id::uuid
            AND p.type = 'person' AND p.status = 'active'
       ))::boolean AS can_decide
FROM approvals.approval a
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
LEFT JOIN registry.policy pol ON pol.id = a.policy_id
LEFT JOIN registry."group" grp ON grp.id = a.approver_group_id
WHERE a.status = ANY(@statuses::text[]) AND (NOT @paged::boolean OR (a.requested_at, a.id) < (@after_at::timestamptz, @after_id::uuid))
ORDER BY a.requested_at DESC, a.id DESC
LIMIT @row_limit;

-- name: CountPending :one
-- The console's approvals waiting (AURO-162): the Pending tab's rows, by the same
-- predicate, so tile and tab agree.
SELECT count(*)::int AS pending FROM approvals.approval WHERE status = 'pending';

-- name: GetApproval :one
-- ListApprovals' columns, so its row converts to one.
SELECT a.id, a.status, a.requested_at, a.expires_at, a.decided_at, a.action::text AS action, a.pending_decision_id,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, rule.key AS rule_key, rule.description AS rule_description,
       pol.id AS policy_id, pol.key AS policy_key, pol.name AS policy_name, pol.version AS policy_version,
       grp.id AS approver_group_id, grp.key AS approver_group_key, grp.display_name AS approver_group_name,
       (a.status = 'pending' AND a.expires_at > @at::timestamptz AND EXISTS (
          SELECT 1 FROM approvals.approver ap
          JOIN registry.principal p ON p.id = ap.principal_id
          WHERE ap.approval_id = a.id AND ap.principal_id = @viewer_id::uuid
            AND p.type = 'person' AND p.status = 'active'
       ))::boolean AS can_decide
FROM approvals.approval a
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
LEFT JOIN registry.policy pol ON pol.id = a.policy_id
LEFT JOIN registry."group" grp ON grp.id = a.approver_group_id
WHERE a.id = @id;

-- name: InsertApproval :exec
-- Opens an approval as auro_authorizer, in the pending decision's transaction
-- (ADR-032). The context holds only the decision's reason, for the card. The
-- approver group is the gate's active @approvers group, or null with none.
INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, on_behalf_of_id, action, resource_id,
                                rule_id, policy_id, apply_id, context, pending_decision_id, approver_group_id,
                                created_at, updated_at)
VALUES (@id, 'pending', @requested_at, @expires_at, @actor_id, sqlc.narg('on_behalf_of_id'), CAST(@action::text AS vocab.action),
        sqlc.narg('resource_id'), @rule_id, @policy_id, @apply_id, jsonb_build_object('reason', @reason::text),
        @pending_decision_id, (SELECT id FROM registry."group" WHERE key = @group_key::text AND status = 'active'),
        @requested_at, @requested_at);

-- name: InsertPool :execrows
-- The approval's pool, in the same transaction: every active person in the
-- active group, once each, less the actor and the person acted for. A person
-- can be a member through several sources. It returns no rows, because
-- auro_authorizer can't read approvals.approver.
INSERT INTO approvals.approver (approval_id, principal_id, added_at)
SELECT DISTINCT @approval_id::uuid, p.id, @added_at::timestamptz
FROM registry."group" g
JOIN registry.group_member m ON m.group_id = g.id
JOIN registry.principal p ON p.id = m.principal_id
WHERE g.key = @group_key AND g.status = 'active'
  AND p.type = 'person' AND p.status = 'active'
  AND p.id <> @actor_id::uuid
  AND p.id IS DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid;

-- name: GetCard :one
-- The approval a card belongs to, and the approver it went to.
SELECT approval_id, approver_id FROM approvals.notification WHERE id = @id;

-- name: PrincipalForIdentity :one
SELECT principal_id FROM registry.principal_identity WHERE issuer = @issuer AND subject = @subject;

-- name: ExpireDue :execrows
-- Every pending approval whose expiry isn't after now.
UPDATE approvals.approval SET status = 'expired', updated_at = @now
WHERE status = 'pending' AND expires_at <= @now;

-- name: LockApproval :one
-- Deciding, as auro_registry. The row stays locked until the decision commits,
-- so two people deciding at once take turns, and the second sees the first's.
SELECT status, expires_at FROM approvals.approval WHERE id = @id FOR UPDATE;

-- name: IsApprover :one
-- Whether the principal is an active person in the approval's pool.
SELECT EXISTS (
  SELECT 1
  FROM approvals.approver a
  JOIN registry.principal p ON p.id = a.principal_id
  WHERE a.approval_id = @approval_id AND a.principal_id = @principal_id
    AND p.type = 'person' AND p.status = 'active'
);

-- name: IsCardFor :one
-- Whether the notification is this approval's card to this approver.
SELECT EXISTS (
  SELECT 1 FROM approvals.notification WHERE id = @id AND approval_id = @approval_id AND approver_id = @approver_id
);

-- name: SetDecision :exec
UPDATE approvals.approval
SET status = @status, decided_at = @decided_at, decided_by_id = @decided_by_id, note = sqlc.narg('note'),
    updated_at = @decided_at
WHERE id = @id;

-- name: InsertToken :exec
-- The token a retry uses, which names its approval (ADR-032).
INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
VALUES (@id, @approval_id, @token_hash, @issued_at, @expires_at);

-- name: SetResponse :exec
-- The answer a channel verified: the verb and the channel's own refs to it.
UPDATE approvals.notification
SET responded_at = @responded_at,
    response = jsonb_build_object('verb', @verb::text, 'answer_ref', @answer_ref::text,
                                  'conversation_ref', @conversation_ref::text)
WHERE id = @id;

-- name: MissingCards :many
-- Every approver of a pending, unexpired approval who has no row on the
-- channel yet. Only the notifier holding the lock reads and fills these, so two
-- never race.
SELECT ap.approval_id, ap.principal_id AS approver_id
FROM approvals.approver ap
JOIN approvals.approval a ON a.id = ap.approval_id
WHERE a.status = 'pending' AND a.expires_at > @now::timestamptz
  AND NOT EXISTS (
    SELECT 1 FROM approvals.notification n
    WHERE n.approval_id = ap.approval_id AND n.approver_id = ap.principal_id AND n.channel = @channel::text
  )
ORDER BY ap.approval_id, ap.principal_id;

-- name: InsertCards :exec
-- The missing rows, in one statement, with ids made in Go, as every Auro id is
-- (docs/data-model.md). The three arrays are the same length, and unnest in a
-- select list walks them in step.
INSERT INTO approvals.notification (id, approval_id, approver_id, channel, created_at)
SELECT unnest(@ids::uuid[]), unnest(@approval_ids::uuid[]), unnest(@approver_ids::uuid[]), @channel::text, @now::timestamptz;

-- name: DueCards :many
-- Every row on the channel not yet sent whose approval is still pending and
-- unexpired, with what its card shows: ids, types, names, keys and the reason,
-- never content (ADR-022).
SELECT n.id AS notification_id, a.id AS approval_id, n.approver_id,
       a.requested_at, a.expires_at, a.action::text AS action, coalesce(a.context ->> 'reason', '')::text AS reason,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, coalesce(rule.key, '')::text AS rule_key, rule.description AS rule_description
FROM approvals.notification n
JOIN approvals.approval a ON a.id = n.approval_id
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
WHERE n.channel = @channel::text AND n.sent_at IS NULL AND a.status = 'pending' AND a.expires_at > @now::timestamptz
ORDER BY a.requested_at, n.id;

-- name: IdentitiesOf :many
-- Every identity the approvers hold, for each card's recipient.
SELECT principal_id, issuer, subject FROM registry.principal_identity
WHERE principal_id = ANY(@principal_ids::uuid[])
ORDER BY principal_id, issuer, subject;

-- name: SetSent :execrows
-- A card the channel accepted, delivered or not, with the channel's own refs.
UPDATE approvals.notification
SET sent_at = @now::timestamptz, delivered_at = CASE WHEN @delivered::boolean THEN @now::timestamptz END, refs = @refs::jsonb
WHERE id = @id AND sent_at IS NULL;

-- name: DueUpdates :many
-- Every delivered card on the channel, pressed or not, whose update isn't
-- recorded and whose approval closed after @since (now less UpdateWithin), with
-- what its outcome shows: ids, types, names and keys, never content (ADR-022).
-- An expired approval closed at its expires_at, because ExpireDue leaves
-- decided_at null (AURO-193).
SELECT n.id AS notification_id, a.id AS approval_id, n.refs, a.status::text AS status,
       coalesce(a.decided_at, a.expires_at)::timestamptz AS closed_at,
       a.decided_at, a.action::text AS action,
       decider.id AS decided_by_id, coalesce(decider.type::text, '')::text AS decided_by_type, decider.display_name AS decided_by_name,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       obo.id AS on_behalf_of_id, coalesce(obo.type::text, '')::text AS on_behalf_of_type, obo.display_name AS on_behalf_of_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name,
       rule.id AS rule_id, coalesce(rule.key, '')::text AS rule_key, rule.description AS rule_description
FROM approvals.notification n
JOIN approvals.approval a ON a.id = n.approval_id
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.principal decider ON decider.id = a.decided_by_id
LEFT JOIN registry.principal obo ON obo.id = a.on_behalf_of_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN registry.rule rule ON rule.id = a.rule_id
WHERE n.channel = @channel::text AND n.delivered_at IS NOT NULL AND n.refs <> '{}'::jsonb
  AND n.update_sent_at IS NULL
  AND a.status IN ('approved', 'denied', 'expired')
  AND coalesce(a.decided_at, a.expires_at) > @since::timestamptz
ORDER BY closed_at, n.id;

-- name: SetUpdateSent :execrows
-- A card's update the channel accepted, shown or not (AURO-193).
UPDATE approvals.notification SET update_sent_at = @now::timestamptz
WHERE id = @id AND update_sent_at IS NULL;

-- name: LiveApproval :one
-- The Authorizer's side (AURO-30). The approved approval a retry names, while its
-- token is live, bound to the request. One indexed read by token_hash.
SELECT a.id FROM approvals.token t JOIN approvals.approval a ON a.id = t.approval_id
WHERE t.token_hash = @token_hash AND t.used_at IS NULL AND t.expires_at > @at
  AND a.status = 'approved' AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id;

-- name: FittingApprovals :many
-- The same, with no token named. Two rows are enough to know it's ambiguous.
SELECT a.id FROM approvals.approval a JOIN approvals.token t ON t.approval_id = a.id
WHERE t.used_at IS NULL AND t.expires_at > @at AND a.status = 'approved'
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id
ORDER BY a.id LIMIT 2;

-- name: WaitingApproval :one
-- The newest approval still waiting for an answer that binds the request, so a
-- call held again before anyone answers reuses it rather than open another.
SELECT a.id FROM approvals.approval a
WHERE a.status = 'pending' AND a.expires_at > @at
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id
ORDER BY a.requested_at DESC, a.id DESC LIMIT 1;

-- name: UseToken :execrows
-- Single use: a second retry blocks on the row lock, then finds used_at set and
-- matches nothing, so the trigger that freezes a used token never fires. It
-- checks the binding again, against the ids the allow row records.
UPDATE approvals.token t SET used_at = @at, used_by_decision_id = @decision_id
FROM approvals.approval a
WHERE a.id = t.approval_id AND t.approval_id = @approval_id
  AND t.used_at IS NULL AND t.expires_at > @at AND a.status = 'approved'
  AND a.actor_id = @actor_id
  AND a.on_behalf_of_id IS NOT DISTINCT FROM sqlc.narg('on_behalf_of_id')::uuid
  AND a.action = CAST(@action::text AS vocab.action) AND a.resource_id = @resource_id;

-- name: InsertNotice :exec
-- The notice to the person the approval acted for, if it names one who is still
-- an active person, and only once it's approved or denied (AURO-163). Decide
-- runs it in the decision's transaction, so only a decision made through Auro
-- gets one, and a seeded approval never does.
INSERT INTO approvals.requester_notice (id, approval_id, person_id, created_at)
SELECT @id, a.id, p.id, @now::timestamptz
FROM approvals.approval a
JOIN registry.principal p ON p.id = a.on_behalf_of_id AND p.type = 'person' AND p.status = 'active'
WHERE a.id = @approval_id AND a.status IN ('approved', 'denied');

-- name: DueNotices :many
-- Every unsent notice made since @since (now less RetryWindow), with what it
-- shows: ids, types, names and the outcome, never content (ADR-022). An
-- approved notice whose token is already used isn't due: the person has
-- already asked again. With no token row, an approved notice looks unused.
-- Nothing deletes tokens today. A cleanup that ever does must delete only
-- expired ones, which can no longer have a notice due.
SELECT n.id AS notice_id, a.id AS approval_id, n.person_id, a.status::text AS status,
       n.created_at AS decided_at, t.expires_at AS retry_expires_at, a.action::text AS action,
       decider.id AS decided_by_id, decider.type::text AS decided_by_type, decider.display_name AS decided_by_name,
       actor.id AS actor_id, actor.type::text AS actor_type, actor.display_name AS actor_name,
       res.id AS resource_id, coalesce(res.type::text, '')::text AS resource_type, res.display_name AS resource_name
FROM approvals.requester_notice n
JOIN approvals.approval a ON a.id = n.approval_id
JOIN registry.principal decider ON decider.id = a.decided_by_id
JOIN registry.principal actor ON actor.id = a.actor_id
LEFT JOIN registry.resource res ON res.id = a.resource_id
LEFT JOIN approvals.token t ON t.approval_id = a.id
WHERE n.sent_at IS NULL AND n.created_at > @since::timestamptz
  AND (a.status = 'denied' OR (a.status = 'approved' AND t.used_at IS NULL))
ORDER BY n.created_at, n.id;

-- name: SetTold :execrows
-- A notice the channel accepted, delivered or not, with the channel and its refs.
UPDATE approvals.requester_notice
SET channel = @channel::text, sent_at = @now::timestamptz,
    delivered_at = CASE WHEN @delivered::boolean THEN @now::timestamptz END, refs = @refs::jsonb
WHERE id = @id AND sent_at IS NULL;
