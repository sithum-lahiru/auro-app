import { Select, type SelectOption } from "../../../shared/components/ui";
import { oneOf } from "../../../shared/utils/search-params";
import { entryPointLabels } from "../constants/labels";
import { EntryPoint, Result } from "../services/decision-types";
import type { DecisionsFilter } from "../utils/search-params";

const all: SelectOption = { id: "all", label: "All" };

const sourceOptions: SelectOption[] = [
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
    <div className="flex gap-4">
      <Select
        label="Source"
        options={sourceOptions}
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
