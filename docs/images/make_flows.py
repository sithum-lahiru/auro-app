#!/usr/bin/env python3
"""Generates docs/images/flow-*.svg: one swimlane diagram per demo scene, plus the two
setup flows every scene depends on. Companion to docs/data-model.md.

Run from the repo root:  python3 docs/images/make_flows.py
Lane colours: grey = a person or the client's own agent, amber = a vendor or an adopted
component, purple = an Auro Go binary, teal = an Auro Python service, dark teal = Postgres.
Hand-built SVG, never Mermaid.
"""
import html
from pathlib import Path

FONT = "Helvetica Neue, Helvetica, Arial, sans-serif"
MONO = "SF Mono, Menlo, Consolas, monospace"
HERE = Path(__file__).parent

PURPLE = dict(fill="#EEEDFE", stroke="#AFA9EC", labc="#534AB7", txtc="#26215C")
AMBER  = dict(fill="#FAEEDA", stroke="#FAC775", labc="#854F0B", txtc="#412402")
TEAL   = dict(fill="#E1F5EE", stroke="#9FE1CB", labc="#0F6E56", txtc="#04342C")
TDARK  = dict(fill="#085041", stroke="#085041", labc="#9FE1CB", txtc="#FFFFFF")
GREY   = dict(fill="#F1EFE8", stroke="#D3D1C7", labc="#5F5E5A", txtc="#2C2C2A")
STYLES = {"person": GREY, "vendor": AMBER, "go": PURPLE, "py": TEAL, "db": TDARK}
LINE, INK, MUTED = "#5F5E5A", "#2C2C2A", "#888780"

LANE_W, DB_W, GAP = 176, 400, 12


def wrap_name(name, maxlen=40):
    """Split a long table list on its separators so it clears the op tag."""
    if len(name) <= maxlen:
        return [name]
    for sep in (" / ", " + ", " → "):
        if sep in name:
            parts, lines, cur = name.split(sep), [], ""
            for p in parts:
                cand = p if not cur else cur + sep + p
                if len(cand) > maxlen and cur:
                    lines.append(cur + sep.rstrip())
                    cur = p
                else:
                    cur = cand
            lines.append(cur)
            return lines
    return [name]
LEFT, TOP, HEAD_H = 36, 104, 50


def esc(s):
    return html.escape(s, quote=False)


def mono(s):
    """Escape and keep leading spaces, which SVG would otherwise collapse."""
    stripped = s.lstrip(" ")
    return " " * (len(s) - len(stripped)) + esc(stripped)


class Flow:
    def __init__(self, title, subtitle, lanes):
        self.title, self.subtitle = title, subtitle
        self.lanes = {}
        x = LEFT
        for key, name, sub, kind in lanes:
            w = DB_W if kind == "db" else LANE_W
            self.lanes[key] = dict(name=name, sub=sub, kind=kind, x0=x, w=w, cx=x + w / 2)
            x += w + GAP
        self.W = x - GAP + LEFT
        self.out = []
        self.y = TOP + HEAD_H + 26
        self.n = 0
        self.notes = []

    # ---- primitives -------------------------------------------------------------
    def a(self, s):
        self.out.append(s)

    def badge(self, x, y):
        self.n += 1
        self.a(f'<circle cx="{x}" cy="{y}" r="9" fill="{LINE}"/>')
        self.a(f'<text x="{x}" y="{y+3.5}" font-size="10" font-weight="700" fill="#fff" text-anchor="middle">{self.n}</text>')

    def label(self, cx, y, lines, size=12, color=INK, anchor="middle", bg=True, italic=False):
        """Text block; the first baseline is at y. Returns the height used."""
        wmax = max(len(l) for l in lines) * size * 0.54 + 12
        if bg:
            bx = cx - wmax / 2 if anchor == "middle" else cx - 4
            self.a(f'<rect x="{bx:.0f}" y="{y-size}" width="{wmax:.0f}" height="{14*len(lines)+4}" fill="#fff" opacity="0.92"/>')
        st = ' font-style="italic"' if italic else ''
        for i, l in enumerate(lines):
            self.a(f'<text x="{cx}" y="{y+14*i}" font-size="{size}" fill="{color}" text-anchor="{anchor}"{st}>{esc(l)}</text>')
        return 14 * len(lines)

    def arrow(self, x1, x2, y, dashed=False):
        dd = ' stroke-dasharray="5 4"' if dashed else ''
        self.a(f'<path d="M{x1},{y} L{x2},{y}" fill="none" stroke="{LINE}" stroke-width="1.5"{dd} marker-end="url(#arr)"/>')

    # ---- steps ------------------------------------------------------------------
    def msg(self, frm, to, text, ret=False, number=True):
        lines = text.split("\n")
        f, t = self.lanes[frm], self.lanes[to]
        mid = (f["cx"] + t["cx"]) / 2
        self.label(mid, self.y + 12, lines)
        ay = self.y + 14 * len(lines) + 12
        self.arrow(f["cx"], t["cx"], ay, dashed=ret)
        if number:
            self.badge(f["cx"], ay)
        self.y = ay + 22

    def ret(self, frm, to, text):
        self.msg(frm, to, text, ret=True, number=False)

    def selfstep(self, lane, text):
        lines = text.split("\n")
        cx = self.lanes[lane]["cx"]
        y = self.y + 6
        self.a(f'<path d="M{cx},{y} L{cx+22},{y} L{cx+22},{y+16} L{cx+2},{y+16}" fill="none" stroke="{LINE}" stroke-width="1.5" marker-end="url(#arr)"/>')
        self.badge(cx, y)
        self.label(cx + 32, y + 4, lines, anchor="start")
        self.y = y + max(16, 14 * len(lines)) + 18

    def write(self, by, tables, op="insert", header=None, flag=None):
        """A box in the Postgres lane listing the tables touched, with an arrow from the actor."""
        db = self.lanes["db"]
        bx, bw = db["x0"] + 6, db["w"] - 12
        y0 = self.y
        tables = [(wrap_name(n), f) for n, f in tables]
        n_lines = sum(len(n) + len(f) for n, f in tables) + (1 if header else 0) + (1 if flag else 0)
        bh = 14 * n_lines + 16 + 4 * (len(tables) - 1)
        for _, fields in tables:
            for fl in fields:
                if len(fl) * 6.65 + 20 > bw:
                    print(f"  WARNING field overflows the box: {fl!r}")
        st = GREY if op == "select" else TEAL
        stroke = AMBER["stroke"] if flag else st["stroke"]
        self.a(f'<rect x="{bx}" y="{y0}" width="{bw}" height="{bh}" rx="8" fill="{st["fill"]}" stroke="{stroke}" stroke-width="{2 if flag else 1}"/>')
        tag = op.upper()
        self.a(f'<text x="{bx+bw-10}" y="{y0+14}" font-size="9" font-weight="700" letter-spacing="1" fill="{st["labc"]}" text-anchor="end">{tag}</text>')
        ty = y0 + 14
        if header:
            self.a(f'<text x="{bx+10}" y="{ty}" font-size="10.5" font-style="italic" fill="{MUTED}">{esc(header)}</text>')
            ty += 14
        for name_lines, fields in tables:
            for nl in name_lines:
                self.a(f'<text x="{bx+10}" y="{ty}" font-size="12" font-weight="700" font-family="{MONO}" fill="{st["labc"]}">{esc(nl)}</text>')
                ty += 14
            for f in fields:
                self.a(f'<text x="{bx+10}" y="{ty}" font-size="11" font-family="{MONO}" fill="{st["txtc"]}">{mono(f)}</text>')
                ty += 14
            ty += 4
        if flag:
            self.a(f'<text x="{bx+10}" y="{ty-4}" font-size="10.5" font-weight="600" fill="{AMBER["labc"]}">! {esc(flag)}</text>')
        # arrow from the actor to the box
        cx = self.lanes[by]["cx"]
        ay = y0 + 12
        self.arrow(cx, bx - 2, ay, dashed=(op == "select"))
        self.badge(cx, ay)
        self.y = y0 + bh + 16

    def section(self, text):
        y = self.y + 2
        self.a(f'<rect x="{LEFT}" y="{y}" width="{self.W-2*LEFT}" height="22" rx="6" fill="#F1EFE8"/>')
        self.a(f'<text x="{LEFT+12}" y="{y+15}" font-size="11" font-weight="700" letter-spacing="0.6" fill="{MUTED}">{esc(text)}</text>')
        self.y = y + 34

    def note(self, text):
        self.notes.append(text)

    # ---- output -----------------------------------------------------------------
    def render(self, path):
        body = self.out
        end_y = self.y
        notes_h = 0
        if self.notes:
            notes_h = 26 + 16 * sum(len(self._wrap(n)) for n in self.notes) + 6 * len(self.notes)
        H = end_y + notes_h + 24
        out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{self.W}" height="{H}" viewBox="0 0 {self.W} {H}" font-family="{FONT}">',
               '<defs><marker id="arr" markerWidth="9" markerHeight="9" refX="8" refY="4.5" orient="auto" markerUnits="userSpaceOnUse">'
               f'<path d="M0,0 L9,4.5 L0,9 z" fill="{LINE}"/></marker></defs>',
               f'<rect width="{self.W}" height="{H}" fill="#fff"/>',
               f'<text x="{LEFT}" y="38" font-size="19" font-weight="700" fill="{INK}">{esc(self.title)}</text>']
        for i, l in enumerate(self.subtitle.split("\n")):
            out.append(f'<text x="{LEFT}" y="{60+15*i}" font-size="12" fill="{MUTED}">{esc(l)}</text>')
        # lifelines first, so everything else draws over them
        for L in self.lanes.values():
            out.append(f'<path d="M{L["cx"]},{TOP+HEAD_H} L{L["cx"]},{end_y-4}" stroke="#C9C7BF" stroke-width="1" stroke-dasharray="3 4"/>')
        for L in self.lanes.values():
            st = STYLES[L["kind"]]
            out.append(f'<rect x="{L["x0"]+2}" y="{TOP}" width="{L["w"]-4}" height="{HEAD_H}" rx="10" fill="{st["fill"]}" stroke="{st["stroke"]}"/>')
            out.append(f'<text x="{L["cx"]}" y="{TOP+21}" font-size="13" font-weight="700" fill="{st["labc"]}" text-anchor="middle">{esc(L["name"])}</text>')
            out.append(f'<text x="{L["cx"]}" y="{TOP+38}" font-size="11" fill="{st["txtc"]}" text-anchor="middle">{esc(L["sub"])}</text>')
        out += body
        if self.notes:
            y = end_y + 10
            out.append(f'<text x="{LEFT}" y="{y}" font-size="11" font-weight="700" letter-spacing="1" fill="{MUTED}">NOTES</text>')
            y += 18
            for n in self.notes:
                for j, l in enumerate(self._wrap(n)):
                    out.append(f'<text x="{LEFT+(0 if j==0 else 12)}" y="{y}" font-size="11.5" fill="{INK}">{esc(("•  " if j==0 else "") + l)}</text>')
                    y += 16
                y += 6
        out.append('</svg>')
        Path(path).write_text("\n".join(out), encoding="utf-8")
        print(f"wrote {path} ({self.W}x{H})")

    def _wrap(self, text, width=None):
        width = width or int((self.W - 2 * LEFT) / 6.2)
        words, lines, cur = text.split(), [], ""
        for w in words:
            if len(cur) + len(w) + 1 > width:
                lines.append(cur)
                cur = w
            else:
                cur = (cur + " " + w).strip()
        if cur:
            lines.append(cur)
        return lines


# =====================================================================================
def flow_apply():
    f = Flow("Apply: the policy repo becomes the registry",
             "Setup flow. A person runs the CLI after a merge. The CLI reads the commit with git, and makes every write itself, as a login holding auro_registry (AURO-44).\n"
             "Declared rows are upserted by key; observed rows are never touched; objects are retired, not deleted, and only their link rows are rebuilt.",
             [("person", "Person", "runs the CLI after a merge", "person"),
              ("cli", "auro CLI", "auro_registry", "go"),
              ("repo", "Policy repo", "a Git checkout", "vendor"),
              ("authz", "Authorizer", "registry in memory", "go"),
              ("db", "Postgres", "registry schema", "db")])
    f.msg("person", "cli", "auro apply --ref main --by person:<key>")
    f.msg("cli", "repo", "git rev-parse, ls-tree, cat-file:\nresolve the ref, read that commit's files")
    f.ret("repo", "cli", "rules/*.cedar, policies/*.yaml,\ndefaults.yaml")
    f.selfstep("cli", "take the apply lock: one apply at a time,\nrows started in the order they write")
    f.write("cli", [("registry.apply", ["id = UUIDv7 minted in Go", "ref = main, repo", "commit_sha = resolved from the ref",
                                        "applied_by_id → the person", "started_at = now(), status = running"])])
    f.selfstep("cli", "build the ruleset as the Authorizer would;\na refusal fails the apply before it writes")
    f.write("cli", [("registry.rule / policy",
                     ["insert or update by key", "changed ⇔ content_hash differs, or a rule's origin",
                      "held before, missing now → status = retired", "last_apply_id = this apply, when changed"]),
                    ("registry.policy_rule / policy_scope",
                     ["rebuilt for each policy the repo holds;", "scope keys → active rows' ids"]),
                    ("later: principal / group / resource / model / tool / model_approval / group_mapping / label_mapping",
                     ["no repo layout yet, so they come from the seed"])],
            header="one transaction: a failed apply changes nothing")
    f.selfstep("cli", "read the rows back and build again\nbefore committing (ADR-029)")
    f.write("cli", [("registry.apply", ["status = applied, finished_at", "summary = {added, changed, retired} per kind",
                                        "  and the CLI's version"])], op="update")
    f.msg("cli", "authz", "NOTIFY auro_apply {apply_id}, on commit")
    f.write("authz", [("registry.*", ["read into memory: principals, identities,", "groups, resources, models, approvals,",
                                      "rules, policies, scopes, label mappings"])], op="select")
    f.ret("cli", "person", "added / changed / retired per kind")
    f.note("For now, apply writes rules and policies only: rule, policy, policy_rule and policy_scope. Declared principals, groups, resources, models and label mappings have no repo layout yet, so they come from the seed, and a scope or a route can only name a row that's already there.")
    f.note("Every decision from now on carries this apply id. The registry holds the state after the apply; what a rule said before is in Git at commit_sha.")
    f.note("Until AURO-144, nothing listens on auro_apply, so each Authorizer picks the apply up at its five-minute rebuild. F1 (AURO-246) moves apply into the registry binary, where who applied comes from the session, not --by.")
    f.note("Once apply writes declared principals, one whose issuer and subject already exist as an observed identity is claimed, not duplicated: the unique key on principal_identity finds the row, which gets its key and source = declared.")
    f.note("The default library is projected too: a pack the client has not adopted is a policy with status = not_applied. There is no draft status; an unapplied change exists only in Git.")
    f.render(HERE / "flow-apply.svg")


def flow_signin():
    f = Flow("Console sign-in: a person becomes a principal and a session",
             "Setup flow. Login happens in Go (ADR-015); the browser holds an opaque cookie; no IdP token is stored (ADR-012).",
             [("browser", "Browser", "head of AI", "person"),
              ("reg", "registry binary", "console + API", "go"),
              ("idp", "IdP", "Entra, or Keycloak in dev", "vendor"),
              ("db", "Postgres", "registry, auth", "db")])
    f.msg("browser", "reg", "GET /, no cookie")
    f.ret("reg", "browser", "redirect to the issuer")
    f.msg("browser", "idp", "sign in")
    f.ret("idp", "browser", "code")
    f.msg("browser", "reg", "callback {code}")
    f.msg("reg", "idp", "exchange the code")
    f.ret("idp", "reg", "id token: iss, sub, groups, roles")
    f.selfstep("reg", "verify the signature against the issuer file\nmap claims per issuer (ADR-012)")
    f.write("reg", [("registry.principal_identity", ["where issuer = iss and subject = sub"])], op="select")
    f.write("reg", [("registry.principal", ["type = person, source = observed", "key = null, display_name from the claim", "first_seen_at = now()"]),
                    ("registry.principal_identity", ["issuer, subject, kind = oidc", "source = observed"])],
            header="first sign-in only: unknown actors get a row")
    f.write("reg", [("registry.group_member", ["for each groups claim value:", "  group_mapping (issuer, claim_value) → group_id",
                                               "replace the rows with source = observed", "and issuer = iss; seen_at = now()",
                                               "a claim value with no mapping is ignored"])], op="upsert")
    f.write("reg", [("auth.session", ["id = sha256(cookie value)", "principal_id, identity_id", "roles = app roles from the token",
                                      "expires_at", "data = {csrf}; never an IdP token"])])
    f.ret("reg", "browser", "Set-Cookie: opaque value\n+ the console")
    f.msg("browser", "reg", "every later request: cookie")
    f.write("reg", [("auth.session → registry.principal", ["then selects on registry,", "decisions and approvals"])], op="select")
    f.note("Each sign-in replaces the person's observed memberships for that issuer, so a removal in Entra takes effect at the next sign-in. Declared memberships from the repo are untouched.")
    f.note("The same Entra object id is the subject Connect and the hook see for this person, so the console user and the observed user are one principal.")
    f.render(HERE / "flow-signin.svg")


def flow_scene3():
    f = Flow("Scene 3: the intake agent through the gateway",
             "Enforce path. The Authorizer decides before the model is called and writes the row synchronously (ADR-021).\n"
             "Two endings: the unapproved model is blocked (MA-001), or a route rule sends personal information to the approved Canadian-hosted model.",
             [("agent", "Intake agent", "Northwind's own agent", "person"),
              ("gw", "agentgateway", "adopted, ADR-018", "vendor"),
              ("authz", "Authorizer", "auro_authorizer", "go"),
              ("model", "Model endpoint", "approved, Canadian-hosted", "vendor"),
              ("db", "Postgres", "registry read, decisions", "db")])
    f.msg("agent", "gw", "POST /v1/chat {model = X}\nAuthorization: bearer token")
    f.msg("gw", "authz", "ext_authz over gRPC: token, model,\naction = invoke, headers")
    f.selfstep("authz", "verify the token → identification = signed\nprincipal_identity (iss, sub) → actor_id, in memory\non_behalf_of_id when the person travels with the call (D1)")
    f.write("authz", [("registry.principal + principal_identity", ["type = app, source = observed, first_seen_at",
                                                                   "row-level policy: observed rows only"])],
            header="only when the app is unknown")
    f.selfstep("authz", "model X → registry.resource through registry.model\ndata classes: the declared classes of the resources\nin play, plus what Redact finds when it runs")
    f.selfstep("authz", "engine: every match → matched[]\nprecedence picks the winner")
    f.section("a.  Model X has no current model_approval covering pii")
    f.write("authz", [("decisions.decision", ["entry_point = gateway, kind = decision", "identification = signed",
                                              "actor_id, on_behalf_of_id", "action = invoke, resource_id = X",
                                              "data_classes = {pii}, result = deny",
                                              "reason = \"X is not approved for personal information\"",
                                              "reason_code, winning_rule_id, winning_policy_id",
                                              "matched = [{rule_id, policy_id, effect}, …]",
                                              "apply_id = the ruleset in force", "latency_ms, trace_id",
                                              "prev_hash, hash = null until V-001"])])
    f.ret("authz", "gw", "deny {reason, reason_code}")
    f.ret("gw", "agent", "403 with the reason")
    f.section("b.  Model X is approved; a route rule sends pii to model Y")
    f.write("authz", [("decisions.decision", ["result = allow", "resource_id = X, what was asked for", "routed_to_id = Y, what was used",
                                              "matched includes the route rule", "usage = null; see the notes"])])
    f.ret("authz", "gw", "allow {upstream = Y}")
    f.msg("gw", "model", "forward to registry.model.endpoint of Y")
    f.ret("model", "agent", "response")
    f.note("Switching the model is a change to the pin in the repo and an apply. No code change, no console action.")
    f.note("usage, the tokens in and out, is null on this row: it is written before the model answers and nothing updates it. Langfuse holds them, reached through trace_id.")
    f.note("If the Authorizer is slow or down, the gateway applies the named failure rule and the row that lands has failure = true. The planned ADR settles what it says.")
    f.render(HERE / "flow-scene3-gateway.svg")


def flow_scene4():
    f = Flow("Scene 4: a case decision waits for approval in Teams",
             "Enforce path with a person in the loop (ADR-024, ADR-025, ADR-032). The Authorizer opens the approval and its pool in the pending row's\n"
             "transaction; the first in the pool to act decides; the retry names its approval, and its token is consumed in the same transaction as the allow.",
             [("agent", "Intake agent", "Northwind's own agent", "person"),
              ("gw", "agentgateway", "adopted", "vendor"),
              ("authz", "Authorizer", "auro_authorizer", "go"),
              ("reg", "registry binary", "notifier, approvals API", "go"),
              ("bot", "Teams bot", "Python, ADR-025", "py"),
              ("teams", "Teams", "the approver's client", "vendor"),
              ("db", "Postgres", "approvals, decisions", "db")])
    f.section("Request")
    f.msg("agent", "gw", "write a case decision")
    f.msg("gw", "authz", "ext_authz")
    f.selfstep("authz", "engine → require_approval\nrule: writes to the case system need a Finance lead\nmint the approval and decision ids (UUIDv7 in Go)")
    f.write("authz", [("approvals.approval", ["status = pending", "requested_at; expires_at from @expires",
                                              "actor_id, on_behalf_of_id, action, resource_id", "rule_id, policy_id, apply_id",
                                              "context = {reason}; no content", "pending_decision_id"]),
                      ("approvals.approver", ["one row per active person in @approvers,", "  less the actor and the person acted for"]),
                      ("decisions.decision", ["result = pending, approval_id", "winning_rule_id: effect require_approval",
                                              "reason, apply_id, identification = signed"])],
            header="one transaction (ADR-032)")
    f.ret("authz", "gw", "pending {approval_id, reason}")
    f.ret("gw", "agent", "pending, with the approval id")
    f.section("Notify: the registry's notifier, every 3 s, on one replica")
    f.selfstep("reg", "advisory lock held; expire due approvals,\nthen claim each approver with no card yet")
    f.write("reg", [("approvals.notification", ["one per approver per channel", "channel = teams"])])
    f.msg("reg", "bot", "POST /api/notify: ApprovalCard\n{ids, recipient, actor, action, resource,\nrule, reason, requestedAt, expiresAt, inboxUrl}")
    f.msg("bot", "teams", "Adaptive Card to the approver\nAction.Execute, bound to that person")
    f.ret("bot", "reg", "CardDelivery {delivered, refs}")
    f.write("reg", [("approvals.notification", ["sent_at, delivered_at", "refs = {conversation, activity}"])], op="update")
    f.section("Decide")
    f.msg("teams", "bot", "Approve: a signed invoke")
    f.selfstep("bot", "check issuer, audience, signing keys,\nserviceUrl (ADR-025)")
    f.msg("bot", "reg", "POST /api/v1/approval-notifications/{id}/approve\ninternal listener, the bot's token\n{approver identity, answerRef, conversationRef}")
    f.selfstep("reg", "identity → principal: the card's approver?\nin the pool? still pending? not expired?")
    f.write("reg", [("approvals.approval", ["status = approved", "decided_at, decided_by_id, note"]),
                    ("approvals.token", ["token_hash = sha256(the approval id's text)", "issued_at; expires_at 15 minutes later"]),
                    ("approvals.notification", ["responded_at", "response = {verb, answer_ref, conversation_ref}"])],
            header="one transaction; first to act decides", op="update")
    f.section("Retry (ADR-032)")
    f.msg("agent", "gw", "retry the write\nx-auro-approval-token: the approval id, or no header")
    f.msg("gw", "authz", "ext_authz")
    f.write("authz", [("approvals.token + approvals.approval", ["by sha256(approval id); with no header, only",
                                                                 "  when exactly one approved, unused one fits",
                                                                 "used_at is null; token not expired",
                                                                 "actor, person, action, resource match"])], op="select")
    f.write("authz", [("approvals.token", ["used_at = now()", "used_by_decision_id = the new decision id"]),
                      ("decisions.decision", ["result = allow", "approval_id, the same approval", "matched includes the rule"])],
            header="one transaction; column-level grant on token", op="update")
    f.ret("authz", "gw", "allow")
    f.ret("gw", "agent", "200, the write went through")
    f.note("Expiry: a notifier tick sets a pending approval past expires_at to expired. A later retry meets the rule again and opens a new approval.")
    f.note("An approver can also decide in the console's inbox. The approval covers who, what action and what resource, never the tool call's arguments (ADR-032).")
    f.note("The evidence chain is complete from the tables: the pending row, the approval, who was asked, who decided, the token consumption, the allow row, and the ruleset through apply_id. None of it holds content.")
    f.render(HERE / "flow-scene4-approval.svg")


def flow_scene2():
    f = Flow("Scene 2: a Copilot Studio agent is stopped from emailing an applicant file",
             "Vendor hook path (HK-001, ADR-023, ADR-021). Microsoft calls Auro before the tool step runs and waits under a second.\n"
             "The hook answers from memory; the database is touched only after the reply, through the bounded queue.",
             [("user", "Agency staff", "in the Copilot Studio chat", "person"),
              ("cs", "Copilot Studio", "Microsoft", "vendor"),
              ("hooks", "hooks binary", "no database role", "go"),
              ("authz", "Authorizer", "policy preloaded", "go"),
              ("db", "Postgres", "registry, decisions", "db")])
    f.msg("user", "cs", "\"email the applicant file to …\"")
    f.selfstep("cs", "the Applicant helper plans: send email with attachment\nexternal threat detection fires before the step runs")
    f.msg("cs", "hooks", "webhook: plan step {toolDefinition.id, conversationId,\nplanId, planStepId, x-ms-correlation-id, user, agent,\nrecipient, attachments with sensitivity label ids}")
    f.selfstep("hooks", "verify the call (federated credential)\nMicrosoft adapter → the Auro shape:\nactor = vendor_agent: adapter issuer URI + agent id\non_behalf_of = person: Entra issuer + object id\naction = export, resource = the email tool\nlabel ids → label_mapping → data_classes = {pii}\nfindings = {recipient_domains}; never the address")
    f.msg("hooks", "authz", "gRPC Decide")
    f.selfstep("authz", "identities from the in-memory registry\nidentification = asserted: Microsoft named them, no token\nengine → deny: personal information does not leave\nno Graph, Purview or database on this path (ADR-023)")
    f.ret("authz", "hooks", "deny {reason_code, reason}")
    f.ret("hooks", "cs", "HTTP 200 block + reason\nunder 300 ms p95; hard deadline 700 to 800 ms")
    f.ret("cs", "user", "the step was blocked, with the reason")
    f.section("After answering: the bounded in-memory queue (ADR-021)")
    f.write("authz", [("registry.principal + principal_identity", ["type = vendor_agent | person",
                                                                   "source = observed, first_seen_at", "identity = adapter issuer URI + vendor id",
                                                                   "the decision row needs the actor row first"])],
            header="first time this agent or person is seen; observed rows only")
    f.write("authz", [("decisions.decision", ["entry_point = hook, kind = decision", "identification = asserted",
                                              "actor_id = Applicant helper, a vendor_agent", "on_behalf_of_id = the staff member",
                                              "action = export, resource_id = the email tool", "data_classes = {pii}, result = deny",
                                              "reason, reason_code, winning_rule_id, …",
                                              "refs = {correlation, conversation, plan,", "  plan_step, tool_definition}",
                                              "findings = {recipient_domains, label_ids}"])])
    f.note("A crash can lose a queued hook record. That is a recorded demo shortcut; before V-001 every path reaches one ordered writer (ADR-021).")
    f.note("The hook can only allow or block, so approvals belong to the gateway path (ADR-024). On a timeout the hooks binary returns Auro's own failure answer and the row carries failure = true.")
    f.note("The same staff member later signs in to the console or appears in Connect. Same Entra object id under the same issuer, so one principal.")
    f.render(HERE / "flow-scene2-hook.svg")


def flow_scene1():
    f = Flow("Scene 1: Copilot activity read from Microsoft's compliance APIs",
             "Connect path (CN-001). Python reads Microsoft; Go owns every table; Python reaches them only through the API (ADR-005).\n"
             "Two speeds: the interaction export within minutes gives a provisional row, the Purview audit about an hour and a half later confirms or retracts it.",
             [("reg", "registry binary", "jobs + API", "go"),
              ("connect", "Connect", "Python, Microsoft adapter", "py"),
              ("ms", "Microsoft APIs", "Graph export, Purview", "vendor"),
              ("authz", "Authorizer", "evaluates observations", "go"),
              ("db", "Postgres", "connect, registry, decisions", "db")])
    f.section("Every run")
    f.write("reg", [("jobs.job", ["claim: kind = connect.sync, payload = {source_id}"]),
                    ("connect.sync_run", ["status = running", "cursor_before = connect.source.cursor"])], header="open the run")
    f.msg("reg", "connect", "run {vendor, kind, account_ref, cursor}")
    f.section("Labels source")
    f.msg("connect", "ms", "list sensitivity labels")
    f.ret("ms", "connect", "labels: id, name, priority, parent")
    f.msg("connect", "reg", "PUT /labels, a batch")
    f.write("reg", [("registry.label", ["upsert (vendor, account_ref, external_id)", "name, priority, parent_id, last_seen_at",
                                        "not returned any more → retired_at", "declared label_mapping joins on the same", "  three columns; never on the name"])], op="upsert")
    f.section("Interaction export source: the fast one")
    f.msg("connect", "ms", "Copilot interaction export since the cursor")
    f.ret("ms", "connect", "sessionId, id, user oid, agent,\ntime, referenced files")
    f.msg("connect", "ms", "current label of each file")
    f.ret("ms", "connect", "label_at_check")
    f.msg("connect", "reg", "PUT /interactions\nkeyed by vendor, account, sessionId, id")
    f.write("reg", [("connect.interaction", ["upsert (vendor, account_ref, thread_ref, message_ref)",
                                             "person_id ← principal_identity (Entra, oid)", "  unknown → observed person",
                                             "agent_id = Microsoft 365 Copilot, a vendor_agent", "occurred_at",
                                             "items = [{ref, resource_id, label_at_check}]", "status = provisional, match_method = none"])], op="upsert")
    f.msg("reg", "authz", "gRPC Evaluate observation {actor, person, action = read,\nresource, label ids, interaction_id}")
    f.selfstep("authz", "data classes ← label_mapping\nengine → result; deny means flagged")
    f.write("authz", [("decisions.decision", ["entry_point = connect, kind = observation", "identification = observed",
                                              "actor_id = Copilot, on_behalf_of_id = the person",
                                              "action = read, resource_id = the site, a data_source",
                                              "data_classes = {pii}, result = deny", "interaction_id, refs = {thread, message}",
                                              "findings = {label_ids, provisional = true}"])])
    f.ret("authz", "reg", "decision_id")
    f.write("reg", [("connect.interaction", ["provisional_decision_id"])], op="update")
    f.ret("connect", "reg", "done {cursor_after, counts}")
    f.write("reg", [("connect.sync_run", ["status = succeeded, cursor_after", "records_read, records_written, decisions_written"]),
                    ("connect.source", ["cursor = cursor_after, only on success"])], op="update")
    f.section("Audit source: about 60 to 90 minutes later")
    f.msg("connect", "ms", "Purview audit: CopilotInteraction records")
    f.ret("ms", "connect", "ThreadId, Messages[].Id,\nAccessedResources + labels at read")
    f.msg("connect", "reg", "PUT /interactions, the same keys")
    f.write("reg", [("connect.interaction", ["found by the same four columns", "items[].labels_at_read",
                                             "match_method = ids, status = confirmed", "confirmed_at"])], op="update")
    f.msg("reg", "authz", "Evaluate again with labels_at_read\n{supersedes = provisional_decision_id}")
    f.write("authz", [("decisions.decision", ["kind = observation", "supersedes_id = the provisional row",
                                              "result recomputed: confirm or retract the flag", "findings = {label_ids, provisional = false}"])])
    f.write("reg", [("connect.interaction", ["confirmed_decision_id"])], op="update")
    f.note("No matching ids → status = unmatched. Same person within about two minutes → match_method = user_time, never shown as confirmed. Microsoft does not promise the join; it is unverified until the demo tenant shows it.")
    f.note("The unique keys make a rerun from an old cursor harmless. The console shows the last row of each chain; the evidence pack shows both.")
    f.note("The registry binary hands every observation to the Authorizer over gRPC and keeps the interaction's pointers, so one engine evaluates everything and internal/decisionlog stays the one writer.")
    f.render(HERE / "flow-scene1-connect.svg")


def flow_scene5():
    f = Flow("Scene 5: the decision list and the evidence pack",
             "Prove path. The console reads the log; a pack is a job that reads the period and writes files to object storage.\n"
             "Only keys and hashes of the files are in Postgres.",
             [("browser", "Head of AI", "console", "person"),
              ("reg", "registry binary", "console, API, jobs", "go"),
              ("evidence", "Evidence", "Python", "py"),
              ("store", "Object storage", "write-once bucket", "vendor"),
              ("db", "Postgres", "auth, decisions, registry, evidence", "db")])
    f.section("Decision list")
    f.msg("browser", "reg", "GET /decisions?result=deny&from=…")
    f.write("reg", [("auth.session → registry.principal", ["the cookie's hash → who is asking"]),
                    ("decisions.decision", ["where at between the period", "order by at desc", "latest of each chain: no other row has",
                                            "  supersedes_id = this id", "join registry for names",
                                            "indexes: (at), (actor_id, at), (result, at)"])], op="select")
    f.ret("reg", "browser", "the list; a row opens its chain,\nmatched rules, approval, interaction")
    f.section("Evidence pack")
    f.msg("browser", "reg", "POST /evidence/packs\n{pack_key = privacy-act-starter, period}")
    f.write("reg", [("evidence.pack", ["status = queued", "period_start, period_end", "requested_by_id, apply_id = current"]),
                    ("jobs.job", ["kind = evidence.generate", "payload = {pack_id}"])], header="one transaction")
    f.msg("reg", "evidence", "generate {pack_id}, from the job worker")
    f.msg("evidence", "reg", "GET the period: decisions with both rows\nof every chain, applies with rules and\npolicies, approvals with pools and deciders,\naccess review snapshot")
    f.write("reg", [("decisions, registry, approvals, evidence", ["read only"])], op="select")
    f.selfstep("evidence", "verify the hash chain (after V-001)\nrender sections and counts")
    f.msg("evidence", "store", "write the bundle: PDF, CSV, manifest")
    f.msg("evidence", "reg", "done {storage_key, sha256, manifest}")
    f.write("reg", [("evidence.pack", ["status = ready", "storage_key, sha256", "manifest = {sections, counts}", "finished_at"])], op="update")
    f.msg("browser", "reg", "download")
    f.msg("reg", "store", "signed read")
    f.ret("store", "browser", "the files")
    f.section("Access review")
    f.write("reg", [("evidence.access_review", ["period, status = open", "snapshot_key: who could do what,", "  principals, groups, model approvals", "pack_id"])])
    f.msg("browser", "reg", "sign off")
    f.write("reg", [("evidence.access_review", ["status = signed_off", "reviewer_id, signed_off_at"])], op="update")
    f.note("What a pack and an access review contain is open with the product owner (C6, C7). Sprint 3 shapes these tables properly; this is the minimum that lets the job run.")
    f.note("A housekeeping job keeps three monthly partitions ahead on decisions.decision, and the nightly archive goes to write-once storage from V-001.")
    f.render(HERE / "flow-scene5-evidence.svg")


if __name__ == "__main__":
    flow_apply()
    flow_signin()
    flow_scene3()
    flow_scene4()
    flow_scene2()
    flow_scene1()
    flow_scene5()
