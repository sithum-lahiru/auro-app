import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { OverviewSection } from "../sections/OverviewSection";

export type DemoOverviewScreenProps = {
  /** Opens a record in Audit Trail. */
  onOpenRecord: (id: string) => void;
};

/** What needs a person, what AI did today, and the policies behind it. */
export function DemoOverviewScreen({ onOpenRecord }: DemoOverviewScreenProps) {
  return (
    <AstryxTheme>
      <div className="flex flex-col gap-6">
        <PageHeader title="Overview" />
        <OverviewSection onOpenRecord={onOpenRecord} />
      </div>
    </AstryxTheme>
  );
}
