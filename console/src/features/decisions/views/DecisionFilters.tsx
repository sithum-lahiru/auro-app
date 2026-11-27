import { SegmentedControl, Select, type SelectOption } from "../../../shared/components/ui";
import { oneOf } from "../../../shared/utils/search-params";
import { defaultRange, entryPointLabels, rangeOptions } from "../constants/labels";
import { EntryPoint, Result } from "../services/decision-types";
import { type DecisionsFilter, TimeRange } from "../utils/search-params";

const all: SelectOption = { id: "all", label: "All" };

const entryPointOptions: SelectOption[] = [
  all,
  ...Object.values(EntryPoint).map((id) => ({ id, label: entryPointLabels[id] })),
];

// The filter is the stored result, and the API filters it without the kind, so
// allow covers a decision's Allowed and an observation's No issue, and deny
// covers Blocked and Flagged.
const resultOptions: SelectOption[] = [
  all,
  { id: Result.allow, label: "Allowed or no issue" },
  { id: Result.deny, label: "Blocked or flagged" },
  { id: Result.pending, label: "Sent for approval" },
];

export type DecisionFiltersProps = {
  filter: DecisionsFilter;
  onChange: (filter: DecisionsFilter) => void;
};

export function DecisionFilters({ filter, onChange }: DecisionFiltersProps) {
  return (
    <div className="flex items-end gap-4">
      <SegmentedControl
        label="Time range"
        options={rangeOptions}
        value={filter.range ?? defaultRange}
        onChange={(id) => onChange({ ...filter, range: oneOf(TimeRange, id) })}
      />
      <Select
        label="Entry point"
        options={entryPointOptions}
        value={filter.entryPoint ?? all.id}
        onChange={(id) => onChange({ ...filter, entryPoint: oneOf(EntryPoint, id) })}
      />
      <Select
        label="Result"
        options={resultOptions}
        value={filter.result ?? all.id}
        onChange={(id) => onChange({ ...filter, result: oneOf(Result, id) })}
      />
    </div>
  );
}
