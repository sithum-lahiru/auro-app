import { PageHeader } from "../../../shared/components/layout/PageHeader";
import {
  Skeleton,
  type SkeletonWidth,
  Table,
  type TableColumn,
} from "../../../shared/components/ui";

export type SkeletonScreenProps = {
  title: string;
  /** The real table's column names, the first of them the row header. */
  columns: string[];
};

const rows = Array.from({ length: 8 }, (_, index) => index);
const widths: SkeletonWidth[] = ["medium", "long", "short"];

/**
 * A page that isn't ready: its title, and a table that looks as if it's loading.
 * It asks the API for nothing.
 */
export function SkeletonScreen({ title, columns }: SkeletonScreenProps) {
  const tableColumns: TableColumn[] = columns.map((name, index) => ({
    id: String(index),
    name,
    isRowHeader: index === 0,
  }));
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={title} />
      <p className="sr-only">This page isn't ready yet, so its table is empty.</p>
      <Table
        aria-label={title}
        columns={tableColumns}
        rows={rows}
        rowKey={(row) => `row-${row}`}
        renderCell={(row, columnId) => (
          <Skeleton width={widths[(row + Number(columnId)) % widths.length]} />
        )}
      />
    </div>
  );
}
