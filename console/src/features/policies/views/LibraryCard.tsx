import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Tooltip } from "@astryxdesign/core/Tooltip";
import type { ComponentType, ReactNode } from "react";
import {
  AllowedIcon,
  HiddenIcon,
  PersonIcon,
  RefusedIcon,
  RouteIcon,
} from "../../../shared/components/astryx/icons";
import { Chip, Heading, Text } from "../../../shared/components/ui";
import { cx } from "../../../shared/components/ui/class-names";
import { effectLabels } from "../constants/labels";
import { Effect, type PolicyRule, type PolicySummary } from "../services/policy-types";

const effectIcons: Record<Effect, { icon: ComponentType<{ className?: string }>; colour: string }> =
  {
    allow: { icon: AllowedIcon, colour: "text-positive-text" },
    deny: { icon: RefusedIcon, colour: "text-danger-text" },
    require_approval: { icon: PersonIcon, colour: "text-warn-text" },
    route: { icon: RouteIcon, colour: "text-ink" },
    redact: { icon: HiddenIcon, colour: "text-ink" },
  };

/** What a policy's rules do, one icon for each effect. Its name shows on hover. */
function EffectIcons({ rules }: { rules: PolicyRule[] }) {
  return Object.values(Effect)
    .filter((effect) => rules.some((rule) => rule.effect === effect))
    .map((effect) => (
      <Tooltip key={effect} content={effectLabels[effect].label}>
        <span
          role="img"
          aria-label={effectLabels[effect].label}
          className={cx(
            "flex size-8 items-center justify-center rounded-md bg-surface-2",
            effectIcons[effect].colour,
          )}
        >
          <Icon icon={effectIcons[effect].icon} size="sm" color="inherit" />
        </span>
      </Tooltip>
    ));
}

/** A card's frame. Its actions line up along the bottom, however long its text. */
function CardFrame({ children, actions }: { children: ReactNode; actions: ReactNode }) {
  return (
    <li className="flex flex-col gap-5 rounded-panel border border-line bg-surface p-5">
      <div className="flex flex-1 flex-col gap-2">{children}</div>
      <div className="flex flex-wrap justify-end gap-2">{actions}</div>
    </li>
  );
}

export type LibraryCardProps = {
  policy: PolicySummary;
  /** The policy's rules, once they've loaded. */
  rules?: PolicyRule[];
  onOpen: (key: string) => void;
};

/** One of Auro's ready-made policies: what its rules do, its first rule, and whether it's added. */
export function LibraryCard({ policy, rules = [], onOpen }: LibraryCardProps) {
  const name = policy.name ?? policy.key;
  const count = `${policy.ruleCount} ${policy.ruleCount === 1 ? "rule" : "rules"}`;
  const isAdded = policy.status === "active";
  return (
    <CardFrame
      actions={
        <>
          <Button label={`Details of ${name}`} onClick={() => onOpen(policy.key)}>
            Details
          </Button>
          {/* Policies are added through Git for now, so this can't be used yet. */}
          {isAdded ? null : (
            <Button label={`Add ${name}`} variant="primary" isDisabled>
              Add
            </Button>
          )}
        </>
      }
    >
      {/* As tall as the icons, so the card doesn't move when they load. */}
      <div className="mb-1 flex min-h-8 items-center gap-2">
        <EffectIcons rules={rules} />
        {isAdded ? (
          <Chip tone="success" className="ml-auto">
            Added
          </Chip>
        ) : null}
      </div>
      <Heading level={2} size="base">
        {name}
      </Heading>
      {/* Two lines tall, for the same reason. */}
      <p className="line-clamp-2 min-h-10 text-md text-ink-muted">{rules[0]?.description}</p>
      <Text as="p" variant="caption">
        {policy.mapsTo.length > 0 ? `${count}. Maps to ${policy.mapsTo.join(", ")}` : count}
      </Text>
    </CardFrame>
  );
}

/** The last card, for a policy the library doesn't have. */
export function BuildCard() {
  return (
    <CardFrame
      // The same action as New Policy, which can't be used yet either.
      actions={<Button label="Build" variant="primary" isDisabled />}
    >
      <Heading level={2} size="base">
        Build your own
      </Heading>
      <p className="text-md text-ink-muted">
        Choose who it applies to, then build each rule as a sentence.
      </p>
    </CardFrame>
  );
}
