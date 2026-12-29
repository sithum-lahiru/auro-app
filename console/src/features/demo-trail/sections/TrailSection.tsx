import { Button } from "@astryxdesign/core/Button";
import { DropdownMenu } from "@astryxdesign/core/DropdownMenu";
import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { useToast } from "@astryxdesign/core/Toast";
import { useMemo, useState } from "react";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { SearchBox } from "../../../shared/components/astryx/SearchBox";
import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { cx } from "../../../shared/components/ui/class-names";
import { trailEntryLabels } from "../../../shared/constants/trail-labels";
import { useDemoMutation, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { RequestStatus } from "../../../shared/services/access/access-types";
import { TrailEntry, TrailResult } from "../../../shared/services/demo/trail-types";
import { countOf } from "../../../shared/utils/plural";
import { saveTrail, TrailFormat } from "../utils/export-trail";
import { filterTrail } from "../utils/filter-trail";
import { TrailRange, type TrailSearch } from "../utils/search-params";
import { pageTabs, recordsOn, recordsUnder, tableTabs } from "../utils/trail-tabs";
import { TrailTable } from "../views/TrailTable";

const pageSize = 25;

const entries = [
  { value: "all", label: "All entry points" },
  ...Object.values(TrailEntry).map((entry) => ({ value: entry, label: trailEntryLabels[entry] })),
];

const ranges: { value: TrailRange; label: string }[] = [
  { value: "1h", label: "Last hour" },
  { value: "24h", label: "Last 24 hours" },
  { value: "7d", label: "Last 7 days" },
  { value: "30d", label: "Last 30 days" },
  { value: "1y", label: "Last year" },
];

export type TrailSectionProps = {
  filters: Omit<TrailSearch, "record">;
  onFilter: (filters: TrailSearch) => void;
  onOpen: (id: string) => void;
};

export function TrailSection({ filters, onFilter, onOpen }: TrailSectionProps) {
  const { data, isError, refetch } = useTrailQuery();
  const toast = useToast();
  const log = useDemoMutation((service, on: string, who) =>
    service.log({ who, did: "Exported the audit trail", on }),
  );
  const { tab = "all", result, answer, entry, range = "30d", q = "" } = filters;
  const trail = data?.trail;
  const found = useMemo(
    () => (trail ? filterTrail(trail, { q, entry, range }) : []),
    [trail, q, entry, range],
  );
  // How many rows show. A new filter starts again from the first page.
  const view = JSON.stringify(filters);
  const [shown, setShown] = useState({ view, count: pageSize });
  const count = shown.view === view ? shown.count : pageSize;

  const tabBar = (
    <PageTabs
      label="Records"
      value={tab}
      onChange={(next) =>
        // What split the last tab doesn't apply to the next one.
        onFilter({
          ...filters,
          tab: next === "all" ? undefined : next,
          result: undefined,
          answer: undefined,
        })
      }
      tabs={pageTabs}
    />
  );

  if (!data) {
    return (
      <div className="flex flex-col gap-8">
        {tabBar}
        <LoadState what="audit trail" isError={isError} onRetry={refetch} />
      </div>
    );
  }

  const onTab = recordsOn(tab, found);
  const splits = tableTabs[tab];
  const split = (tab === "pending" ? answer : result) ?? "all";
  const listed = recordsUnder(split, onTab);
  const save = async (format: TrailFormat) => {
    try {
      const name = await saveTrail(format, listed, data.policies);
      log.mutate(countOf(listed.length, "record"));
      toast({ body: `Downloaded ${name}.` });
    } catch {
      toast({ body: "This browser couldn't make the file. Try CSV.", type: "error" });
    }
  };

  return (
    <div className="flex flex-col gap-8">
      {tabBar}
      <div className="flex flex-col gap-3">
        <StatusSection
          label={countOf(listed.length, "record")}
          tabs={
            splits.length > 0 ? (
              <StatusFilter
                value={split}
                onChange={(value) =>
                  onFilter({
                    ...filters,
                    result: Object.values(TrailResult).find((one) => one === value),
                    answer: Object.values(RequestStatus).find((one) => one === value),
                  })
                }
                options={splits.map((option) => ({
                  ...option,
                  count: recordsUnder(option.value, onTab).length,
                }))}
              />
            ) : undefined
          }
        >
          <div
            className={cx(
              "flex flex-wrap items-center justify-between gap-3 pb-2",
              splits.length > 0 && "pt-4",
            )}
          >
            <div className="flex flex-wrap items-center gap-3">
              <SearchBox
                label="Search by ID, agent or person"
                value={q}
                onChange={(next) => onFilter({ ...filters, q: next || undefined })}
              />
              <Selector
                label="Entry point"
                isLabelHidden
                width={170}
                options={entries}
                value={entry ?? "all"}
                onChange={(value) =>
                  onFilter({
                    ...filters,
                    entry: Object.values(TrailEntry).find((one) => one === value),
                  })
                }
              />
              <Selector
                label="Time"
                isLabelHidden
                width={150}
                options={ranges}
                value={range}
                onChange={(value) => {
                  const next = Object.values(TrailRange).find((one) => one === value);
                  onFilter({ ...filters, range: next === "30d" ? undefined : next });
                }}
              />
            </div>
            <DropdownMenu
              button={{ label: "Export", isDisabled: listed.length === 0 }}
              items={[
                { label: "CSV file", onClick: () => void save(TrailFormat.csv) },
                { label: "Excel file", onClick: () => void save(TrailFormat.excel) },
              ]}
            />
          </div>
          <TrailTable
            records={listed.slice(0, count)}
            policies={data.policies}
            emptyTitle={
              q.trim() ? "No record matches that search" : "Nothing in this time. Try a longer one."
            }
            onOpen={onOpen}
          />
          {listed.length > 0 ? (
            <div className="flex flex-wrap items-center justify-between gap-3 pb-2">
              <Text color="secondary">
                Showing {Math.min(count, listed.length).toLocaleString("en")} of{" "}
                {listed.length.toLocaleString("en")}
              </Text>
              {listed.length > count ? (
                <Button
                  label="Show more"
                  size="sm"
                  onClick={() => setShown({ view, count: count + pageSize })}
                />
              ) : null}
            </div>
          ) : null}
        </StatusSection>
        <Text as="p" type="supporting" color="secondary">
          Times are in your time zone. Auro never keeps prompts, answers or file contents.
        </Text>
      </div>
    </div>
  );
}
