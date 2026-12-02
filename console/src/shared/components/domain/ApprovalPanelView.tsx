import { type ReactNode, useId } from "react";
import { askedActionLabels, identificationLabels } from "../../constants/approval-labels";
import type { ApprovalSummary, Identification } from "../../services/approval-types";
import { formatExpiresIn, formatTime, refName } from "../../utils/format";
import { type DescriptionItem, DescriptionList } from "../ui";
import { ApprovalStatusChip } from "./ApprovalStatusChip";

export type ApprovalPanelViewProps = {
  approval: ApprovalSummary;
  /** How the pending decision identified the actor, when the session may read it. */
  identification?: Identification;
  /** The clock reading the expiry counts down from. The clock now, without it. */
  now?: number;
};

// The mockup's icons, drawn in the text's colour. Decoration only, so screen readers skip them.
function Icon({ children }: { children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width="15"
      height="15"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="mt-0.5 shrink-0"
    >
      {children}
    </svg>
  );
}

const clock = (
  <>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 7v5l3 2" />
  </>
);
const check = <path d="M5 12.5l4.5 4.5L19 7.5" />;
const dot = <circle cx="12" cy="12" r="3" />;

function items(approval: ApprovalSummary): DescriptionItem[] {
  const list: DescriptionItem[] = [];
  if (approval.onBehalfOf) {
    list.push({ label: "Acting for", value: refName(approval.onBehalfOf) });
  }
  // A call names what it called in Action, as the prototype's "case.write ·
  // update_decision" does, so a tool never reads as the Resource (decision 5).
  if (approval.action === "call" && approval.resource) {
    list.push({
      label: "Action",
      value: `${askedActionLabels.call} · ${refName(approval.resource)}`,
    });
  } else {
    list.push({ label: "Action", value: askedActionLabels[approval.action] });
    if (approval.resource) {
      list.push({ label: "Resource", value: refName(approval.resource) });
    }
  }
  // A closed approval says how it closed. An expired one has no one who decided.
  if (approval.status === "expired") {
    list.push({ label: "Expired", value: formatTime(approval.expiresAt) });
  } else if (approval.status !== "pending" && approval.decidedAt) {
    const by = approval.decidedBy ? ` by ${refName(approval.decidedBy)}` : "";
    list.push({ label: "Decided", value: `${formatTime(approval.decidedAt)}${by}` });
  }
  return list;
}

/**
 * One approval in the panel, laid out as the mockup's screen 02: its status,
 * when a pending one expires, what was asked, and the decision chain, which is
 * how the actor was identified, when that's known, and the rule that asked for
 * a person. The expiry's second line says what Auro does, not the mockup's
 * "the agent is told why": a retry after expiry opens a new approval.
 */
export function ApprovalPanelView({ approval, identification, now }: ApprovalPanelViewProps) {
  const chainId = useId();
  const { rule } = approval;
  return (
    <div className="flex flex-col gap-4">
      <div>
        <ApprovalStatusChip status={approval.status} />
      </div>
      {approval.status === "pending" ? (
        <div className="flex gap-2.5 rounded-panel bg-warn-soft px-3.5 py-3 text-sm">
          <span className="text-warn-text">
            <Icon>{clock}</Icon>
          </span>
          <p className="flex flex-col gap-0.5">
            <span className="font-semibold text-ink">
              {formatExpiresIn(approval.expiresAt, now)}
            </span>
            <span className="text-ink-muted">
              <time dateTime={approval.expiresAt}>{formatTime(approval.expiresAt)}</time>. If nobody
              decides by then, it expires, and the next try opens a new approval.
            </span>
          </p>
        </div>
      ) : null}
      <DescriptionList items={items(approval)} />
      {identification || rule ? (
        <div className="flex flex-col gap-2">
          <h3 id={chainId} className="text-sm font-semibold text-ink">
            Decision chain
          </h3>
          <ul aria-labelledby={chainId} className="flex flex-col gap-2 text-sm text-ink">
            {identification ? (
              <li className="flex gap-2">
                {/* Only a signed identity was verified, so only it gets the mockup's tick. */}
                {identification === "signed" ? (
                  <span className="text-accent-text" data-mark="verified">
                    <Icon>{check}</Icon>
                  </span>
                ) : (
                  <span className="text-ink-muted" data-mark="unverified">
                    <Icon>{dot}</Icon>
                  </span>
                )}
                <span>{identificationLabels[identification]}</span>
              </li>
            ) : null}
            {rule ? (
              <li className="flex gap-2">
                <span className="text-ink-muted">
                  <Icon>{clock}</Icon>
                </span>
                <span className="flex flex-col">
                  <span>
                    Rule <code className="font-mono">{rule.key}</code> requires a person
                  </span>
                  {rule.description ? (
                    <span className="text-xs text-ink-muted">{rule.description}</span>
                  ) : null}
                </span>
              </li>
            ) : null}
          </ul>
        </div>
      ) : null}
    </div>
  );
}
