import { LibraryIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { RowName } from "../../../shared/components/astryx/RowName";
import type { PolicySummary } from "../services/policy-types";

/** A policy's icon, by where it came from, with its name and version. The name opens it. */
export function PolicyName(props: { policy: PolicySummary; onOpen: (key: string) => void }) {
  const { key, name, origin, version, baseVersion } = props.policy;
  const number = version ?? baseVersion;
  return (
    <RowName
      icon={origin === "custom" ? PolicyIcon : LibraryIcon}
      // With no name, the key, as the Overview's card shows it (design.md, decision 9).
      name={name ?? key}
      detail={number ? `Version ${number}` : undefined}
      onOpen={() => props.onOpen(key)}
    />
  );
}
