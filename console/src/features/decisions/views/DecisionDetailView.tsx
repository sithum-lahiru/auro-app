import { Who } from "../../../shared/components/domain/Who";
import { type DescriptionItem, DescriptionList } from "../../../shared/components/ui";
import { actionLabels } from "../../../shared/constants/action-labels";
import { formatTime, refName } from "../../../shared/utils/format";
import { entryPointLabels } from "../constants/labels";
import type { ApprovalSummary, DecisionDetail, DecisionSummary } from "../services/decision-types";
import { ResultChip } from "./ResultChip";

export type DecisionDetailViewProps = { decision: DecisionDetail };

const approvalStatusLabels: Record<ApprovalSummary["status"], string> = {
  pending: "Waiting for an approver",
  approved: "Approved",
  denied: "Denied",
  expired: "Expired",
  cancelled: "Cancelled",
};

function items(decision: DecisionDetail): DescriptionItem[] {
  const list: DescriptionItem[] = [
    { label: "Result", value: <ResultChip kind={decision.kind} result={decision.result} /> },
    { label: "Reason", value: decision.reason },
    { label: "When", value: formatTime(decision.at) },
    { label: "Source", value: entryPointLabels[decision.entryPoint] },
    { label: "Who", value: <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} /> },
    {
      label: "Did what",
      value: decision.resource
        ? `${actionLabels[decision.action]} ${refName(decision.resource)}`
        : actionLabels[decision.action],
    },
  ];
  if (decision.rule) {
    list.push({
      label: "Rule",
      value: decision.rule.description
        ? `${decision.rule.key}: ${decision.rule.description}`
        : decision.rule.key,
    });
  }
  if (decision.policy) {
    const { key, name, version } = decision.policy;
    const policyName = name ?? key;
    list.push({
      label: "Policy",
      value: version ? `${policyName}, version ${version}` : policyName,
    });
  }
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
  if (decision.hash) {
    list.push({ label: "Record hash", value: decision.hash, mono: true });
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

/** One decision in full, with the earlier rows of its chain, oldest first. */
export function DecisionDetailView({ decision }: DecisionDetailViewProps) {
  return (
    <div className="flex flex-col gap-6">
      <DescriptionList items={items(decision)} />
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
