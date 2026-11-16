import { Chip } from "../../../shared/components/ui";
import type { DecisionKind, Result } from "../services/decision-types";
import { resultLabel } from "../utils/result-label";

export type ResultChipProps = { kind: DecisionKind; result: Result };

export function ResultChip({ kind, result }: ResultChipProps) {
  const { label, tone } = resultLabel(kind, result);
  return <Chip tone={tone}>{label}</Chip>;
}
