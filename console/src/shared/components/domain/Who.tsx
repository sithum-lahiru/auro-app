import type { PrincipalRef } from "../../services/ref-types";
import { refName } from "../../utils/format";
import { Text } from "../ui";

export type WhoProps = { actor: PrincipalRef; onBehalfOf?: PrincipalRef };

/** The actor, and "for" the person they acted for, when there is one. */
export function Who({ actor, onBehalfOf }: WhoProps) {
  return (
    <span>
      {refName(actor)}
      {onBehalfOf ? <Text variant="muted"> for {refName(onBehalfOf)}</Text> : null}
    </span>
  );
}
