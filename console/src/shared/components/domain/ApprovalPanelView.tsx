import { useId } from "react";
import { askedActionLabels, identificationLabels } from "../../constants/approval-labels";
import type { ApprovalSummary, Identification } from "../../services/approval-types";
import { formatExpiresIn, refName } from "../../utils/format";
import { type DescriptionItem, DescriptionList, Heading, Icon, Text, Time } from "../ui";
import { ApprovalStatusChip } from "./ApprovalStatusChip";

export type ApprovalPanelViewProps = {
  approval: ApprovalSummary;
  /** How the pending decision identified the actor, when the session may read it. */
  identification?: Identification;
  /** The clock reading the expiry counts down from. The clock now, without it. */
  now?: number;
};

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
  // Who decides, as the mockup's Approver row, though a group where it names a
  // person (AURO-238, decision 5). An approval from before the group was kept has none.
  if (approval.approverGroup) {
    const { displayName, key } = approval.approverGroup;
    list.push({ label: "Approver", value: displayName ?? key });
  }
  // A closed approval says how it closed. An expired one has no one who decided.
  if (approval.status === "expired") {
    list.push({ label: "Expired", value: <Time at={approval.expiresAt} /> });
  } else if (approval.status !== "pending" && approval.decidedAt) {
    const by = approval.decidedBy ? ` by ${refName(approval.decidedBy)}` : "";
    list.push({
      label: "Decided",
      value: (
        <>
          <Time at={approval.decidedAt} />
          {by}
        </>
      ),
    });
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
  // Still pending past its expiry, until the registry's next poll says otherwise
  // (decision 3). The chip follows the registry, and the box follows the clock.
  const pastExpiry = Date.parse(approval.expiresAt) <= (now ?? Date.now());
  return (
    <div className="flex flex-col gap-4">
      <div>
        <ApprovalStatusChip status={approval.status} />
      </div>
      {approval.status === "pending" ? (
        <div className="flex gap-2.5 rounded-panel bg-warn-soft px-3.5 py-3 text-sm">
          <span className="text-warn-text">
            <Icon name="clock" className="mt-0.5" />
          </span>
          {pastExpiry ? (
            <p className="flex flex-col gap-0.5">
              <span className="font-semibold text-ink">Expired</span>
              <Text variant="muted">
                <Time at={approval.expiresAt} />. Nobody can decide it now. The next try opens a new
                approval.
              </Text>
            </p>
          ) : (
            <p className="flex flex-col gap-0.5">
              <span className="font-semibold text-ink">
                {formatExpiresIn(approval.expiresAt, now)}
              </span>
              <Text variant="muted">
                <Time at={approval.expiresAt} />. If nobody decides by then, it expires, and the
                next try opens a new approval.
              </Text>
            </p>
          )}
        </div>
      ) : null}
      <DescriptionList items={items(approval)} />
      {identification || rule ? (
        <div className="flex flex-col gap-2">
          <Heading level={3} size="sm" id={chainId}>
            Decision chain
          </Heading>
          <ul aria-labelledby={chainId} className="flex flex-col gap-2 text-sm text-ink">
            {identification ? (
              <li className="flex gap-2">
                {/* Only a signed identity was verified, so only it gets the mockup's tick. */}
                {identification === "signed" ? (
                  <span className="text-positive-text" data-mark="verified">
                    <Icon name="check" className="mt-0.5" />
                  </span>
                ) : (
                  <span className="text-ink-muted" data-mark="unverified">
                    <Icon name="dot" className="mt-0.5" />
                  </span>
                )}
                <span>{identificationLabels[identification]}</span>
              </li>
            ) : null}
            {rule ? (
              <li className="flex gap-2">
                <span className="text-ink-muted">
                  <Icon name="clock" className="mt-0.5" />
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
