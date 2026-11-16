import type { PrincipalRef } from "../../services/ref-types";
import { refName } from "../../utils/format";

export type WhoProps = { actor: PrincipalRef; onBehalfOf?: PrincipalRef };

/** The actor, and "for" the person they acted for, when there is one. */
export function Who({ actor, onBehalfOf }: WhoProps) {
  return (
    <span>
      {refName(actor)}
      {onBehalfOf ? <span className="text-ink-muted"> for {refName(onBehalfOf)}</span> : null}
    </span>
  );
}
