import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { type ReviewState, reviewState, reviewText } from "../../../shared/utils/review";

const colors: Record<ReviewState, string | undefined> = {
  overdue: "text-danger-text",
  soon: "text-warn-text",
  later: undefined,
};

/** When an item's next review is due: red once it's late, amber in its last month. */
export function ReviewDate({ item }: { item: AccessItem }) {
  return <Text className={colors[reviewState(item)]}>{reviewText(item)}</Text>;
}
