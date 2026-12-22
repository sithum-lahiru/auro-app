import {
  Button,
  Chip,
  type DescriptionItem,
  DescriptionList,
  Heading,
  Text,
  Time,
} from "../../../shared/components/ui";
import { policyOriginLabels } from "../../../shared/constants/policy-origin-labels";
import { effectLabels, policyStatusLabels } from "../constants/labels";
import type { ApplyRef, PolicyDetail as Policy, PolicyRule } from "../services/policy-types";
import { versionLabel } from "../utils/version-label";

/**
 * The panel's heading: the name, or the key with none, and the status chip, so a
 * retired policy opened through a link doesn't read as in force (decision 8).
 */
export function PolicyHeading({ policy }: { policy: Policy }) {
  const { label, tone } = policyStatusLabels[policy.status];
  return (
    <span className="flex flex-wrap items-center gap-2">
      {policy.name ?? policy.key}
      <Chip tone={tone}>{label}</Chip>
    </span>
  );
}

/** The commit's first 7 characters, then its repo, ref and finish time when present. */
function AppliedFrom({ apply }: { apply?: ApplyRef }) {
  if (!apply) return <>Not applied from Git yet</>;
  // Keyed by what each part is, so a repo and ref that read the same don't clash.
  const rest = [
    { id: "repo", text: apply.repo },
    { id: "ref", text: apply.ref },
    { id: "finished", text: apply.finishedAt && <Time at={apply.finishedAt} /> },
  ].filter((part) => part.text);
  return (
    <span className="flex flex-col gap-1">
      <Text variant="mono">{apply.commitSha.slice(0, 7)}</Text>
      {rest.map((part) => (
        <Text key={part.id} variant="muted">
          {part.text}
        </Text>
      ))}
    </span>
  );
}

/** One rule: its position, its sentence or key, its effect, and how widely it's shared. */
function RuleRow({ rule }: { rule: PolicyRule }) {
  const effect = rule.effect ? effectLabels[rule.effect] : undefined;
  return (
    <li className="flex items-start gap-3 text-sm">
      <span className="w-6 shrink-0 font-mono text-ink-muted">{rule.position ?? ""}</span>
      <span className="min-w-0 flex-1 text-ink">{rule.description ?? rule.key}</span>
      <span className="flex shrink-0 gap-1">
        {effect ? <Chip tone={effect.tone}>{effect.label}</Chip> : null}
        {rule.activePolicyCount >= 2 ? <Chip>{`Shared · ${rule.activePolicyCount}`}</Chip> : null}
      </span>
    </li>
  );
}

export type PolicyDetailProps = { policy: Policy };

/** One policy in full, its rules in the policy's order, as the API sends them. */
export function PolicyDetail({ policy }: PolicyDetailProps) {
  const items: DescriptionItem[] = [
    { label: "Source", value: policyOriginLabels[policy.origin] },
    { label: "Version", value: versionLabel(policy.version, policy.baseVersion) },
    { label: "Applied from", value: <AppliedFrom apply={policy.lastApply} /> },
  ];
  return (
    <div className="flex flex-col gap-6">
      {policy.mapsTo.length > 0 ? (
        <Chip className="self-start">{`Maps to ${policy.mapsTo.join(", ")}`}</Chip>
      ) : null}
      <DescriptionList items={items} />
      <div className="flex flex-col gap-2">
        <Heading level={3} size="sm">
          Rules
        </Heading>
        {policy.rules.length > 0 ? (
          <ol aria-label="Rules" className="flex flex-col gap-2">
            {policy.rules.map((rule) => (
              <RuleRow key={rule.id} rule={rule} />
            ))}
          </ol>
        ) : (
          <Text as="p" variant="caption">
            No rules
          </Text>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" size="sm" isDisabled>
          Copy as custom
        </Button>
        <Button variant="secondary" size="sm" isDisabled>
          Compare
        </Button>
        <Button variant="secondary" size="sm" isDisabled>
          Open in Git
        </Button>
      </div>
    </div>
  );
}
