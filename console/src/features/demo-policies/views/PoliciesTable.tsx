import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { LibraryIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { RowName } from "../../../shared/components/astryx/RowName";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import { type DemoPolicy, PolicyMode } from "../../../shared/services/demo/policy-types";
import { formatDay } from "../../../shared/utils/format";
import { timeOf } from "../../../shared/utils/sort-rows";
import { ModeChip } from "./ModeChip";

export type PoliciesTableProps = {
  policies: DemoPolicy[];
  emptyTitle: string;
  onOpen: (id: string) => void;
};

const modes = Object.values(PolicyMode);

/** A click anywhere on a row opens its policy, as its name does. */
export function PoliciesTable({ policies, emptyTitle, onOpen }: PoliciesTableProps) {
  const sourceOf = ({ libraryId }: DemoPolicy) => (libraryId ? "Auro library" : "Your own");
  const columns: SortedColumn<DemoPolicy>[] = [
    {
      key: "name",
      header: "Policy name",
      sortBy: ({ name }) => name,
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
      key: "mode",
      header: "Status",
      // On first, as the tabs have them.
      sortBy: ({ mode }) => modes.indexOf(mode),
      renderCell: ({ mode }) => <ModeChip mode={mode} />,
    },
    {
      key: "libraryId",
      header: "Source",
      sortBy: sourceOf,
      renderCell: sourceOf,
    },
    {
      key: "rules",
      header: "Rules",
      sortBy: ({ rules }) => rules.length,
      renderCell: ({ rules }) => rules.length,
    },
    {
      key: "history",
      header: "Last changed",
      sortBy: ({ history }) => timeOf(history[0]?.at),
      renderCell: ({ history }) => (history[0] ? formatDay(history[0].at) : ""),
    },
  ];
  return (
    <SortedTable
      aria-label="Policies"
      data={policies}
      defaultSort={{ key: "mode", direction: "ascending" }}
      columns={columns}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
