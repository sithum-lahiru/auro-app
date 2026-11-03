#!/usr/bin/env python3
"""Generates docs/images/erd.svg: the full entity-relationship diagram for docs/data-model.md,
every table and every column, crow's foot notation.

Run from the repo root:  python3 docs/images/make_erd.py
Header colour = schema. Lines carry the foreign keys, except the two hub targets,
registry.principal and registry.apply, which almost every table points at: those show as a
purple "→ principal" / "→ apply" on the column instead of a line, so the picture stays readable.
Grey "⇢ decision" is a plain uuid with no constraint, because the log is partitioned.
Hand-built SVG, never Mermaid.
"""
import html
from pathlib import Path

FONT = "Helvetica Neue, Helvetica, Arial, sans-serif"
MONO = "SF Mono, Menlo, Consolas, monospace"
OUT = Path(__file__).with_name("erd.svg")

PURPLE = dict(fill="#EEEDFE", stroke="#AFA9EC", labc="#534AB7", txtc="#26215C")
AMBER  = dict(fill="#FAEEDA", stroke="#FAC775", labc="#854F0B", txtc="#412402")
TEAL   = dict(fill="#E1F5EE", stroke="#9FE1CB", labc="#0F6E56", txtc="#04342C")
TDARK  = dict(fill="#085041", stroke="#085041", labc="#FFFFFF", txtc="#FFFFFF")
GREY   = dict(fill="#F1EFE8", stroke="#D3D1C7", labc="#5F5E5A", txtc="#2C2C2A")
SCHEMA_STYLE = {"registry": PURPLE, "decisions": TDARK, "approvals": AMBER, "connect": TEAL,
                "jobs": GREY, "auth": GREY, "evidence": GREY}
LINE, INK, MUTED, REF, NOREF = "#5F5E5A", "#2C2C2A", "#888780", "#534AB7", "#9A9890"

ROW, HEAD, PAD, W_STD = 17, 26, 8, 280
out = []
a = out.append


def esc(s):
    return html.escape(s, quote=False)


# ---- tables ---------------------------------------------------------------------------
class T:
    def __init__(self, schema, name, cols, uniques=(), w=W_STD):
        self.schema, self.name, self.cols, self.uniques, self.w = schema, name, cols, list(uniques), w
        self.x = self.y = 0
        npk = sum(1 for c in cols if "pk" in c[2])
        self.h = HEAD + ROW * len(cols) + (6 if 0 < npk < len(cols) else 0) + (15 * len(self.uniques) + 4 if self.uniques else 0) + PAD

    @property
    def right(self): return self.x + self.w
    @property
    def bottom(self): return self.y + self.h
    @property
    def cx(self): return self.x + self.w / 2

    def row_y(self, col):
        """y of the middle of a column's row, for lines that leave from that column."""
        npk = sum(1 for c in self.cols if "pk" in c[2])
        y = self.y + HEAD
        for i, c in enumerate(self.cols):
            if 0 < npk < len(self.cols) and i == npk:
                y += 6
            if c[0] == col:
                return y + ROW / 2 + 1
            y += ROW
        raise KeyError(f"{self.name}.{col}")

    def draw(self):
        st = SCHEMA_STYLE[self.schema]
        a(f'<rect x="{self.x}" y="{self.y}" width="{self.w}" height="{self.h}" rx="8" fill="#fff" stroke="{st["stroke"]}" stroke-width="1.2"/>')
        a(f'<path d="M{self.x},{self.y+HEAD} h{self.w}" stroke="{st["stroke"]}" stroke-width="1.2"/>')
        a(f'<path d="M{self.x+8},{self.y} h{self.w-16} a8,8 0 0 1 8,8 v{HEAD-8} h-{self.w} v-{HEAD-8} a8,8 0 0 1 8,-8 z" fill="{st["fill"]}"/>')
        a(f'<text x="{self.x+10}" y="{self.y+17}" font-size="12.5" font-weight="700" font-family="{MONO}" fill="{st["labc"]}">'
          f'<tspan fill="{st["labc"]}" opacity="0.7">{self.schema}.</tspan>{esc(self.name)}</text>')
        npk = sum(1 for c in self.cols if "pk" in c[2])
        y = self.y + HEAD
        for i, (name, typ, flags) in enumerate(self.cols):
            if 0 < npk < len(self.cols) and i == npk:
                y += 6
                a(f'<path d="M{self.x},{y-3} h{self.w}" stroke="{st["stroke"]}" stroke-width="0.8"/>')
            ty = y + 12.5
            bold = ' font-weight="700"' if "pk" in flags else ''
            a(f'<text x="{self.x+10}" y="{ty}" font-size="11" font-family="{MONO}" fill="{INK}"{bold}>{esc(name)}</text>')
            if "fk" in flags:
                col, extra = REF, ''
            elif "ref" in flags:
                col, extra = NOREF, ' font-style="italic"'
            else:
                col, extra = MUTED, ''
            a(f'<text x="{self.right-10}" y="{ty}" font-size="10.5" font-family="{MONO}" fill="{col}" text-anchor="end"{extra}>{esc(typ)}</text>')
            if len(name) * 6.6 + len(typ) * 6.3 + 28 > self.w:
                print(f"  WARNING row too wide: {self.name}.{name} {typ}")
            y += ROW
        if self.uniques:
            y += 4
            for u in self.uniques:
                a(f'<text x="{self.x+10}" y="{y+11}" font-size="10" font-style="italic" fill="{MUTED}">{esc(u)}</text>')
                y += 15


def c(name, typ, *flags):
    return (name, typ, flags)


TABLES = {}


def table(schema, name, cols, uniques=(), w=W_STD):
    t = T(schema, name, cols, uniques, w)
    TABLES[name] = t
    return t


PRINCIPAL, APPLY, RES, DEC = "→ principal", "→ apply", "→ resource", "⇢ decision"

# registry
table("registry", "apply", [c("id", "uuid", "pk"), c("ref", "text"), c("commit_sha", "text"), c("repo", "text"),
                            c("applied_by_id", PRINCIPAL, "fk"), c("started_at", "timestamptz"), c("finished_at", "timestamptz"),
                            c("status", "text ✓"), c("summary", "jsonb"), c("error", "text")],
      ["status: running | applied | failed"])
table("registry", "principal", [c("id", "uuid", "pk"), c("type", "vocab.principal_type"), c("key", "text"), c("display_name", "text"),
                                c("source", "vocab.object_source"), c("status", "text ✓"), c("owner_id", PRINCIPAL, "fk"),
                                c("attributes", "jsonb"), c("first_seen_at", "timestamptz"), c("last_apply_id", APPLY, "fk"),
                                c("created_at", "timestamptz"), c("updated_at", "timestamptz"), c("retired_at", "timestamptz")],
      ["unique (key); null for observed rows", "status: active | retired"])
table("registry", "principal_identity", [c("id", "uuid", "pk"), c("principal_id", PRINCIPAL, "fk"), c("issuer", "text"), c("subject", "text"),
                                         c("kind", "text ✓"), c("source", "vocab.object_source"), c("created_at", "timestamptz"),
                                         c("last_seen_at", "timestamptz")],
      ["unique (issuer, subject)", "kind: oidc | vendor"])
table("registry", "group", [c("id", "uuid", "pk"), c("key", "text"), c("display_name", "text"), c("source", "vocab.object_source"),
                            c("status", "text ✓"), c("last_apply_id", APPLY, "fk"), c("created_at", "timestamptz"),
                            c("updated_at", "timestamptz"), c("retired_at", "timestamptz")],
      ["unique (key)"])
table("registry", "group_mapping", [c("group_id", "→ group", "pk", "fk"), c("issuer", "text", "pk"), c("claim_value", "text", "pk")])
table("registry", "group_member", [c("group_id", "→ group", "pk", "fk"), c("principal_id", PRINCIPAL, "pk", "fk"),
                                   c("source", "vocab.object_source", "pk"), c("issuer", "text", "pk"), c("seen_at", "timestamptz")])
table("registry", "resource", [c("id", "uuid", "pk"), c("type", "vocab.resource_type"), c("key", "text"), c("display_name", "text"),
                               c("source", "vocab.object_source"), c("status", "text ✓"), c("system_id", RES, "fk"),
                               c("data_classes", "vocab.data_class[]"), c("residency", "text"), c("coverage", "text[]"),
                               c("owner_id", PRINCIPAL, "fk"), c("attributes", "jsonb"), c("first_seen_at", "timestamptz"),
                               c("last_apply_id", APPLY, "fk"), c("created_at", "timestamptz"), c("updated_at", "timestamptz"),
                               c("retired_at", "timestamptz")],
      ["unique (key)", "status: active | retired"])
table("registry", "model", [c("resource_id", RES, "pk", "fk"), c("family", "text"), c("provider", "text"), c("version", "text"),
                            c("artifact_hash", "text"), c("kind", "text ✓"), c("deployment_kind", "text"), c("region", "text"),
                            c("endpoint", "text")],
      ["one row per pinned deployment", "kind: frontier_api | open_source"])
table("registry", "tool", [c("resource_id", RES, "pk", "fk"), c("connector", "text"), c("tool_name", "text")],
      ["unique (connector, tool_name)"])
table("registry", "model_approval", [c("id", "uuid", "pk"), c("resource_id", RES, "fk"), c("status", "text ✓"),
                                     c("allowed_data_classes", "vocab.data_class[]"), c("conditions", "jsonb"), c("licence_source", "text"),
                                     c("eval_ref", "text"), c("owner_id", PRINCIPAL, "fk"), c("review_by", "date"),
                                     c("apply_id", APPLY, "fk"), c("effective_from", "timestamptz"), c("effective_to", "timestamptz")],
      ["unique (resource_id) where effective_to is null", "status: proposed | approved | deprecated | retired"])
table("registry", "label", [c("id", "uuid", "pk"), c("vendor", "text"), c("account_ref", "text"), c("external_id", "text"),
                            c("name", "text"), c("priority", "int"), c("parent_id", "→ label", "fk"), c("attributes", "jsonb"),
                            c("first_seen_at", "timestamptz"), c("last_seen_at", "timestamptz"), c("retired_at", "timestamptz")],
      ["unique (vendor, account_ref, external_id)"])
table("registry", "label_mapping", [c("id", "uuid", "pk"), c("vendor", "text"), c("account_ref", "text"), c("external_id", "text"),
                                    c("data_class", "vocab.data_class"), c("last_apply_id", APPLY, "fk")],
      ["unique (vendor, account_ref, external_id)", "joins label on the natural key, no FK"])
table("registry", "rule", [c("id", "uuid", "pk"), c("key", "text"), c("origin", "text ✓"), c("action", "vocab.action"),
                           c("effect", "vocab.effect"), c("condition", "text"), c("description", "text"), c("content_hash", "text"),
                           c("status", "text ✓"), c("last_apply_id", APPLY, "fk"), c("created_at", "timestamptz"),
                           c("updated_at", "timestamptz"), c("retired_at", "timestamptz")],
      ["unique (key)", "origin: auro_default | custom"])
table("registry", "policy", [c("id", "uuid", "pk"), c("key", "text"), c("name", "text"), c("origin", "text ✓"), c("base_version", "text"),
                             c("version", "text"), c("maps_to", "text[]"), c("status", "text ✓"), c("content_hash", "text"),
                             c("last_apply_id", APPLY, "fk"), c("created_at", "timestamptz"), c("updated_at", "timestamptz"),
                             c("retired_at", "timestamptz")],
      ["unique (key)", "status: active | not_applied | retired"])
table("registry", "policy_rule", [c("policy_id", "→ policy", "pk", "fk"), c("rule_id", "→ rule", "pk", "fk"), c("position", "int")])
table("registry", "policy_scope", [c("id", "uuid", "pk"), c("policy_id", "→ policy", "fk"), c("target_kind", "text ✓"),
                                   c("target_id", "uuid, by kind", "ref"), c("target_value", "text")],
      ["target_kind: group | principal | resource |", "  data_class | principal_type"])

# decisions
table("decisions", "decision", [c("at", "timestamptz", "pk"), c("id", "uuid", "pk"), c("seq", "bigint, one sequence"),
                                c("entry_point", "vocab.entry_point"), c("kind", "text ✓"), c("actor_id", PRINCIPAL, "fk"),
                                c("on_behalf_of_id", PRINCIPAL, "fk"), c("identification", "vocab.identification"),
                                c("action", "vocab.action"), c("resource_id", RES, "fk"), c("routed_to_id", RES, "fk"),
                                c("data_classes", "vocab.data_class[]"), c("result", "vocab.result"), c("reason", "text"),
                                c("reason_code", "text"), c("winning_rule_id", "→ rule", "fk"), c("winning_policy_id", "→ policy", "fk"),
                                c("matched", "jsonb [{rule, policy, effect}]"), c("apply_id", APPLY, "fk"), c("failure", "boolean"),
                                c("approval_id", "→ approvals.approval", "fk"), c("supersedes_id", DEC, "ref"),
                                c("interaction_id", "→ connect.interaction", "fk"), c("trace_id", "text"), c("refs", "jsonb"),
                                c("findings", "jsonb"), c("usage", "jsonb"), c("latency_ms", "int"), c("prev_hash", "bytea"),
                                c("hash", "bytea")],
      ["partitioned by range (at), one partition a month", "insert only: no update, no delete, trigger-enforced",
       "kind: decision | observation", "indexes: (at), (actor_id, at), (resource_id, at),", "  (result, at), (approval_id), (interaction_id),",
       "  (supersedes_id), gin (matched)"], w=330)

# approvals
table("approvals", "approval", [c("id", "uuid", "pk"), c("status", "text ✓"), c("requested_at", "timestamptz"), c("expires_at", "timestamptz"),
                                c("decided_at", "timestamptz"), c("decided_by_id", PRINCIPAL, "fk"), c("note", "text"),
                                c("actor_id", PRINCIPAL, "fk"), c("on_behalf_of_id", PRINCIPAL, "fk"), c("action", "vocab.action"),
                                c("resource_id", RES, "fk"), c("rule_id", "→ rule", "fk"), c("policy_id", "→ policy", "fk"),
                                c("apply_id", APPLY, "fk"), c("context", "jsonb"), c("pending_decision_id", DEC, "ref"),
                                c("created_at", "timestamptz"), c("updated_at", "timestamptz")],
      ["status: pending | approved | denied |", "  expired | cancelled"])
table("approvals", "approver", [c("approval_id", "→ approval", "pk", "fk"), c("principal_id", PRINCIPAL, "pk", "fk"), c("added_at", "timestamptz")],
      ["the pool; first to act decides"])
table("approvals", "token", [c("id", "uuid", "pk"), c("approval_id", "→ approval", "fk"), c("token_hash", "bytea"), c("issued_at", "timestamptz"),
                             c("expires_at", "timestamptz"), c("used_at", "timestamptz"), c("used_by_decision_id", DEC, "ref")],
      ["unique (token_hash)", "unique (approval_id) where used_at is null"])
table("approvals", "notification", [c("id", "uuid", "pk"), c("approval_id", "→ approval", "fk"), c("approver_id", PRINCIPAL, "fk"),
                                    c("channel", "text"), c("refs", "jsonb"), c("sent_at", "timestamptz"), c("delivered_at", "timestamptz"),
                                    c("responded_at", "timestamptz"), c("response", "jsonb"), c("created_at", "timestamptz")])

# connect
table("connect", "source", [c("id", "uuid", "pk"), c("vendor", "text"), c("kind", "text ✓"), c("account_ref", "text"), c("enabled", "boolean"),
                            c("schedule", "text"), c("cursor", "text"), c("cursor_updated_at", "timestamptz"), c("config", "jsonb"),
                            c("created_at", "timestamptz"), c("updated_at", "timestamptz")],
      ["unique (vendor, kind, account_ref)", "kind: interaction_export | audit | labels | inventory"])
table("connect", "sync_run", [c("id", "uuid", "pk"), c("source_id", "→ source", "fk"), c("job_id", "→ jobs.job", "fk"),
                              c("started_at", "timestamptz"), c("finished_at", "timestamptz"), c("status", "text ✓"), c("cursor_before", "text"),
                              c("cursor_after", "text"), c("records_read", "int"), c("records_written", "int"), c("decisions_written", "int"),
                              c("error", "text")],
      ["status: running | succeeded | failed"])
table("connect", "interaction", [c("id", "uuid", "pk"), c("vendor", "text"), c("account_ref", "text"), c("thread_ref", "text"),
                                 c("message_ref", "text"), c("agent_id", PRINCIPAL, "fk"), c("person_id", PRINCIPAL, "fk"),
                                 c("occurred_at", "timestamptz"), c("status", "text ✓"), c("match_method", "text ✓"),
                                 c("items", "jsonb [{ref, resource_id, labels…}]"), c("provisional_decision_id", DEC, "ref"),
                                 c("confirmed_decision_id", DEC, "ref"), c("first_seen_at", "timestamptz"), c("confirmed_at", "timestamptz"),
                                 c("updated_at", "timestamptz")],
      ["unique (vendor, account_ref, thread_ref, message_ref)", "status: provisional | confirmed | unmatched | unverified",
       "match_method: ids | user_time | none"], w=320)

# jobs, auth, evidence
table("jobs", "job", [c("id", "uuid", "pk"), c("kind", "text"), c("payload", "jsonb"), c("idempotency_key", "text"), c("run_at", "timestamptz"),
                      c("status", "text ✓"), c("attempts", "int"), c("max_attempts", "int, default 5"), c("locked_by", "text"),
                      c("locked_until", "timestamptz"), c("last_error", "text"), c("created_at", "timestamptz"),
                      c("started_at", "timestamptz"), c("finished_at", "timestamptz")],
      ["unique (idempotency_key); index (status, run_at)", "status: queued | running | succeeded | failed | dead"])
table("auth", "session", [c("id", "bytea, hash of the cookie", "pk"), c("principal_id", PRINCIPAL, "fk"),
                          c("identity_id", "→ principal_identity", "fk"), c("roles", "text[]"), c("created_at", "timestamptz"),
                          c("expires_at", "timestamptz"), c("last_seen_at", "timestamptz"), c("data", "jsonb, never a token")])
table("evidence", "pack", [c("id", "uuid", "pk"), c("pack_key", "text"), c("period_start", "date"), c("period_end", "date"),
                           c("requested_by_id", PRINCIPAL, "fk"), c("apply_id", APPLY, "fk"), c("job_id", "→ jobs.job", "fk"),
                           c("status", "text ✓"), c("storage_key", "text"), c("sha256", "bytea"), c("manifest", "jsonb"),
                           c("created_at", "timestamptz"), c("finished_at", "timestamptz")],
      ["status: queued | generating | ready | failed"])
table("evidence", "access_review", [c("id", "uuid", "pk"), c("period_start", "date"), c("period_end", "date"), c("status", "text ✓"),
                                    c("reviewer_id", PRINCIPAL, "fk"), c("signed_off_at", "timestamptz"), c("snapshot_key", "text"),
                                    c("pack_id", "→ pack", "fk"), c("created_at", "timestamptz")],
      ["status: open | signed_off"])

# ---- layout ----------------------------------------------------------------------------
GAPY = 36
C1, C2, C3, C4, C5 = 60, 380, 700, 1020, 1340
RTOP = 124


def stack(x, y, names):
    for n in names:
        t = TABLES[n]
        t.x, t.y = x, y
        y = t.bottom + GAPY
    return y - GAPY


b1 = stack(C1, RTOP, ["apply", "principal", "principal_identity"])
b2 = stack(C2, RTOP, ["group", "group_mapping", "group_member"])
b3 = stack(C3, RTOP, ["resource", "model", "tool"])
b4 = stack(C4, RTOP, ["model_approval", "label", "label_mapping"])
b5 = stack(C5, RTOP, ["rule", "policy", "policy_rule", "policy_scope"])
REG_BOTTOM = max(b1, b2, b3, b4, b5) + 30
R2 = REG_BOTTOM + 80           # row 2 regions start here; the corridor between is 80 tall
T2 = R2 + 44
stack(60, T2, ["session"])
stack(420, T2, ["source"])
stack(740, T2, ["sync_run"])
stack(1060, T2, ["interaction"])
stack(1460, T2, ["decision"])
stack(1860, T2, ["approval"])
stack(2180, T2, ["approver", "token", "notification"])
AUTH_BOTTOM = TABLES["session"].bottom + 30
CONNECT_BOTTOM = max(TABLES[n].bottom for n in ("source", "sync_run", "interaction")) + 30
DEC_BOTTOM = TABLES["decision"].bottom + 30
APR_BOTTOM = max(TABLES[n].bottom for n in ("approval", "approver", "token", "notification")) + 30
R3 = max(AUTH_BOTTOM, CONNECT_BOTTOM) + 50
T3 = R3 + 44
stack(60, T3, ["job"])
stack(420, T3, ["pack"])
stack(740, T3, ["access_review"])
JOBS_BOTTOM = TABLES["job"].bottom + 30
EVI_BOTTOM = max(TABLES["pack"].bottom, TABLES["access_review"].bottom) + 30
W = 2520
H = max(JOBS_BOTTOM, EVI_BOTTOM, DEC_BOTTOM, APR_BOTTOM) + 40

# corridor y values between the registry region and row 2
CY = [REG_BOTTOM + 14 + 10 * i for i in range(6)]
CY3 = CONNECT_BOTTOM + 25     # between connect and row 3


def region(x, y, w, h, title, sub=None):
    a(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="14" fill="#F8F8F6" stroke="#DDDBD3"/>')
    a(f'<text x="{x+16}" y="{y+22}" font-size="11.5" font-weight="700" letter-spacing="1.4" fill="#888780">{esc(title)}</text>')
    if sub:
        a(f'<text x="{x+16+len(title)*9.8+8}" y="{y+22}" font-size="11" fill="#A09E96">{esc(sub)}</text>')


# ---- lines -----------------------------------------------------------------------------
def mark_many(p, d):
    """Crow's foot at p, with d the unit direction leaving the table."""
    x, y = p
    dx, dy = d
    px, py = -dy, dx          # perpendicular
    qx, qy = x + 12 * dx, y + 12 * dy
    for k in (-5, 0, 5):
        a(f'<path d="M{qx},{qy} L{x + k*px},{y + k*py}" stroke="{LINE}" stroke-width="1.3" fill="none"/>')


def mark_one(p, d):
    x, y = p
    dx, dy = d
    px, py = -dy, dx
    qx, qy = x + 8 * dx, y + 8 * dy
    a(f'<path d="M{qx - 5*px},{qy - 5*py} L{qx + 5*px},{qy + 5*py}" stroke="{LINE}" stroke-width="1.5"/>')


def direction(p, q):
    dx, dy = q[0] - p[0], q[1] - p[1]
    n = max(abs(dx), abs(dy)) or 1
    return (dx / n, dy / n)


def link(points, src="many", dst="one"):
    d = " ".join(f"L{x},{y}" for x, y in points[1:])
    a(f'<path d="M{points[0][0]},{points[0][1]} {d}" fill="none" stroke="{LINE}" stroke-width="1.3"/>')
    (mark_many if src == "many" else mark_one)(points[0], direction(points[0], points[1]))
    (mark_many if dst == "many" else mark_one)(points[-1], direction(points[-1], points[-2]))


def self_loop(t, col, side="left"):
    y0 = t.row_y(col)
    y1 = t.y + 12
    if side == "left":
        x, xo = t.x, t.x - 12
    else:
        x, xo = t.right, t.right + 12
    link([(x, y0), (xo, y0), (xo, y1), (x, y1)])


def draw_links():
    tb = TABLES
    pr, pi, grp, gm, gmem = tb["principal"], tb["principal_identity"], tb["group"], tb["group_mapping"], tb["group_member"]
    res, mdl, tl, ma, lab = tb["resource"], tb["model"], tb["tool"], tb["model_approval"], tb["label"]
    rl, pol, prl, ps = tb["rule"], tb["policy"], tb["policy_rule"], tb["policy_scope"]
    dec, apr, apv, tok, ntf = tb["decision"], tb["approval"], tb["approver"], tb["token"], tb["notification"]
    src, run, itx = tb["source"], tb["sync_run"], tb["interaction"]
    job, ses, pk, ar = tb["job"], tb["session"], tb["pack"], tb["access_review"]

    # registry, internal
    link([(pi.x + 140, pi.y), (pi.x + 140, pr.bottom)])
    link([(gm.x + 140, gm.y), (gm.x + 140, grp.bottom)])
    link([(gmem.right, gmem.y + 16), (gmem.right + 12, gmem.y + 16), (gmem.right + 12, grp.bottom + 18),
          (grp.x + 220, grp.bottom + 18), (grp.x + 220, grp.bottom)])
    link([(gmem.x, gmem.row_y("principal_id")), (pr.right, gmem.row_y("principal_id"))])
    link([(mdl.x + 140, mdl.y), (mdl.x + 140, res.bottom)], src="one")
    link([(tl.right, tl.y + 16), (tl.right + 12, tl.y + 16), (tl.right + 12, res.bottom + 18),
          (res.x + 220, res.bottom + 18), (res.x + 220, res.bottom)], src="one")
    link([(ma.x, ma.row_y("resource_id")), (res.right, ma.row_y("resource_id"))])
    link([(prl.x + 100, prl.y), (prl.x + 100, pol.bottom)])
    link([(prl.right, prl.y + 16), (prl.right + 12, prl.y + 16), (prl.right + 12, rl.bottom + 18),
          (rl.x + 200, rl.bottom + 18), (rl.x + 200, rl.bottom)])
    link([(ps.x, ps.y + 16), (ps.x - 18, ps.y + 16), (ps.x - 18, pol.bottom + 18), (pol.x + 80, pol.bottom + 18), (pol.x + 80, pol.bottom)])
    self_loop(pr, "owner_id", "left")
    self_loop(res, "system_id", "left")
    self_loop(lab, "parent_id", "right")

    # decisions → registry, through the corridor
    gx, gx2 = dec.x - 32, dec.x - 48          # gutter verticals left of the decision table
    for col in ("resource_id", "routed_to_id"):
        link([(dec.x, dec.row_y(col)), (gx, dec.row_y(col)), (gx, CY[0]), (res.right + 24, CY[0]),
              (res.right + 24, res.y + 280), (res.right, res.y + 280)])
    link([(dec.x, dec.row_y("winning_rule_id")), (gx, dec.row_y("winning_rule_id")), (gx, CY[1]), (rl.right + 56, CY[1]),
          (rl.right + 56, rl.y + 100), (rl.right, rl.y + 100)])
    link([(dec.x, dec.row_y("winning_policy_id")), (gx, dec.row_y("winning_policy_id")), (gx, CY[2]), (pol.right + 40, CY[2]),
          (pol.right + 40, pol.y + 20), (pol.right, pol.y + 20)])
    link([(dec.right, dec.row_y("approval_id")), (dec.right + 32, dec.row_y("approval_id")), (dec.right + 32, apr.y + 12), (apr.x, apr.y + 12)])
    link([(dec.x, dec.row_y("interaction_id")), (gx2, dec.row_y("interaction_id")), (gx2, itx.y + 12), (itx.right, itx.y + 12)])

    # approvals → registry
    ax = apr.x - 32
    link([(apr.x, apr.row_y("resource_id")), (ax, apr.row_y("resource_id")), (ax, CY[3]), (res.right + 32, CY[3]),
          (res.right + 32, res.y + 295), (res.right, res.y + 295)])
    link([(apr.x, apr.row_y("rule_id")), (ax, apr.row_y("rule_id")), (ax, CY[4]), (rl.right + 48, CY[4]),
          (rl.right + 48, rl.y + 115), (rl.right, rl.y + 115)])
    link([(apr.x, apr.row_y("policy_id")), (ax, apr.row_y("policy_id")), (ax, CY[5]), (pol.right + 32, CY[5]),
          (pol.right + 32, pol.y + 35), (pol.right, pol.y + 35)])
    for t in (apv, tok, ntf):
        link([(t.x, t.row_y("approval_id")), (t.x - 20, t.row_y("approval_id")), (t.x - 20, apr.y + 12), (apr.right, apr.y + 12)])

    # connect, jobs, auth, evidence
    link([(run.x, run.row_y("source_id")), (run.x - 20, run.row_y("source_id")), (run.x - 20, src.y + 12), (src.right, src.y + 12)])
    link([(run.x, run.row_y("job_id")), (run.x - 12, run.row_y("job_id")), (run.x - 12, CY3), (job.right + 48, CY3),
          (job.right + 48, job.y + 8), (job.right, job.y + 8)])
    link([(pk.x, pk.row_y("job_id")), (job.right + 32, pk.row_y("job_id")), (job.right + 32, job.y + 18), (job.right, job.y + 18)])
    link([(ar.x, ar.row_y("pack_id")), (ar.x - 20, ar.row_y("pack_id")), (ar.x - 20, pk.y + 12), (pk.right, pk.y + 12)])
    link([(ses.x + 230, ses.y), (ses.x + 230, pi.bottom)])
    link([(ses.right, ses.row_y("principal_id")), (ses.right + 28, ses.row_y("principal_id")), (ses.right + 28, pr.bottom + 18),
          (pr.x + 220, pr.bottom + 18), (pr.x + 220, pr.bottom)])


# ---- legend and vocab ------------------------------------------------------------------
def vocab_and_legend(x, y):
    region(x, y, W - 40 - x, REG_BOTTOM - y, "VOCAB", "enum types for the closed vocabulary (ADR-009), and how to read the picture")
    enums = [("principal_type", "person | app | agent | vendor_agent"), ("resource_type", "model | data_source | tool | system"),
             ("action", "invoke | read | write | call | export"), ("data_class", "phi | pii | pci | internal | public"),
             ("effect", "allow | deny | require_approval | route | redact"), ("result", "allow | deny | pending"),
             ("entry_point", "gateway | hook | connect"), ("identification", "signed | asserted | observed"),
             ("object_source", "declared | observed | seeded")]
    bx, by, bw = x + 20, y + 40, 400
    bh = HEAD + ROW * len(enums) + PAD
    a(f'<rect x="{bx}" y="{by}" width="{bw}" height="{bh}" rx="8" fill="#fff" stroke="{PURPLE["stroke"]}"/>')
    a(f'<path d="M{bx+8},{by} h{bw-16} a8,8 0 0 1 8,8 v{HEAD-8} h-{bw} v-{HEAD-8} a8,8 0 0 1 8,-8 z" fill="{PURPLE["fill"]}"/>')
    a(f'<text x="{bx+10}" y="{by+17}" font-size="12.5" font-weight="700" font-family="{MONO}" fill="{PURPLE["labc"]}">vocab.*</text>')
    yy = by + HEAD
    for n, v in enums:
        a(f'<text x="{bx+10}" y="{yy+12.5}" font-size="11" font-family="{MONO}" fill="{INK}">{n}</text>')
        a(f'<text x="{bx+bw-10}" y="{yy+12.5}" font-size="10.5" font-family="{MONO}" fill="{MUTED}" text-anchor="end">{esc(v)}</text>')
        yy += ROW
    # legend
    lx, ly = bx, by + bh + 36
    a(f'<text x="{lx}" y="{ly}" font-size="11.5" font-weight="700" letter-spacing="1.4" fill="#888780">HOW TO READ IT</text>')
    ly += 24
    items = [
        ("many", "crow's foot: the table holding the foreign key, many rows"),
        ("one", "bar: the referenced table, one row"),
        ("oneone", "bar at both ends: a one-to-one extension of a resource"),
        ("loop", "a loop: the table references itself"),
    ]
    for kind, text in items:
        if kind == "many":
            link([(lx, ly - 4), (lx + 44, ly - 4)], src="many", dst="one")
        elif kind == "one":
            link([(lx + 44, ly - 4), (lx, ly - 4)], src="many", dst="one")
        elif kind == "oneone":
            link([(lx, ly - 4), (lx + 44, ly - 4)], src="one", dst="one")
        else:
            a(f'<path d="M{lx+10},{ly-10} L{lx},{ly-10} L{lx},{ly+2} L{lx+10},{ly+2}" fill="none" stroke="{LINE}" stroke-width="1.3"/>')
            mark_many((lx + 10, ly - 10), (-1, 0))
            mark_one((lx + 10, ly + 2), (-1, 0))
        a(f'<text x="{lx+56}" y="{ly}" font-size="11.5" fill="{INK}">{esc(text)}</text>')
        ly += 24
    ly += 4
    a(f'<text x="{lx}" y="{ly}" font-size="10.5" font-family="{MONO}" fill="{REF}">→ principal   → apply</text>')
    a(f'<text x="{lx+170}" y="{ly}" font-size="11.5" fill="{INK}">a foreign key to the two hub tables, shown as text, not a line, so the picture stays readable</text>')
    ly += 22
    a(f'<text x="{lx}" y="{ly}" font-size="10.5" font-family="{MONO}" fill="{REF}">→ group</text>')
    a(f'<text x="{lx+170}" y="{ly}" font-size="11.5" fill="{INK}">any other foreign key; the line carries it</text>')
    ly += 22
    a(f'<text x="{lx}" y="{ly}" font-size="10.5" font-family="{MONO}" font-style="italic" fill="{NOREF}">⇢ decision</text>')
    a(f'<text x="{lx+170}" y="{ly}" font-size="11.5" fill="{INK}">a plain uuid with no constraint: the decision log is partitioned, so nothing points at it</text>')
    ly += 22
    a(f'<text x="{lx}" y="{ly}" font-size="10.5" font-family="{MONO}" fill="{MUTED}">text ✓</text>')
    a(f'<text x="{lx+170}" y="{ly}" font-size="11.5" fill="{INK}">a lifecycle status: text with a check constraint; the values are listed under the table</text>')
    ly += 22
    a(f'<text x="{lx}" y="{ly}" font-size="10.5" font-family="{MONO}" font-weight="700" fill="{INK}">bold</text>')
    a(f'<text x="{lx+170}" y="{ly}" font-size="11.5" fill="{INK}">primary key, above the divider. Every id is a UUIDv7 made in Go</text>')
    ly += 30
    a(f'<text x="{lx}" y="{ly}" font-size="11.5" fill="{MUTED}">Header colour is the schema. Who writes each schema is the grants table in docs/data-model.md.</text>')
    ly += 18
    a(f'<text x="{lx}" y="{ly}" font-size="11.5" fill="{MUTED}">28 tables, 9 enum types, 3 database roles: auro_migrate, auro_registry, auro_authorizer.</text>')


# ---- assemble ---------------------------------------------------------------------------
a(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" font-family="{FONT}">')
a(f'<rect width="{W}" height="{H}" fill="#fff"/>')
a(f'<text x="40" y="40" font-size="22" font-weight="700" fill="{INK}">Auro data model: the full ERD</text>')
a(f'<text x="40" y="60" font-size="12.5" fill="{MUTED}">Every table and column in docs/data-model.md. Draft for team review, 2 November 2026. Regenerate with python3 docs/images/make_erd.py</text>')

region(40, 80, 1600, REG_BOTTOM - 80, "REGISTRY", "who and what exists, and the rules as last applied. Declared rows come from auro apply, observed rows from runtime")
vocab_and_legend(1680, 80)
region(40, R2, 320, AUTH_BOTTOM - R2, "AUTH", "console sessions")
region(400, R2, 1000, CONNECT_BOTTOM - R2, "CONNECT", "adapter state, Go-owned, reached by Python through the API")
region(1440, R2, 360, DEC_BOTTOM - R2, "DECISIONS", "the log")
region(1840, R2, 640, APR_BOTTOM - R2, "APPROVALS", "pending decisions waiting for a person")
region(40, R3, 320, JOBS_BOTTOM - R3, "JOBS", "the queue, ADR-027")
region(400, R3, 640, EVI_BOTTOM - R3, "EVIDENCE", "thin until Sprint 3")

draw_links()
for t in TABLES.values():
    t.draw()
a('</svg>')
OUT.write_text("\n".join(out), encoding="utf-8")
print(f"wrote {OUT} ({W}x{H}); {len(TABLES)} tables")
