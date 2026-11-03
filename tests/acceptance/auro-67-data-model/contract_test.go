//go:build acceptance

package datamodel

// Everything here is copied out of contract.sql, because the final PR archives that
// file and moves it (design.md, Test strategy). It is read by hand against the
// contract, so a typo here is a typo in what done means.

// contractColumnsSQL formats information_schema.columns as the lines of
// contractColumns, leaving out the partitions of decisions.decision.
const contractColumnsSQL = `
	SELECT c.table_schema::text || '.' || c.table_name::text
	       || ' ' || c.column_name::text
	       || ' ' || CASE WHEN c.udt_schema::text = 'pg_catalog' THEN c.udt_name::text
	                      ELSE c.udt_schema::text || '.' || c.udt_name::text END
	       || ' ' || c.is_nullable::text
	FROM information_schema.columns c
	WHERE c.table_schema::text = ANY($1::text[])
	  AND NOT EXISTS (
	    SELECT 1
	    FROM pg_inherits i
	    JOIN pg_class p ON p.oid = i.inhrelid
	    JOIN pg_namespace n ON n.oid = p.relnamespace
	    WHERE i.inhparent = 'decisions.decision'::regclass
	      AND n.nspname::text = c.table_schema::text
	      AND p.relname::text = c.table_name::text
	  )`

// contractColumns is every column in contract.sql: table, column, type as
// information_schema's udt_name gives it, and is_nullable. Primary key columns are
// NOT NULL whether or not the contract says so. Array types start with an underscore.
const contractColumns = `
registry.apply id uuid NO
registry.apply ref text YES
registry.apply commit_sha text NO
registry.apply repo text YES
registry.apply applied_by_id uuid YES
registry.apply started_at timestamptz NO
registry.apply finished_at timestamptz YES
registry.apply status text NO
registry.apply summary jsonb YES
registry.apply error text YES
registry.principal id uuid NO
registry.principal type vocab.principal_type NO
registry.principal key text YES
registry.principal display_name text YES
registry.principal source vocab.object_source NO
registry.principal status text NO
registry.principal owner_id uuid YES
registry.principal attributes jsonb NO
registry.principal first_seen_at timestamptz YES
registry.principal last_apply_id uuid YES
registry.principal created_at timestamptz NO
registry.principal updated_at timestamptz NO
registry.principal retired_at timestamptz YES
registry.principal_identity id uuid NO
registry.principal_identity principal_id uuid NO
registry.principal_identity issuer text NO
registry.principal_identity subject text NO
registry.principal_identity kind text NO
registry.principal_identity source vocab.object_source NO
registry.principal_identity created_at timestamptz NO
registry.principal_identity last_seen_at timestamptz YES
registry.group id uuid NO
registry.group key text NO
registry.group display_name text YES
registry.group source vocab.object_source NO
registry.group status text NO
registry.group last_apply_id uuid YES
registry.group created_at timestamptz NO
registry.group updated_at timestamptz NO
registry.group retired_at timestamptz YES
registry.group_mapping group_id uuid NO
registry.group_mapping issuer text NO
registry.group_mapping claim_value text NO
registry.group_member group_id uuid NO
registry.group_member principal_id uuid NO
registry.group_member source vocab.object_source NO
registry.group_member issuer text NO
registry.group_member seen_at timestamptz NO
registry.resource id uuid NO
registry.resource type vocab.resource_type NO
registry.resource key text YES
registry.resource display_name text YES
registry.resource source vocab.object_source NO
registry.resource status text NO
registry.resource system_id uuid YES
registry.resource data_classes vocab._data_class NO
registry.resource residency text YES
registry.resource coverage _text YES
registry.resource owner_id uuid YES
registry.resource attributes jsonb NO
registry.resource first_seen_at timestamptz YES
registry.resource last_apply_id uuid YES
registry.resource created_at timestamptz NO
registry.resource updated_at timestamptz NO
registry.resource retired_at timestamptz YES
registry.model resource_id uuid NO
registry.model family text NO
registry.model provider text NO
registry.model version text YES
registry.model artifact_hash text YES
registry.model kind text YES
registry.model deployment_kind text YES
registry.model region text YES
registry.model endpoint text YES
registry.tool resource_id uuid NO
registry.tool connector text NO
registry.tool tool_name text NO
registry.model_approval id uuid NO
registry.model_approval resource_id uuid NO
registry.model_approval status text NO
registry.model_approval allowed_data_classes vocab._data_class NO
registry.model_approval conditions jsonb NO
registry.model_approval licence_source text YES
registry.model_approval eval_ref text YES
registry.model_approval owner_id uuid YES
registry.model_approval review_by date YES
registry.model_approval apply_id uuid YES
registry.model_approval effective_from timestamptz NO
registry.model_approval effective_to timestamptz YES
registry.label id uuid NO
registry.label vendor text NO
registry.label account_ref text NO
registry.label external_id text NO
registry.label name text YES
registry.label priority int4 YES
registry.label parent_id uuid YES
registry.label attributes jsonb NO
registry.label first_seen_at timestamptz YES
registry.label last_seen_at timestamptz YES
registry.label retired_at timestamptz YES
registry.label_mapping id uuid NO
registry.label_mapping vendor text NO
registry.label_mapping account_ref text NO
registry.label_mapping external_id text NO
registry.label_mapping data_class vocab.data_class NO
registry.label_mapping last_apply_id uuid YES
registry.rule id uuid NO
registry.rule key text NO
registry.rule origin text NO
registry.rule action vocab.action YES
registry.rule effect vocab.effect YES
registry.rule condition text YES
registry.rule description text YES
registry.rule content_hash text NO
registry.rule status text NO
registry.rule last_apply_id uuid YES
registry.rule created_at timestamptz NO
registry.rule updated_at timestamptz NO
registry.rule retired_at timestamptz YES
registry.policy id uuid NO
registry.policy key text NO
registry.policy name text YES
registry.policy origin text NO
registry.policy base_version text YES
registry.policy version text YES
registry.policy maps_to _text YES
registry.policy status text NO
registry.policy content_hash text NO
registry.policy last_apply_id uuid YES
registry.policy created_at timestamptz NO
registry.policy updated_at timestamptz NO
registry.policy retired_at timestamptz YES
registry.policy_rule policy_id uuid NO
registry.policy_rule rule_id uuid NO
registry.policy_rule position int4 YES
registry.policy_scope id uuid NO
registry.policy_scope policy_id uuid NO
registry.policy_scope target_kind text NO
registry.policy_scope target_id uuid YES
registry.policy_scope target_value text YES
jobs.job id uuid NO
jobs.job kind text NO
jobs.job payload jsonb NO
jobs.job idempotency_key text YES
jobs.job run_at timestamptz NO
jobs.job status text NO
jobs.job attempts int4 NO
jobs.job max_attempts int4 NO
jobs.job locked_by text YES
jobs.job locked_until timestamptz YES
jobs.job last_error text YES
jobs.job created_at timestamptz NO
jobs.job started_at timestamptz YES
jobs.job finished_at timestamptz YES
approvals.approval id uuid NO
approvals.approval status text NO
approvals.approval requested_at timestamptz NO
approvals.approval expires_at timestamptz NO
approvals.approval decided_at timestamptz YES
approvals.approval decided_by_id uuid YES
approvals.approval note text YES
approvals.approval actor_id uuid NO
approvals.approval on_behalf_of_id uuid YES
approvals.approval action vocab.action NO
approvals.approval resource_id uuid YES
approvals.approval rule_id uuid YES
approvals.approval policy_id uuid YES
approvals.approval apply_id uuid YES
approvals.approval context jsonb NO
approvals.approval pending_decision_id uuid YES
approvals.approval created_at timestamptz NO
approvals.approval updated_at timestamptz NO
approvals.approver approval_id uuid NO
approvals.approver principal_id uuid NO
approvals.approver added_at timestamptz NO
approvals.token id uuid NO
approvals.token approval_id uuid NO
approvals.token token_hash bytea NO
approvals.token issued_at timestamptz NO
approvals.token expires_at timestamptz NO
approvals.token used_at timestamptz YES
approvals.token used_by_decision_id uuid YES
approvals.notification id uuid NO
approvals.notification approval_id uuid NO
approvals.notification approver_id uuid NO
approvals.notification channel text NO
approvals.notification refs jsonb NO
approvals.notification sent_at timestamptz YES
approvals.notification delivered_at timestamptz YES
approvals.notification responded_at timestamptz YES
approvals.notification response jsonb YES
approvals.notification created_at timestamptz NO
connect.source id uuid NO
connect.source vendor text NO
connect.source kind text NO
connect.source account_ref text NO
connect.source enabled bool NO
connect.source schedule text YES
connect.source cursor text YES
connect.source cursor_updated_at timestamptz YES
connect.source config jsonb NO
connect.source created_at timestamptz NO
connect.source updated_at timestamptz NO
connect.sync_run id uuid NO
connect.sync_run source_id uuid NO
connect.sync_run job_id uuid YES
connect.sync_run started_at timestamptz NO
connect.sync_run finished_at timestamptz YES
connect.sync_run status text NO
connect.sync_run cursor_before text YES
connect.sync_run cursor_after text YES
connect.sync_run records_read int4 YES
connect.sync_run records_written int4 YES
connect.sync_run decisions_written int4 YES
connect.sync_run error text YES
connect.interaction id uuid NO
connect.interaction vendor text NO
connect.interaction account_ref text NO
connect.interaction thread_ref text NO
connect.interaction message_ref text NO
connect.interaction agent_id uuid YES
connect.interaction person_id uuid YES
connect.interaction occurred_at timestamptz YES
connect.interaction status text NO
connect.interaction match_method text YES
connect.interaction items jsonb NO
connect.interaction provisional_decision_id uuid YES
connect.interaction confirmed_decision_id uuid YES
connect.interaction first_seen_at timestamptz NO
connect.interaction confirmed_at timestamptz YES
connect.interaction updated_at timestamptz NO
decisions.decision id uuid NO
decisions.decision seq int8 NO
decisions.decision at timestamptz NO
decisions.decision entry_point vocab.entry_point NO
decisions.decision kind text NO
decisions.decision actor_id uuid NO
decisions.decision on_behalf_of_id uuid YES
decisions.decision identification vocab.identification NO
decisions.decision action vocab.action NO
decisions.decision resource_id uuid YES
decisions.decision routed_to_id uuid YES
decisions.decision data_classes vocab._data_class NO
decisions.decision result vocab.result NO
decisions.decision reason text NO
decisions.decision reason_code text YES
decisions.decision winning_rule_id uuid YES
decisions.decision winning_policy_id uuid YES
decisions.decision matched jsonb NO
decisions.decision apply_id uuid YES
decisions.decision failure bool NO
decisions.decision approval_id uuid YES
decisions.decision supersedes_id uuid YES
decisions.decision interaction_id uuid YES
decisions.decision trace_id text YES
decisions.decision refs jsonb NO
decisions.decision findings jsonb NO
decisions.decision usage jsonb YES
decisions.decision latency_ms int4 YES
decisions.decision prev_hash bytea YES
decisions.decision hash bytea YES
auth.session id bytea NO
auth.session principal_id uuid NO
auth.session identity_id uuid NO
auth.session roles _text NO
auth.session created_at timestamptz NO
auth.session expires_at timestamptz NO
auth.session last_seen_at timestamptz YES
auth.session data jsonb NO
evidence.pack id uuid NO
evidence.pack pack_key text NO
evidence.pack period_start date NO
evidence.pack period_end date NO
evidence.pack requested_by_id uuid YES
evidence.pack apply_id uuid YES
evidence.pack job_id uuid YES
evidence.pack status text NO
evidence.pack storage_key text YES
evidence.pack sha256 bytea YES
evidence.pack manifest jsonb NO
evidence.pack created_at timestamptz NO
evidence.pack finished_at timestamptz YES
evidence.access_review id uuid NO
evidence.access_review period_start date NO
evidence.access_review period_end date NO
evidence.access_review status text NO
evidence.access_review reviewer_id uuid YES
evidence.access_review signed_off_at timestamptz YES
evidence.access_review snapshot_key text YES
evidence.access_review pack_id uuid YES
evidence.access_review created_at timestamptz NO
`

type enumType struct {
	name   string
	values []string
}

// contractEnums is migration 3, in the contract's order.
var contractEnums = []enumType{
	{"vocab.principal_type", []string{"person", "app", "agent", "vendor_agent"}},
	{"vocab.resource_type", []string{"model", "data_source", "tool", "system"}},
	{"vocab.action", []string{"invoke", "read", "write", "call", "export"}},
	{"vocab.data_class", []string{"phi", "pii", "pci", "internal", "public"}},
	{"vocab.effect", []string{"allow", "deny", "require_approval", "route", "redact"}},
	{"vocab.result", []string{"allow", "deny", "pending"}},
	{"vocab.entry_point", []string{"gateway", "hook", "connect"}},
	{"vocab.identification", []string{"signed", "asserted", "observed"}},
	{"vocab.object_source", []string{"declared", "observed", "seeded"}},
}

// tableGrants is what each service role holds on one table, in the letters of
// privilegesSQL. An empty string is nothing at all.
type tableGrants struct {
	table      string
	registry   string
	authorizer string
}

// contractGrants is the default privileges of migration 2 plus the per-table grants
// of migrations 4 and 6, table by table. The Authorizer's U on approvals.token is
// the column grant; the column test checks it covers only the two columns.
var contractGrants = []tableGrants{
	{`registry.apply`, "SIU", "S"},
	{`registry.principal`, "SIU", "SI"},
	{`registry.principal_identity`, "SIU", "SI"},
	{`registry."group"`, "SIU", "S"},
	{`registry.group_mapping`, "SIUD", "S"},
	{`registry.group_member`, "SIUD", "S"},
	{`registry.resource`, "SIU", "S"},
	{`registry.model`, "SIU", "S"},
	{`registry.tool`, "SIU", "S"},
	{`registry.model_approval`, "SIU", "S"},
	{`registry.label`, "SIU", "S"},
	{`registry.label_mapping`, "SIUD", "S"},
	{`registry.rule`, "SIU", "S"},
	{`registry.policy`, "SIU", "S"},
	{`registry.policy_rule`, "SIUD", "S"},
	{`registry.policy_scope`, "SIUD", "S"},
	{`jobs.job`, "SIUD", ""},
	{`approvals.approval`, "SIU", "S"},
	{`approvals.approver`, "SIU", ""},
	{`approvals.token`, "SIUD", "SU"},
	{`approvals.notification`, "SIU", ""},
	{`connect.source`, "SIU", ""},
	{`connect.sync_run`, "SIU", ""},
	{`connect.interaction`, "SIU", ""},
	{`decisions.decision`, "S", "SI"},
	{`auth.session`, "SIUD", ""},
	{`evidence.pack`, "SIU", ""},
	{`evidence.access_review`, "SIU", ""},
}

// authorizerSchemas is the Authorizer's half of migration 2's USAGE grants. The
// registry role has USAGE on all eight.
var authorizerSchemas = []string{"approvals", "decisions", "registry", "vocab"}

// privilegesSQL spells out what a role holds on a table: Select, Insert, Update,
// Delete, Truncate, References and triGger, in that order. The column-aware check
// is used wherever a privilege can be granted on one column.
const privilegesSQL = `
	SELECT concat(
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'SELECT') THEN 'S' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'INSERT') THEN 'I' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'UPDATE') THEN 'U' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'DELETE') THEN 'D' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRUNCATE') THEN 'T' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'REFERENCES') THEN 'R' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRIGGER') THEN 'G' END
	)`
