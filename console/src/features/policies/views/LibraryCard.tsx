import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { CardButton, CardFrame } from "../../../shared/components/astryx/CardFrame";
import {
  AllowedIcon,
  LibraryIcon,
  PlusIcon,
  PolicyIcon,
} from "../../../shared/components/astryx/icons";
import type { PolicyRule, PolicySummary } from "../services/policy-types";

export type LibraryCardProps = {
  policy: PolicySummary;
  /** The policy's rules, once they've loaded. */
  rules?: PolicyRule[];
  onOpen: (key: string) => void;
  /** Adds the policy. Without it, Add shows but can't be used. */
  onAdd?: () => void;
  isAdding?: boolean;
  /** Why the policy couldn't be added. */
  problem?: string;
};

/** One of Auro's ready-made policies: its first rule, how many it has, and whether it's added. */
export function LibraryCard(props: LibraryCardProps) {
  const { policy, rules, onOpen, onAdd, isAdding, problem } = props;
  const name = policy.name ?? policy.key;
  const isAdded = policy.status === "active";
  return (
    <CardFrame
      icon={LibraryIcon}
      title={name}
      description={rules?.[0]?.description}
      problem={problem}
      footer={
        <>
          <span className="mr-auto pl-2.5 text-md text-ink-muted">
            {`${policy.ruleCount} ${policy.ruleCount === 1 ? "rule" : "rules"}`}
          </span>
          <IconButton
            label={`Details of ${name}`}
            tooltip="Details"
            className="border border-line bg-surface"
            icon={<Icon icon="info" />}
            onClick={() => onOpen(policy.key)}
          />
          {/* One button for both, so focus stays on it when the policy is added. */}
          <CardButton
            label={isAdded ? `${name} is added` : `Add ${name}`}
            icon={<Icon icon={isAdded ? AllowedIcon : PlusIcon} size="xsm" />}
            isDisabled={isAdded || !onAdd}
            isLoading={isAdding}
            onClick={onAdd}
          >
            {isAdded ? "Added" : "Add"}
          </CardButton>
        </>
      }
    />
  );
}

/** The last card, for a policy the library doesn't have. */
export function BuildCard({ isDisabled }: { isDisabled: boolean }) {
  return (
    <CardFrame
      icon={PolicyIcon}
      title="Build your own"
      description="Choose who it applies to, then build each rule as a sentence."
      footer={
        // There's no form behind it yet, so a press does nothing.
        <CardButton
          label="Build"
          isDisabled={isDisabled}
          icon={<Icon icon={PlusIcon} size="xsm" />}
        />
      }
    />
  );
}
