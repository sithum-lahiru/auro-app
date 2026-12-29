import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { requestStatusLabels } from "../../constants/access-labels";
import { trailResultLabels } from "../../constants/trail-labels";
import type { TrailRecord } from "../../services/demo/trail-types";
import { AllowedIcon, CautionIcon, EditIcon, RefusedIcon } from "./icons";

const icons = {
  allowed: { icon: AllowedIcon, color: "success" },
  blocked: { icon: RefusedIcon, color: "error" },
  flagged: { icon: CautionIcon, color: "warning" },
  pending: { icon: "clock", color: "warning" },
  changed: { icon: EditIcon, color: "secondary" },
} as const;

/** What Auro did about a record, and for a request, how a person answered. */
export function ResultMark({ record }: { record: Pick<TrailRecord, "result" | "approval"> }) {
  const { result, approval } = record;
  const answer =
    result === "pending" && approval ? requestStatusLabels[approval.status] : undefined;
  return (
    <span className="flex items-start gap-1.5">
      <span className="pt-0.5">
        <Icon {...icons[result]} size="sm" />
      </span>
      <span className="flex flex-col">
        <Text>{trailResultLabels[result]}</Text>
        {answer ? (
          <Text type="supporting" color="secondary">
            {answer}
          </Text>
        ) : null}
      </span>
    </span>
  );
}
