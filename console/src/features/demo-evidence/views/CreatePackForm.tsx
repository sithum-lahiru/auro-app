import { Button } from "@astryxdesign/core/Button";
import { DateInput, type DateInputProps } from "@astryxdesign/core/DateInput";
import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { formatDate } from "../../../shared/utils/format";
import { daysProblem } from "../utils/pack-dates";

type Day = NonNullable<DateInputProps["value"]>;
const all = "all";

export type CreatePackFormProps = {
  policies: Pick<DemoPolicy, "id" | "name">[];
  /** The first and last day a pack can cover. */
  limits: { first: string; last: string };
  initial: { from: string; to: string };
  isSaving: boolean;
  onClose: () => void;
  onCreate: (pack: { policyId?: string; from: string; to: string }) => void;
};

/** What a new pack covers: all policies or one, and its days. */
export function CreatePackForm(props: CreatePackFormProps) {
  const { policies, limits, initial, isSaving, onClose, onCreate } = props;
  const [policyId, setPolicyId] = useState(all);
  const [days, setDays] = useState<{ from?: string; to?: string }>(initial);
  const problem = daysProblem(days, limits);
  const shared = {
    min: limits.first as Day,
    max: limits.last as Day,
    isRequired: true,
    width: "100%",
    format: formatDate,
  };
  return (
    <PanelLayout
      title="Create evidence pack"
      onClose={onClose}
      footer={
        <>
          <Button label="Cancel" onClick={onClose} />
          <Button
            label="Create"
            variant="primary"
            isLoading={isSaving}
            isDisabled={problem !== undefined}
            onClick={() => {
              const { from, to } = days;
              if (!from || !to) return;
              onCreate({ from, to, ...(policyId === all ? {} : { policyId }) });
            }}
          />
        </>
      }
    >
      <Selector
        label="Policy"
        options={[
          { value: all, label: "All policies" },
          ...policies.map(({ id, name }) => ({ value: id, label: name })),
        ]}
        value={policyId}
        onChange={setPolicyId}
      />
      <div className="grid grid-cols-2 gap-3">
        <DateInput
          {...shared}
          label="From"
          value={days.from as Day | undefined}
          onChange={(from) => setDays({ ...days, from })}
        />
        <DateInput
          {...shared}
          label="To"
          value={days.to as Day | undefined}
          onChange={(to) => setDays({ ...days, to })}
        />
      </div>
      <div role="status">
        <Text
          as="p"
          color={problem ? "primary" : "secondary"}
          className={problem && "text-danger-text"}
        >
          {problem ?? "Up to 3 months. Days are UTC."}
        </Text>
      </div>
    </PanelLayout>
  );
}
