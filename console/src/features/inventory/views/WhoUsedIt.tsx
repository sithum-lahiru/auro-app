import { Heading } from "@astryxdesign/core/Heading";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { PersonIcon } from "../../../shared/components/astryx/icons";
import { PersonPicture } from "../../../shared/components/astryx/PersonPicture";
import { peoplePictures } from "../../../shared/constants/people-pictures";
import type { Use } from "../../../shared/services/demo/usage";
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

/** Who used an item, most first, over a week, two weeks or a month. */
export function WhoUsedIt({ uses }: { uses: Use[] }) {
  const [days, setDays] = useState("7");
  const summary = usesIn(uses, Number(days));
  const shown = summary.people.slice(0, peopleShown);
  const hidden = summary.people.length - shown.length;
  return (
    <section className="flex flex-col gap-3">
      <span className="flex flex-wrap items-center justify-between gap-2">
        <Heading level={3}>Who used it</Heading>
        <SegmentedControl label="Period" size="sm" value={days} onChange={setDays}>
          {periods.map((period) => (
            <SegmentedControlItem key={period} value={period} label={`${period} days`} />
          ))}
        </SegmentedControl>
      </span>
      <div role="status">
        <Text as="p" color="secondary">
          {summaryText(summary)}
        </Text>
      </div>
      {shown.length > 0 ? (
        <ul className="flex flex-col divide-y divide-line">
          {shown.map(({ name, count }) => (
            <li key={name} className="flex items-center gap-3 py-2">
              {/* The name is beside it, so the picture says nothing more. */}
              <span
                aria-hidden="true"
                className="flex size-7 shrink-0 items-center justify-center rounded-full bg-surface-2 text-ink-muted"
              >
                {peoplePictures.has(name) ? (
                  <PersonPicture name={name} />
                ) : (
                  <PersonIcon className="size-3.5" />
                )}
              </span>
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
      {shown.some(({ name }) => name.startsWith("ID ")) ? (
        <Text type="supporting" color="secondary">
          The vendor sends an ID, not a name.
        </Text>
      ) : null}
    </section>
  );
}
