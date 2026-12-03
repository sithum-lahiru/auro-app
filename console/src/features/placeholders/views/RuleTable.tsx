import { Chip, Table, type TableColumn } from "../../../shared/components/ui";
import type { PlaceholderRule } from "../constants/placeholder-rows";

export type RuleTableProps = { rules: PlaceholderRule[] };

const columns: TableColumn[] = [
  { id: "rule", name: "Rule", isRowHeader: true },
  { id: "source", name: "Source" },
  { id: "usedIn", name: "Used in", noWrap: true },
];

function renderCell(rule: PlaceholderRule, columnId: string) {
  switch (columnId) {
    case "rule":
      return (
        <span className="flex flex-col">
          <span className="text-ink">
            <span className="font-mono text-ink-muted">{rule.number}</span> {rule.sentence}
          </span>
          <span className="text-xs text-ink-muted">{rule.policies.join(" · ")}</span>
        </span>
      );
    case "source":
      return <Chip tone={rule.source === "Auro" ? "success" : "neutral"}>{rule.source}</Chip>;
    case "usedIn": {
      const count = rule.policies.length;
      return <span className="font-mono">{`${count} ${count === 1 ? "policy" : "policies"}`}</span>;
    }
  }
}

/** The rule library, read-only: no row opens. */
export function RuleTable({ rules }: RuleTableProps) {
  return (
    <Table
      aria-label="Rules"
      columns={columns}
      rows={rules}
      rowKey={(rule) => rule.number}
      renderCell={renderCell}
    />
  );
}
