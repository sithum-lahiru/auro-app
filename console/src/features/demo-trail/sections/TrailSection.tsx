import { Button } from "@astryxdesign/core/Button";
import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { useToast } from "@astryxdesign/core/Toast";
import { useMemo, useState } from "react";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { trailEntryLabels } from "../../../shared/constants/trail-labels";
import { useDemoMutation, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { TrailEntry, TrailResult } from "../../../shared/services/demo/trail-types";
import { countOf } from "../../../shared/utils/plural";
import { saveTrail, TrailFormat } from "../utils/export-trail";
import { filterTrail } from "../utils/filter-trail";
import { TrailRange, type TrailSearch } from "../utils/search-params";
import { recordsUnder, resultTabs } from "../utils/trail-tabs";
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
  const { result = "all", entry, range = "30d", q = "" } = filters;
  const trail = data?.trail;
  const found = useMemo(
    () => (trail ? filterTrail(trail, { q, entry, range }) : []),
    [trail, q, entry, range],
  );
  // How many rows show. A new filter starts again from the first page.
  const view = JSON.stringify(filters);
  const [shown, setShown] = useState({ view, count: pageSize });
  const count = shown.view === view ? shown.count : pageSize;

  if (!data) return <LoadState what="audit trail" isError={isError} onRetry={refetch} />;

  const listed = recordsUnder(result, found);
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
    <StatusSection
      label={countOf(listed.length, "record")}
      tabs={
        <StatusFilter
          value={result}
          onChange={(value) =>
            onFilter({
              ...filters,
              result: Object.values(TrailResult).find((one) => one === value),
            })
          }
          options={resultTabs.map((option) => ({
            ...option,
            count: recordsUnder(option.value, found).length,
          }))}
        />
      }
      bar={{
        search: {
          label: "Search by ID, agent or person",
          value: q,
          onChange: (next) => onFilter({ ...filters, q: next || undefined }),
        },
        filters: (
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
        ),
        dates: (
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
        ),
        exportAs: {
          isDisabled: listed.length === 0,
          items: [
            { label: "CSV file", onClick: () => void save(TrailFormat.csv) },
            { label: "Excel file", onClick: () => void save(TrailFormat.excel) },
          ],
        },
      }}
    >
      <TrailTable
        records={listed}
        limit={count}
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
  );
}
