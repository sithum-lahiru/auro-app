import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import type { PolicyRow } from "../services/policy-types";
import { PolicyName } from "./PolicyName";
import type { PolicyTableProps } from "./PolicyTable";

/** The Auro library's policies, with the laws each maps to. A policy's name opens it. */
export function LibraryTable({ policies, emptyTitle, onOpen }: PolicyTableProps) {
  const columns: TableColumn<PolicyRow>[] = [
    {
      key: "name",
      header: "Policy name",
      width: proportional(2, { minWidth: 200 }),
      renderCell: (policy) => <PolicyName policy={policy} onOpen={onOpen} />,
    },
    { key: "ruleCount", header: "Rules" },
    {
      key: "mapsTo",
      header: "Maps to",
      width: proportional(2),
      renderCell: (policy) => policy.mapsTo.join(", ") || "No law named",
    },
  ];
  return (
    <Table
      aria-label="Auro library"
      data={policies}
      columns={columns}
      idKey="id"
      hasHover
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
