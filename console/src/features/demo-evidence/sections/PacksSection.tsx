import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { useToast } from "@astryxdesign/core/Toast";
import { PlusIcon } from "../../../shared/components/astryx/icons";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { packChips } from "../../../shared/constants/pack-chips";
import { useDemoMutation, useIsAdmin, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { countResults, packGaps, packRecords } from "../../../shared/services/demo/pack-summary";
import { countOf } from "../../../shared/utils/plural";
import { useDownloadPack } from "../hooks/use-download-pack";
import { makePackFiles } from "../services/pack-files";
import { PackTab } from "../utils/search-params";
import { PackTable } from "../views/PackTable";
import { CreatePackSection } from "./CreatePackSection";

const tabs = [
  { value: PackTab.all, label: "All", emptyTitle: "No evidence pack yet" },
  { value: PackTab.ready, label: packChips.ready.label, emptyTitle: "No pack is ready" },
  { value: PackTab.failed, label: packChips.failed.label, emptyTitle: "No pack has failed" },
];

export type PacksSectionProps = {
  tab: PackTab;
  onTabChange: (tab: PackTab) => void;
  isCreating: boolean;
  onCreatingChange: (isCreating: boolean) => void;
  onOpen: (id: string) => void;
};

export function PacksSection(props: PacksSectionProps) {
  const { tab, onTabChange, isCreating, onCreatingChange, onOpen } = props;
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

  const listedOn = (one: PackTab) =>
    data?.packs.filter((pack) => one === "all" || pack.status === one) ?? [];
  const listed = listedOn(tab);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-5">
        <PageHeader
          title="Evidence"
          actions={
            isAdmin ? (
              <Button
                label="Create evidence pack"
                variant="primary"
                icon={<Icon icon={PlusIcon} size="xsm" />}
                onClick={() => onCreatingChange(true)}
              />
            ) : undefined
          }
        />
        <PageTabs
          label="Status"
          value={tab}
          onChange={onTabChange}
          tabs={tabs.map(({ value, label }) => ({
            value,
            label,
            count: data ? listedOn(value).length : undefined,
          }))}
        />
      </div>
      {data ? (
        <div className="flex flex-col gap-3">
          <StatusSection label={countOf(listed.length, "evidence pack")}>
            <PackTable
              emptyTitle={tabs.find(({ value }) => value === tab)?.emptyTitle ?? ""}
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
          <Text as="p" type="supporting" color="secondary">
            Packs hold actions, times and who was involved. They never hold prompts, answers or file
            contents.
          </Text>
        </div>
      ) : (
        <LoadState what="evidence" isError={isError} onRetry={refetch} />
      )}
      {data && isAdmin ? (
        <CreatePackSection
          isOpen={isCreating}
          onClose={() => onCreatingChange(false)}
          // All is the only tab that shows a pack while it's being made.
          onCreated={() => onTabChange("all")}
          policies={data.policies}
          items={data.access.items}
          oldestRecord={data.actions.at(-1)?.at ?? new Date().toISOString()}
        />
      ) : null}
    </div>
  );
}
