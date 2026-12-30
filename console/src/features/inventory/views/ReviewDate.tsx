import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { type ReviewState, reviewState, reviewText } from "../../../shared/utils/review";

const colors: Record<ReviewState, string | undefined> = {
  overdue: "text-asked-text",
  soon: "text-info-text",
  later: undefined,
};

/** When an item's next review is due: plum once it's late, blue in its last month, as on the tabs. */
export function ReviewDate({ item }: { item: AccessItem }) {
  return <Text className={colors[reviewState(item)]}>{reviewText(item)}</Text>;
}
