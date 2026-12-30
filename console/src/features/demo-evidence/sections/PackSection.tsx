import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { DownloadIcon } from "../../../shared/components/astryx/icons";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { useTrailQuery } from "../../../shared/hooks/use-demo-query";
import type { DemoPack, TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatDate } from "../../../shared/utils/format";
import { periodText } from "../../../shared/utils/pack-label";
import { useDownloadPack } from "../hooks/use-download-pack";
import { usePackFilesQuery } from "../hooks/use-pack-files-query";
import { contentsOf, policyNameOf, reportOf } from "../utils/report";
import { PackView } from "../utils/search-params";
import { PackFilesView } from "../views/PackFilesView";
import { ReportView } from "../views/ReportView";

type PackSectionProps = {
  packId: string;
  view: PackView;
  onViewChange: (view: PackView) => void;
  onBack: () => void;
};

/** One pack, with its report and its files. */
export function PackSection(props: PackSectionProps) {
  const { data, isError, refetch } = useTrailQuery();
  if (!data) return <LoadState what="evidence pack" isError={isError} onRetry={refetch} />;
  const pack = data.packs.find((one) => one.id === props.packId);
  if (pack?.status !== "ready") {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title="Evidence" />
        <EmptyState
          title={pack ? "This pack isn't ready" : "No evidence pack has this address"}
          actions={<Button label="All evidence" onClick={props.onBack} />}
        />
      </div>
    );
  }
  return <ReadyPack {...props} pack={pack} trail={data.trail} />;
}

type ReadyPackProps = PackSectionProps & { pack: DemoPack; trail: TrailRecord[] };

function ReadyPack({ pack, trail, view, onViewChange, onBack }: ReadyPackProps) {
  const files = usePackFilesQuery(pack, trail);
  const download = useDownloadPack();
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3">
        <Button
          label="All evidence"
          variant="ghost"
          size="sm"
          className="-ml-3 self-start"
          icon={<Icon icon="chevronLeft" size="xsm" />}
          onClick={onBack}
        />
        <PageHeader
          title={periodText(pack)}
          actions={
            <Button
              label="Download ZIP"
              tooltip="Download ZIP"
              icon={<Icon icon={DownloadIcon} size="xsm" />}
              isIconOnly
              isLoading={files.isPending}
              isDisabled={files.isError}
              onClick={() => {
                if (!files.data) return;
                const { zipName: name, zip: bytes } = files.data;
                download(pack, { name, bytes, type: "application/zip" });
              }}
            />
          }
        />
        <Text as="p" color="secondary">
          {policyNameOf(pack)}. Created by {pack.createdBy} on {formatDate(pack.createdAt)}
        </Text>
        <PageTabs
          tabs={[
            { value: PackView.report, label: "Report" },
            { value: PackView.files, label: "Files" },
          ]}
          value={view}
          onChange={onViewChange}
        />
      </div>
      {view === "report" ? (
        <ReportView report={reportOf(contentsOf(pack, trail))} />
      ) : files.data ? (
        <PackFilesView files={files.data} onDownload={(file) => download(pack, file)} />
      ) : (
        <LoadState what="files" isError={files.isError} onRetry={() => files.refetch()} />
      )}
    </div>
  );
}
