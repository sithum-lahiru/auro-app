import type { DecisionKind, Result } from "../../services/ref-types";
import { resultLabel } from "../../utils/result-label";
import { Chip } from "../ui";

export type ResultChipProps = { kind: DecisionKind; result: Result };

export function ResultChip({ kind, result }: ResultChipProps) {
  const { label, tone } = resultLabel(kind, result);
  return <Chip tone={tone}>{label}</Chip>;
}
