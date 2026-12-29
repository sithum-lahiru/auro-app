import type { AccessItem } from "../../../shared/services/access/access-types";
import { reviewState } from "../../../shared/utils/review";
import type { InventoryStatus } from "./search-params";

/** Whether an item belongs on a folder tab. Only what's approved can be due a review. */
export function hasStatus(item: AccessItem, status: InventoryStatus, now = Date.now()) {
  if (status === "new" || status === "blocked") return item.status === status;
  if (item.status !== "active") return false;
  return status === "approved" || reviewState(item, now) === status;
}
