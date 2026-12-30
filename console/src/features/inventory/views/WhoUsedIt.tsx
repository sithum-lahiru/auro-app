import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { InitialsTile } from "../../../shared/components/astryx/PersonAvatar";
import type { Use } from "../../../shared/services/demo/usage";
import { isVendorId } from "../../../shared/utils/initials";
import { countOf } from "../../../shared/utils/plural";
import { type UseSummary, usesIn } from "../utils/uses";

const periods = ["7", "14", "30"];
const peopleShown = 5;

function summaryText({ count, people, isAllRefused }: UseSummary) {
  if (count === 0) return "Nobody used it.";
  if (isAllRefused) return `${countOf(count, "refused call")}.`;
  if (people.length === 0) return `${countOf(count, "use")}, started by the agent itself.`;
  return `${countOf(people.length, "person", "people")}, ${countOf(count, "use")}.`;
}

/** Who used an item, most first, over a week, two weeks or a month. Its tab is its heading. */
export function WhoUsedIt({ uses }: { uses: Use[] }) {
  const [days, setDays] = useState("7");
  const summary = usesIn(uses, Number(days));
  const shown = summary.people.slice(0, peopleShown);
  const hidden = summary.people.length - shown.length;
  return (
    <section className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div role="status">
          <Text as="p" color="secondary">
            {summaryText(summary)}
          </Text>
        </div>
        <SegmentedControl label="Period" size="sm" value={days} onChange={setDays}>
          {periods.map((period) => (
            <SegmentedControlItem key={period} value={period} label={`${period} days`} />
          ))}
        </SegmentedControl>
      </div>
      {shown.length > 0 ? (
        <ul className="flex flex-col divide-y divide-line">
          {shown.map(({ name, count }) => (
            <li key={name} className="flex items-center gap-3 py-2">
              <InitialsTile name={name} />
              <Text className="flex-1">{name}</Text>
              <Text color="secondary">{count.toLocaleString("en")}</Text>
            </li>
          ))}
        </ul>
      ) : null}
      {hidden > 0 ? (
        <Text type="supporting" color="secondary">
          And {countOf(hidden, "other")}.
        </Text>
      ) : null}
      {shown.some(({ name }) => isVendorId(name)) ? (
        <Text type="supporting" color="secondary">
          The vendor sends an ID, not a name.
        </Text>
      ) : null}
    </section>
  );
}
