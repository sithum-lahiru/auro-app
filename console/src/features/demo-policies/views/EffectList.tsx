import { Text } from "@astryxdesign/core/Text";
import { PlainTable } from "../../../shared/components/astryx/PlainTable";
import { doingText, type Effect } from "../../../shared/services/demo/policy-rules";
import type { BuiltRule } from "../../../shared/services/demo/policy-types";

export type EffectListProps = {
  effects: Effect[];
  /** The policy's rules, to name the ones the preview can't tell. */
  rules: BuiltRule[];
};

/** What agents may do today that would go differently. */
export function EffectList({ effects, rules }: EffectListProps) {
  const unknown = rules.flatMap((rule) => (rule.fixed && !rule.check ? [rule.fixed] : []));
  return (
    <>
      {effects.length > 0 ? (
        <PlainTable
          label="What changes"
          columns={["What agents may do today", "Now", "After"]}
          rows={effects.map(({ doing, before, after }) => [doingText(doing), before, after])}
        />
      ) : unknown.length < rules.length ? (
        <Text as="p">Nothing agents may do today would change.</Text>
      ) : null}
      {unknown.length > 0 ? (
        <div className="flex flex-col gap-1">
          <Text as="p">Auro can't show ahead of time what these rules would change:</Text>
          <ul className="list-disc pl-5">
            {unknown.map((sentence) => (
              <li key={sentence}>
                <Text>{sentence}</Text>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </>
  );
}
