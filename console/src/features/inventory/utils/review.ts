import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatDay } from "../../../shared/utils/format";
import type { InventoryStatus } from "./search-params";

/** An approval is good for this long. Then a person looks again. */
const monthsBetweenReviews = 6;
const soon = 30 * 24 * 60 * 60_000;

/** When the next review is due, or nothing for an item with no review on record. */
export function reviewDue(item: AccessItem) {
  if (!item.lastReviewed) return undefined;
  const due = new Date(item.lastReviewed);
  due.setMonth(due.getMonth() + monthsBetweenReviews);
  return due;
}

export type ReviewState = "overdue" | "soon" | "later";

export function reviewState(item: AccessItem, now = Date.now()): ReviewState {
  const due = reviewDue(item)?.getTime();
  if (due === undefined) return "later";
  if (due < now) return "overdue";
  return due - now <= soon ? "soon" : "later";
}

/** The review in words, such as "Due 15 Jun 2027", or "Was due" once it's late. */
export function reviewText(item: AccessItem, now = Date.now()) {
  const due = reviewDue(item);
  if (!due) return "Not set";
  return `${due.getTime() < now ? "Was due" : "Due"} ${formatDay(due.toISOString())}`;
}

/** Whether an item belongs on a folder tab. Only what's approved can be due a review. */
export function hasStatus(item: AccessItem, status: InventoryStatus, now = Date.now()) {
  if (status === "new" || status === "blocked") return item.status === status;
  if (item.status !== "active") return false;
  return status === "approved" || reviewState(item, now) === status;
}
