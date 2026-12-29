import type { AccessState } from "../../../shared/services/access/access-types";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";

/** The page behind a record, on the list that thing is in now. */
export function linkOf({ link }: TrailRecord, access: AccessState) {
  switch (link?.to) {
    case "item": {
      const status = access.items.find((item) => item.id === link.id)?.status;
      const list = status && status !== "new" ? `status=${status}&` : "";
      return { label: "Open it in Access Control", href: `/access?${list}open=${link.id}` };
    }
    case "request": {
      const status = access.requests.find((request) => request.id === link.id)?.status;
      const list = status && status !== "waiting" ? `request=${status}&` : "";
      return {
        label: "Open the request",
        href: `/access?tab=approvals&${list}open=${link.id}`,
      };
    }
    case "policy":
      return {
        label: "Open the policy's audit log",
        href: `/policies?policy=${link.id}&view=log`,
      };
    case "pack":
      return { label: "Open the evidence pack", href: `/evidence?pack=${link.id}` };
    default:
      return undefined;
  }
}
