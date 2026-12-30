import type { ItemStatus, RequestStatus } from "../../services/access/access-types";
import { Chip } from "../ui";
import { chipTones, type StatusTone } from "./StatusFilter";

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

/** An item's or request's status, for its side panel's header. */
export function StatusBadge({ tone, label }: { tone: StatusTone; label: string }) {
  return <Chip tone={chipTones[tone]}>{label}</Chip>;
}
