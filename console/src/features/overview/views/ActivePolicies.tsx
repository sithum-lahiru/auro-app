import { Chip } from "../../../shared/components/ui";
import { policyOriginLabels } from "../../../shared/constants/policy-origin-labels";
import type { PolicySummary } from "../services/overview-types";

export type ActivePoliciesProps = {
  policies: PolicySummary[];
  /** More are active than the list shows. */
  hasMore?: boolean;
};

/** A policy's line under its name, such as "Auro default · v14 · 12 rules". */
function policyDetail(policy: PolicySummary) {
  return [
    policyOriginLabels[policy.origin],
    policy.version ? `v${policy.version}` : undefined,
    policy.ruleCount === 1 ? "1 rule" : `${policy.ruleCount} rules`,
  ]
    .filter(Boolean)
    .join(" · ");
}

/** The active policies, one row each, as the mockup's list. */
export function ActivePolicies({ policies, hasMore }: ActivePoliciesProps) {
  return (
    <>
      <ul className="flex flex-col">
        {policies.map((policy) => (
          <li
            key={policy.id}
            className="flex items-center gap-2.5 border-b border-hairline py-2.25 last:border-b-0"
          >
            <div className="flex min-w-0 flex-1 flex-col">
              <span className="text-ink">{policy.name ?? policy.key}</span>
              <span className="text-sm text-ink-muted">{policyDetail(policy)}</span>
            </div>
            <Chip tone="success">Active</Chip>
          </li>
        ))}
      </ul>
      {hasMore ? (
        <p className="pt-2 text-sm text-ink-muted">More policies are active than are shown here.</p>
      ) : null}
    </>
  );
}
