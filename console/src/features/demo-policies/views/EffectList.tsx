import { proportional } from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import { doingText, type Effect } from "../../../shared/services/demo/policy-rules";
import type { BuiltRule } from "../../../shared/services/demo/policy-types";

export type EffectListProps = {
  effects: Effect[];
  /** The policy's rules, to name the ones the preview can't tell. */
  rules: BuiltRule[];
};

type EffectRow = { id: string; doing: string; before: string; after: string };

const columns: SortedColumn<EffectRow>[] = [
  {
    key: "doing",
    header: "What agents may do today",
    width: proportional(2),
    sortBy: ({ doing }) => doing,
  },
  { key: "before", header: "Now", sortBy: ({ before }) => before },
  { key: "after", header: "After", sortBy: ({ after }) => after },
];

/** What agents may do today that would go differently. */
export function EffectList({ effects, rules }: EffectListProps) {
  const unknown = rules.flatMap((rule) => (rule.fixed && !rule.check ? [rule.fixed] : []));
  return (
    <>
      {effects.length > 0 ? (
        <SortedTable
          aria-label="What changes"
          columns={columns}
          idKey="id"
          data={effects.map(({ doing, before, after }) => {
            const text = doingText(doing);
            return { id: `${text}|${before}|${after}`, doing: text, before, after };
          })}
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
