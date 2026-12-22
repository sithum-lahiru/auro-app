import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import type { ComponentType, ReactNode } from "react";
import { LibraryIcon, PlusIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { Heading } from "../../../shared/components/ui";
import type { PolicyRule, PolicySummary } from "../services/policy-types";

type CardFrameProps = {
  icon: ComponentType<{ className?: string }>;
  title: string;
  description?: string;
  problem?: string;
  /** What's under the white part: a fact on the left, and the actions on the right. */
  footer: ReactNode;
};

/** A white card on a grey one, whose lower edge holds the actions. */
function CardFrame({ icon, title, description, problem, footer }: CardFrameProps) {
  return (
    <li className="flex flex-col rounded-frame border border-line bg-surface-2 p-1">
      <div className="flex flex-1 items-start gap-3 rounded-panel border border-line bg-surface p-4">
        <span className="flex size-10 flex-none items-center justify-center rounded-md bg-accent-soft text-accent-text">
          <Icon icon={icon} size="md" color="inherit" />
        </span>
        <div className="min-w-0 flex-1">
          <Heading level={2} size="lg">
            {title}
          </Heading>
          {/* At least two lines tall, so a card rarely moves when its rule loads. */}
          <p className="mt-1 line-clamp-3 min-h-10 text-md text-ink-muted">{description}</p>
          {problem ? (
            <p role="alert" className="mt-2 text-sm text-danger-text">
              {problem}
            </p>
          ) : null}
        </div>
      </div>
      <div className="flex items-center gap-2 px-1.5 py-2">{footer}</div>
    </li>
  );
}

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
          <Button
            label={isAdded ? `${name} is added` : `Add ${name}`}
            variant="primary"
            icon={isAdded ? undefined : <Icon icon={PlusIcon} size="xsm" />}
            isDisabled={isAdded || !onAdd}
            isLoading={isAdding}
            onClick={onAdd}
          >
            {isAdded ? "Added" : "Add"}
          </Button>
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
        <Button
          label="Build"
          variant="primary"
          className="ml-auto"
          isDisabled={isDisabled}
          icon={<Icon icon={PlusIcon} size="xsm" />}
        />
      }
    />
  );
}
