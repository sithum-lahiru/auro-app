import { Text } from "@astryxdesign/core/Text";
import { requestStatusLabels } from "../../constants/access-labels";
import { trailResultLabels, trailResultTones } from "../../constants/trail-labels";
import type { TrailRecord } from "../../services/demo/trail-types";
import { Chip } from "../ui";

/** What Auro did about a record, and for a request, how a person answered. */
export function ResultMark({ record }: { record: Pick<TrailRecord, "result" | "approval"> }) {
  const { result, approval } = record;
  // "Sent for approval" already says it's waiting.
  const isAnswered = result === "pending" && approval && approval.status !== "waiting";
  return (
    <span className="flex flex-col items-start gap-0.5">
      <Chip tone={trailResultTones[result]}>{trailResultLabels[result]}</Chip>
      {isAnswered ? (
        <Text type="supporting" color="secondary">
          {requestStatusLabels[approval.status]}
        </Text>
      ) : null}
    </span>
  );
}
