import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { CardButton, CardFrame } from "../../../shared/components/astryx/CardFrame";
import {
  AllowedIcon,
  LibraryIcon,
  PlusIcon,
  PolicyIcon,
} from "../../../shared/components/astryx/icons";
import { emptySettings } from "../../../shared/services/demo/policy-library";
import type { LibraryPolicy } from "../../../shared/services/demo/policy-types";
import { countOf } from "../../../shared/utils/plural";

export type ReadyCardProps = {
  policy: LibraryPolicy;
  isAdded: boolean;
  onOpen: () => void;
  /** Without it, the person can't add policies. */
  onAdd?: () => void;
};

/** One of Auro's ready-made policies. */
export function ReadyCard({ policy, isAdded, onOpen, onAdd }: ReadyCardProps) {
  return (
    <CardFrame
      icon={LibraryIcon}
      title={policy.name}
      description={policy.purpose}
      footer={
        <>
          <span className="mr-auto pl-2.5 text-md text-ink-muted">
            {countOf(policy.rules(emptySettings).length, "rule")}
          </span>
          <IconButton
            label={`Details of ${policy.name}`}
            tooltip="Details"
            className="border border-line bg-surface"
            icon={<Icon icon="info" />}
            onClick={onOpen}
          />
          {isAdded || onAdd ? (
            <CardButton
              label={isAdded ? `${policy.name} is added` : `Add ${policy.name}`}
              icon={<Icon icon={isAdded ? AllowedIcon : PlusIcon} size="xsm" />}
              isDisabled={isAdded}
              onClick={onAdd}
            >
              {isAdded ? "Added" : "Add"}
            </CardButton>
          ) : null}
        </>
      }
    />
  );
}

/** The last card, for a policy the library doesn't have. */
export function BuildOwnCard({ onBuild }: { onBuild: () => void }) {
  return (
    <CardFrame
      icon={PolicyIcon}
      title="Build your own"
      description="Choose who it applies to, then build each rule as a sentence."
      footer={
        <CardButton label="Build" icon={<Icon icon={PlusIcon} size="xsm" />} onClick={onBuild} />
      }
    />
  );
}
