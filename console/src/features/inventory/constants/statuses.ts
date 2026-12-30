import type { StatusTone } from "../../../shared/components/astryx/StatusFilter";
import type { InventoryStatus } from "../utils/search-params";

/** One colour each. A review date in the table has its status's colour too (`ReviewDate`). */
export const statuses: Record<InventoryStatus, { label: string; tone: StatusTone }> = {
  approved: { label: "Approved", tone: "allowed" },
  overdue: { label: "Review overdue", tone: "late" },
  soon: { label: "Review due soon", tone: "soon" },
  new: { label: "Not reviewed", tone: "waiting" },
  blocked: { label: "Blocked", tone: "refused" },
};
