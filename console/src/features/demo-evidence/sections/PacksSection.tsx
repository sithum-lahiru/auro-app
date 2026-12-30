import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { useToast } from "@astryxdesign/core/Toast";
import { PlusIcon } from "../../../shared/components/astryx/icons";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { StatusFilter, type StatusTone } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { packChips } from "../../../shared/constants/pack-chips";
import { useDemoMutation, useIsAdmin, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { countResults, packGaps, packRecords } from "../../../shared/services/demo/pack-summary";
import { periodText } from "../../../shared/utils/pack-label";
import { countOf } from "../../../shared/utils/plural";
import { useDownloadPack } from "../hooks/use-download-pack";
import { makePackFiles } from "../services/pack-files";
import { policyNameOf } from "../utils/report";
import { PackTab } from "../utils/search-params";
import { PackTable } from "../views/PackTable";
import { CreatePackSection } from "./CreatePackSection";

const tabs: { value: PackTab; label: string; tone: StatusTone; emptyTitle: string }[] = [
  { value: PackTab.all, label: "All", tone: "over", emptyTitle: "No evidence pack yet" },
  {
    value: PackTab.ready,
    label: packChips.ready.label,
    tone: "allowed",
    emptyTitle: "No pack is ready",
  },
  {
    value: PackTab.failed,
    label: packChips.failed.label,
    tone: "refused",
    emptyTitle: "No pack has failed",
  },
];

export type PacksSectionProps = {
  tab: PackTab;
  onTabChange: (tab: PackTab) => void;
  q: string;
  onSearchChange: (q: string) => void;
  isCreating: boolean;
  onCreatingChange: (isCreating: boolean) => void;
  onCreated: () => void;
  onOpen: (id: string) => void;
};

export function PacksSection(props: PacksSectionProps) {
  const { tab, onTabChange, q, onSearchChange, isCreating, onCreatingChange, onOpen } = props;
  const { data, isError, refetch } = useTrailQuery();
  const isAdmin = useIsAdmin();
  const toast = useToast();
  const download = useDownloadPack();
  const retry = useDemoMutation((service, id: string, who) =>
    service.retryPack(id, data?.access.items ?? [], who),
  );
  const saveZip = async (id: string) => {
    const pack = data?.packs.find((one) => one.id === id);
    if (!pack || !data) return;
    try {
      const { zip, zipName } = await makePackFiles(pack, data.trail);
      download(pack, { name: zipName, bytes: zip, type: "application/zip" });
    } catch {
      toast({ body: "This browser couldn't make the files. Try a newer one.", type: "error" });
    }
  };

  // "Jun 2026" finds "1 Jun, 2026".
  const searchable = (text: string) => text.replaceAll(",", "").trim().toLowerCase();
  const needle = searchable(q);
  const found =
    data?.packs.filter((pack) =>
      searchable(`${periodText(pack)} ${policyNameOf(pack)}`).includes(needle),
    ) ?? [];
  const listedOn = (one: PackTab) => found.filter((pack) => one === "all" || pack.status === one);
  const listed = listedOn(tab);

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title="Evidence" />
      {data ? (
        <StatusSection
          label={countOf(listed.length, "evidence pack")}
          tabs={
            <StatusFilter
              value={tab}
              onChange={onTabChange}
              options={tabs.map(({ value, label, tone }) => ({
                value,
                label,
                tone,
                count: listedOn(value).length,
              }))}
            />
          }
          bar={{
            search: { label: "Search by period or policy", value: q, onChange: onSearchChange },
            action: isAdmin ? (
              <Button
                label="Create New"
                variant="primary"
                icon={<Icon icon={PlusIcon} size="xsm" />}
                onClick={() => onCreatingChange(true)}
              />
            ) : undefined,
          }}
        >
          <PackTable
            emptyTitle={
              needle
                ? "No pack matches that search"
                : (tabs.find(({ value }) => value === tab)?.emptyTitle ?? "")
            }
            packs={listed.map((pack) => {
              const records = pack.status === "ready" ? packRecords(pack, data.trail) : [];
              return {
                ...pack,
                actionCount: countResults(records).all,
                gapCount: pack.status === "ready" ? packGaps(pack, records).length : 0,
              };
            })}
            canRetry={isAdmin}
            onOpen={onOpen}
            onDownload={(id) => void saveZip(id)}
            onRetry={(id) => {
              retry.mutate(id);
              // It's being made again, so it leaves Failed. All still shows it.
              if (tab !== "all") onTabChange("all");
            }}
          />
        </StatusSection>
      ) : (
        <LoadState what="evidence" isError={isError} onRetry={refetch} />
      )}
      {data && isAdmin ? (
        <CreatePackSection
          isOpen={isCreating}
          onClose={() => onCreatingChange(false)}
          onCreated={props.onCreated}
          policies={data.policies}
          items={data.access.items}
          oldestRecord={data.actions.at(-1)?.at ?? new Date().toISOString()}
        />
      ) : null}
    </div>
  );
}
