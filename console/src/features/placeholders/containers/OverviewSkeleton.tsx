import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Card, Skeleton, type SkeletonWidth } from "../../../shared/components/ui";

const range = (length: number) => Array.from({ length }, (_, index) => index);
const widths: SkeletonWidth[] = ["long", "medium", "short"];

/**
 * The Overview while it isn't ready: its title, and its tiles and cards as if
 * they're loading. It asks the API for nothing.
 */
export function OverviewSkeleton() {
  return (
    // The tiles and cards follow this column's width, as the real screen's do.
    <div className="@container flex flex-col gap-8">
      <PageHeader title="Overview" />
      <p className="sr-only">This page isn't ready yet, so it has no figures to show.</p>
      <div className="grid grid-cols-2 gap-5 @2xl:grid-cols-4">
        {range(4).map((tile) => (
          <Card key={tile}>
            <Skeleton size="large" width="short" />
            <Skeleton width="long" />
            <Skeleton width="medium" />
          </Card>
        ))}
      </div>
      <div className="grid gap-5 @4xl:grid-cols-[1.45fr_1fr]">
        <SkeletonCard rows={6} columns={4} />
        <div className="flex min-w-0 flex-col gap-5">
          <SkeletonCard rows={3} columns={2} />
          <SkeletonCard rows={1} columns={2} />
        </div>
      </div>
    </div>
  );
}

/** A card's title, then its rows, with a line above each as in a table. */
function SkeletonCard({ rows, columns }: { rows: number; columns: number }) {
  return (
    <Card padding="none">
      <div className="max-w-90 p-4.5">
        <Skeleton size="large" width="short" />
      </div>
      {range(rows).map((row) => (
        <div key={row} className="flex gap-4 border-t border-line px-4.5 py-4.5">
          {range(columns).map((column) => (
            <div key={column} className="flex-1">
              <Skeleton width={widths[(row + column) % widths.length]} />
            </div>
          ))}
        </div>
      ))}
    </Card>
  );
}
