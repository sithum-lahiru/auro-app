#!/usr/bin/env python3
"""Generates docs/images/data-model.svg, the hand-built diagram for docs/data-model.md.

Run from the repo root:  python3 docs/images/make_data_model.py
Same palette as the team diagrams: purple = written by apply from the policy repo,
teal = written by the kernel at runtime, amber = written through the API by adapters.
"""
import html
from pathlib import Path

FONT = "Helvetica Neue, Helvetica, Arial, sans-serif"
W, H = 1320, 1050
OUT = Path(__file__).with_name("data-model.svg")

# palette (shared with the other team diagrams)
PURPLE = dict(fill="#EEEDFE", stroke="#AFA9EC", labc="#534AB7", txtc="#26215C")
AMBER  = dict(fill="#FAEEDA", stroke="#FAC775", labc="#854F0B", txtc="#412402")
TEAL   = dict(fill="#E1F5EE", stroke="#9FE1CB", labc="#0F6E56", txtc="#04342C")
TDARK  = dict(fill="#085041", stroke="#085041", labc="#9FE1CB", txtc="#FFFFFF")
GREY   = dict(fill="#F1EFE8", stroke="#D3D1C7", labc="#5F5E5A", txtc="#2C2C2A")
LINE, LIGHT = "#5F5E5A", "#9FE1CB"

out = []
a = out.append


def esc(s):
    return html.escape(s, quote=False)


def region(x, y, w, h, title):
    a(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="14" fill="#F7F7F5" stroke="#D9D7CF"/>')
    a(f'<text x="{x+16}" y="{y+22}" font-size="11" font-weight="600" letter-spacing="1.2" fill="#888780">{esc(title)}</text>')


def card(x, y, w, name, lines, st, lh=17, size=12):
    """A table card: bold name, then one field group per line. Returns the height."""
    h = 32 + lh * len(lines) + 8
    a(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{st["fill"]}" stroke="{st["stroke"]}"/>')
    a(f'<text x="{x+12}" y="{y+21}" font-size="13" font-weight="600" fill="{st["labc"]}">{esc(name)}</text>')
    for i, l in enumerate(lines):
        a(f'<text x="{x+12}" y="{y+40+lh*i}" font-size="{size}" fill="{st["txtc"]}">{esc(l)}</text>')
    return h


def chip(x, y, w, name, fields, st):
    """A one-line table: name in bold, fields after it. Height 30."""
    a(f'<rect x="{x}" y="{y}" width="{w}" height="30" rx="8" fill="{st["fill"]}" stroke="{st["stroke"]}"/>')
    a(f'<text x="{x+10}" y="{y+19}" font-size="12"><tspan font-weight="600" fill="{st["labc"]}">{esc(name)}</tspan>'
      f'<tspan dx="8" fill="{st["txtc"]}" font-size="11">{esc(fields)}</tspan></text>')
    return 30


def path(d, light=False, dashed=False, arrow=True):
    col = LIGHT if light else LINE
    dd = ' stroke-dasharray="5 4"' if dashed else ''
    me = f' marker-end="url(#{"arrL" if light else "arr"})"' if arrow else ''
    a(f'<path d="{d}" fill="none" stroke="{col}" stroke-width="1.5"{dd}{me}/>')


def note(x, y, lines, size=11, color="#5F5E5A"):
    for i, l in enumerate(lines):
        a(f'<text x="{x}" y="{y+15*i}" font-size="{size}" fill="{color}">{esc(l)}</text>')


# ---------------------------------------------------------------- frame
a(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" font-family="{FONT}">')
a('<title>Auro data model: eight schemas, what writes each one, and how decisions point at the rest</title>')
a('<defs>'
  f'<marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0 L10 5 L0 10 z" fill="{LINE}"/></marker>'
  f'<marker id="arrL" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0 L10 5 L0 10 z" fill="{LIGHT}"/></marker>'
  '</defs>')
a(f'<rect width="{W}" height="{H}" fill="#FFFFFF"/>')
a('<text x="40" y="34" font-size="13" fill="#888780">Auro · data model · one Postgres database, eight schemas</text>')

# legend
lx = 470
for st, label in ((PURPLE, "apply writes, from the policy repo"),
                  (TEAL, "the kernel writes at runtime"),
                  (AMBER, "adapters write, through the API"),
                  (GREY, "link or extension")):
    a(f'<rect x="{lx}" y="23" width="14" height="14" rx="3" fill="{st["fill"]}" stroke="{st["stroke"]}"/>')
    a(f'<text x="{lx+20}" y="34" font-size="12" fill="#5F5E5A">{esc(label)}</text>')
    lx += 20 + len(label) * 6.2 + 26

TOP, MAINH = 56, 790          # the three main regions share a top and a height
BOTTOM = TOP + MAINH          # 846

# ---------------------------------------------------------------- registry
RX, RW = 40, 436
region(RX, TOP, RW, MAINH, "REGISTRY · inventory and the rules as last applied")
CA, CAW = 56, 184          # supporting column
CB, CBW = 276, 188         # what decisions point at
STEP = 32 + 17 * 3 + 8 + 12

# column B: the five things a decision references
y = TOP + 36
yb_apply = y
card(CB, y, CBW, "apply", ["commit_sha · ref · repo", "applied_by · started · finished", "status · summary"], PURPLE); y += STEP
yb_principal = y
card(CB, y, CBW, "principal", ["type · key · display_name", "source · status · owner", "attributes · first_seen_at"], PURPLE); y += STEP
yb_resource = y
card(CB, y, CBW, "resource", ["type · key · system", "data_classes[] · residency", "coverage[] · owner · status"], PURPLE); y += STEP
yb_rule = y
card(CB, y, CBW, "rule", ["key · origin · action · effect", "condition · description", "content_hash · status"], PURPLE); y += STEP
yb_policy = y
card(CB, y, CBW, "policy", ["key · origin · status", "version · base_version", "maps_to[] · content_hash"], PURPLE); y += STEP


def to_b(cy, ty):
    """light arrow from a column A row (right edge, y=cy) to column B (left edge, y=ty)"""
    mid = CA + CAW + 18
    path(f"M{CA+CAW+3} {cy} L{mid} {cy} L{mid} {ty} L{CB-3} {ty}", light=True)


# column A: supporting tables, top to bottom
ya = TOP + 36
h = card(CA, ya, CAW, "principal_identity", ["issuer · subject · kind"], TEAL); to_b(ya+16, yb_principal+20); ya += h + 8
h = card(CA, ya, CAW, "group", ["key · display_name", "source · status"], PURPLE); ya += h + 8
h = card(CA, ya, CAW, "group_mapping", ["issuer · claim_value"], PURPLE); ya += h + 8
h = card(CA, ya, CAW, "group_member", ["principal · source · seen_at"], TEAL); ya += h + 8
chip(CA, ya, CAW, "model", "family · version · region", PURPLE); to_b(ya+15, yb_resource+16); ya += 38
chip(CA, ya, CAW, "tool", "connector · tool_name", PURPLE); to_b(ya+15, yb_resource+30); ya += 38
h = card(CA, ya, CAW, "model_approval", ["status · allowed_classes[]", "conditions · review_by", "effective_from · to"], PURPLE); to_b(ya+16, yb_resource+44); ya += h + 8
h = card(CA, ya, CAW, "label", ["vendor · account · external_id", "name · priority · parent"], AMBER); ya += h + 8
h = card(CA, ya, CAW, "label_mapping", ["external_id → data_class"], PURPLE)
path(f"M{CA+40} {ya-1} L{CA+40} {ya-8}", light=True, dashed=True); ya += h + 8
h = card(CA, ya, CAW, "policy_rule", ["policy · rule · position"], GREY); to_b(ya+16, yb_policy+16); ya += h + 8
h = card(CA, ya, CAW, "policy_scope", ["target_kind · target"], GREY); to_b(ya+16, yb_policy+30); ya += h + 8

# ---------------------------------------------------------------- decisions
DX, DW = 500, 330
region(DX, TOP, DW, MAINH, "DECISIONS · the log, insert only")
dfields = [
    "at · seq · entry_point · kind",
    "actor → principal",
    "on_behalf_of → principal",
    "identification: signed | asserted | observed",
    "action · resource → resource",
    "routed_to → resource",
    "data_classes[]",
    "result · reason · reason_code",
    "winning_rule → rule",
    "winning_policy → policy",
    "matched[] {rule, policy, effect}",
    "apply → apply · failure",
    "approval → approval",
    "supersedes → decision",
    "interaction → interaction",
    "trace_id · latency_ms · usage",
    "refs {vendor join keys}",
    "findings {field names, hashes, domains}",
    "prev_hash · hash",
]
DCX, DCY, DCW = 516, TOP + 36, 298
LH = 18
dh = card(DCX, DCY, DCW, "decision", dfields, TDARK, lh=LH)
ny = DCY + dh + 22
note(DCX, ny, ["Partitioned by month on at. Roles get insert and select;",
               "a trigger refuses update and delete.",
               "No table has a foreign key to this one.",
               "A correction is a new row that supersedes the old."])
ey = ny + 15 * 4 + 14
card(DCX, ey, DCW, "scene 2 as one row",
     ["entry_point: hook · kind: decision",
      "actor: Applicant helper (vendor_agent)",
      "on_behalf_of: a Finance user (person)",
      "identification: asserted",
      "action: call · resource: the send-email tool",
      "data_classes: {pii} · result: deny",
      "winning_rule: rule 4",
      "winning_policy: Privacy Act starter",
      "apply: the apply record in force",
      "refs: correlation, conversation and plan ids",
      "findings: field names and the recipient domain"], GREY)


def frow(i):
    """y of the middle of decision field i."""
    return DCY + 40 + LH * i - 4


# arrows from decision fields to column B cards (elbow through the gutter)
GUT = 488
targets = [(1, yb_principal), (2, yb_principal), (4, yb_resource), (5, yb_resource),
           (8, yb_rule), (9, yb_policy), (11, yb_apply)]
for i, ty in targets:
    fy = frow(i)
    cy = ty + 20 + (6 if i in (2, 5) else 0)
    path(f"M{DCX-3} {fy} L{GUT} {fy} L{GUT} {cy} L{CB+CBW+3} {cy}")

# self loop: supersedes
sy = frow(13)
path(f"M{DCX+DCW+3} {sy-6} L{DCX+DCW+22} {sy-6} L{DCX+DCW+22} {sy+8} L{DCX+DCW+3} {sy+8}")

# ---------------------------------------------------------------- right column: approvals, connect, auth
AX, AW = 854, 426
AY, AH = TOP, 268
region(AX, AY, AW, AH, "APPROVALS · pending decisions waiting for a person")
ACX, ACY, ACW = 870, AY + 36, 196
card(ACX, ACY, ACW, "approval", ["status · requested · expires", "actor · on_behalf_of", "action · resource", "rule · policy · apply", "decided_by · decided_at · note", "context · pending_decision"], TEAL)
cx = ACX + ACW + 28
cy = ACY
chip(cx, cy, 196, "approver", "the pool · principal", TEAL); path(f"M{cx-3} {cy+15} L{ACX+ACW+3} {cy+15}", light=True); cy += 44
h = card(cx, cy, 196, "token", ["token_hash · issued · expires", "used_at · used_by_decision"], TEAL); path(f"M{cx-3} {cy+16} L{ACX+ACW+3} {cy+16}", light=True); cy += h + 10
h = card(cx, cy, 196, "notification", ["approver · channel · sent", "refs · response"], TEAL); path(f"M{cx-3} {cy+16} L{ACX+ACW+3} {cy+16}", light=True)
fy = frow(12)
path(f"M{DCX+DCW+3} {fy} L{AX-14} {fy} L{AX-14} {ACY+20} L{ACX-3} {ACY+20}")

CY, CH = AY + AH + 16, 356
region(AX, CY, AW, CH, "CONNECT · state for adapters that read vendor APIs")
sy0 = CY + 36
chip(870, sy0, 394, "source", "vendor · kind · account · cursor · config", AMBER)
chip(870, sy0 + 36, 394, "sync_run", "source · job · started · finished · status · counts", AMBER)
path(f"M{870+30} {sy0+36-1} L{870+30} {sy0+30+3}", light=True)
ICY = sy0 + 36 + 46
ih = card(870, ICY, 394, "interaction", ["vendor · account · thread_ref · message_ref",
                                           "agent → principal · person → principal · occurred_at",
                                           "status: provisional | confirmed | unmatched | unverified",
                                           "match_method: ids | user_time | none",
                                           "items[] {ref, resource, labels_at_read, label_at_check}",
                                           "provisional_decision · confirmed_decision"], AMBER)
note(870, ICY + ih + 22, ["Upserted by Connect through the API on the vendor keys.",
                           "Each pass appends a decision row; the second supersedes the first."])
fy = frow(14)
path(f"M{DCX+DCW+3} {fy} L{AX-14} {fy} L{AX-14} {ICY+20} L{870-3} {ICY+20}")

UY = CY + CH + 16
UH = BOTTOM - UY
region(AX, UY, AW, UH, "AUTH · console sessions")
card(870, UY + 36, 394, "session", ["principal · identity · roles[] · created · expires · last_seen", "data (never an IdP token) · id is a hash of the cookie"], TEAL)

# ---------------------------------------------------------------- bottom row
BY = BOTTOM + 20
region(40, BY, 400, 160, "JOBS · ADR-027")
card(56, BY+36, 368, "job", ["kind · payload · idempotency_key", "run_at · status · attempts · max_attempts", "locked_by · locked_until · last_error"], TEAL)
region(460, BY, 820, 160, "EVIDENCE · thin until Sprint 3")
card(476, BY+36, 392, "pack", ["pack_key · period_start · period_end · status", "storage_key · sha256 · manifest", "requested_by · apply · job"], TEAL)
card(888, BY+36, 376, "access_review", ["period_start · period_end · status", "reviewer · signed_off_at · snapshot_key", "pack"], TEAL)

a('</svg>')
OUT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"wrote {OUT} ({W}x{H})")
