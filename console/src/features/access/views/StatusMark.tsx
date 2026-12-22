import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { AllowedIcon, RefusedIcon } from "../../../shared/components/astryx/icons";
import type { StatusTone } from "../../../shared/components/astryx/StatusFilter";
import type { ItemStatus, RequestStatus } from "../services/access-types";

export const itemTones: Record<ItemStatus, StatusTone> = {
  new: "waiting",
  active: "allowed",
  blocked: "refused",
};

export const requestTones: Record<RequestStatus, StatusTone> = {
  waiting: "waiting",
  approved: "allowed",
  denied: "refused",
  expired: "over",
};

const icons = {
  waiting: { icon: "clock", color: "warning" },
  allowed: { icon: AllowedIcon, color: "success" },
  refused: { icon: RefusedIcon, color: "error" },
  over: { icon: "clock", color: "secondary" },
} as const;

function StatusIcon({ tone }: { tone: StatusTone }) {
  return <Icon {...icons[tone]} size="sm" />;
}

/** A status as an icon and its words, so colour never carries the meaning alone. */
export function StatusMark({ tone, label }: { tone: StatusTone; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <StatusIcon tone={tone} />
      <Text>{label}</Text>
    </span>
  );
}
