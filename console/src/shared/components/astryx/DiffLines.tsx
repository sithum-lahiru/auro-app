import { Text } from "@astryxdesign/core/Text";
import type { DiffLine } from "../../services/demo/policy-types";
import { cx } from "../ui/class-names";

const looks = {
  before: { label: "Before", className: "bg-danger-soft" },
  after: { label: "After", className: "bg-positive-soft" },
};

/** What a change replaced, and with what. The words say which, not only the colour. */
export function DiffLines({ diff }: { diff: DiffLine[] }) {
  return (
    <div className="flex flex-col gap-1">
      {diff.map(({ when, text }) => (
        <p
          key={`${when} ${text}`}
          className={cx("rounded-sm px-2.5 py-1.5", looks[when].className)}
        >
          <Text weight="semibold">{looks[when].label}:</Text> <Text>{text}</Text>
        </p>
      ))}
    </div>
  );
}
