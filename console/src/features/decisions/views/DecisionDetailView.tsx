import { ResultChip } from "../../../shared/components/domain/ResultChip";
import { Who } from "../../../shared/components/domain/Who";
import { type DescriptionItem, DescriptionList } from "../../../shared/components/ui";
import { identificationLabels } from "../../../shared/constants/approval-labels";
import { didWhat } from "../../../shared/utils/did-what";
import { formatTime, refName } from "../../../shared/utils/format";
import { resultLabel } from "../../../shared/utils/result-label";
import { entryPointLabels } from "../constants/labels";
import type { ApprovalSummary, DecisionDetail, DecisionSummary } from "../services/decision-types";
import { shortHash } from "../utils/short-id";

export type DecisionDetailViewProps = { decision: DecisionDetail };

const approvalStatusLabels: Record<ApprovalSummary["status"], string> = {
  pending: "Waiting for an approver",
  approved: "Approved",
  denied: "Denied",
  expired: "Expired",
  cancelled: "Cancelled",
};

const lines = "flex flex-col gap-0.5";

/** Who asked, for whom, what they did, and the way in it came by. */
function Request({ decision }: DecisionDetailViewProps) {
  return (
    <div className={lines}>
      <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} />
      <span>{didWhat(decision)}</span>
      <span className="text-ink-muted">{entryPointLabels[decision.entryPoint]}</span>
    </div>
  );
}

/** The rule's key, its description in quotes, and the policy it came from. */
function RuleMatched({ decision: { rule, policy } }: DecisionDetailViewProps) {
  if (!rule) return "No rule matched";
  const policyName = policy ? (policy.name ?? policy.key) : undefined;
  return (
    <div className={lines}>
      <span className="font-mono text-xs break-all">{rule.key}</span>
      {rule.description ? <span>“{rule.description}”</span> : null}
      {policyName ? (
        <span className="text-ink-muted">
          {policy?.version ? `${policyName}, version ${policy.version}` : policyName}
        </span>
      ) : null}
    </div>
  );
}

/**
 * The result in words, then the reason, which keeps its own element so it can
 * be found by its text. A reason that already opens with the result, as
 * "Blocked by …" does, is shown alone, so the row doesn't say it twice.
 */
function Answer({ decision: { kind, result, reason } }: DecisionDetailViewProps) {
  const { label } = resultLabel(kind, result);
  const saysResult = reason.toLowerCase().startsWith(label.toLowerCase());
  return (
    <span>
      {saysResult ? null : <span>{label} · </span>}
      <span>{reason}</span>
    </span>
  );
}

/** When the record was written and, once the log is hash-chained, its hash. */
function Recorded({ decision: { at, hash, prevHash } }: DecisionDetailViewProps) {
  return (
    <div className={lines}>
      <span>{formatTime(at)}</span>
      {hash ? (
        <span className="font-mono text-xs text-ink-muted">
          hash {shortHash(hash)}
          {prevHash ? " · chained to the previous record" : null}
        </span>
      ) : null}
    </div>
  );
}

function items(decision: DecisionDetail): DescriptionItem[] {
  const list: DescriptionItem[] = [
    { label: "Request", value: <Request decision={decision} /> },
    { label: "Identity checked", value: identificationLabels[decision.identification] },
    { label: "Rule matched", value: <RuleMatched decision={decision} /> },
    { label: "Answer", value: <Answer decision={decision} /> },
    { label: "Recorded", value: <Recorded decision={decision} /> },
  ];
  const { approval } = decision;
  if (approval) {
    list.push({ label: "Approval", value: approvalStatusLabels[approval.status] });
    if (approval.status === "pending") {
      list.push({ label: "Expires", value: formatTime(approval.expiresAt) });
    } else if (approval.decidedAt) {
      const by = approval.decidedBy ? ` by ${refName(approval.decidedBy)}` : "";
      list.push({ label: "Decided", value: `${formatTime(approval.decidedAt)}${by}` });
    }
  }
  return list;
}

function HistoryRow({ row }: { row: DecisionSummary }) {
  return (
    <li className="flex items-center gap-3 text-sm">
      <span className="text-ink-muted">{formatTime(row.at)}</span>
      <ResultChip kind={row.kind} result={row.result} />
      <span>{row.reason}</span>
    </li>
  );
}

/**
 * One decision in full: its result, then the request, how the identity was
 * checked, the rule, the answer and the record, as the mockup's screen 03 has
 * them, and the earlier rows of its chain, oldest first.
 */
export function DecisionDetailView({ decision }: DecisionDetailViewProps) {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-start gap-4">
        <ResultChip kind={decision.kind} result={decision.result} />
        <DescriptionList items={items(decision)} />
      </div>
      {decision.history.length > 0 ? (
        <div className="flex flex-col gap-2">
          <h3 className="text-sm font-semibold text-ink">Earlier records</h3>
          <ol className="flex flex-col gap-2">
            {decision.history.map((row) => (
              <HistoryRow key={row.id} row={row} />
            ))}
          </ol>
        </div>
      ) : null}
    </div>
  );
}
