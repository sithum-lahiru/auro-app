import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { LibraryIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { RowName } from "../../../shared/components/astryx/RowName";
import { rowClick } from "../../../shared/components/astryx/row-click";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { formatDay } from "../../../shared/utils/format";
import { ModeChip } from "./ModeChip";

export type PoliciesTableProps = {
  policies: DemoPolicy[];
  emptyTitle: string;
  onOpen: (id: string) => void;
};

/** A click anywhere on a row opens its policy, as its name does. */
export function PoliciesTable({ policies, emptyTitle, onOpen }: PoliciesTableProps) {
  const columns: TableColumn<DemoPolicy>[] = [
    {
      key: "name",
      header: "Policy name",
      width: proportional(2, { minWidth: 220 }),
      renderCell: ({ id, name, version, libraryId }) => (
        <RowName
          icon={libraryId ? LibraryIcon : PolicyIcon}
          name={name}
          detail={`Version ${version}`}
          onOpen={() => onOpen(id)}
        />
      ),
    },
    {
      key: "libraryId",
      header: "Source",
      renderCell: ({ libraryId }) => (libraryId ? "Auro library" : "Your own"),
    },
    { key: "rules", header: "Rules", renderCell: ({ rules }) => rules.length },
    { key: "mode", header: "Status", renderCell: ({ mode }) => <ModeChip mode={mode} /> },
    {
      key: "history",
      header: "Last changed",
      renderCell: ({ history }) => (history[0] ? formatDay(history[0].at) : ""),
    },
  ];
  return (
    <Table
      aria-label="Policies"
      data={policies}
      columns={columns}
      idKey="id"
      hasHover
      plugins={{ rowClick }}
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
