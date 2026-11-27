/**
 * A policy's version and the Auro library version it came from, such as
 * "v14 · base v14", with "—" when it has neither (design.md, decision 9).
 */
export function versionLabel(version?: string, baseVersion?: string): string {
  const parts = [
    version ? `v${version}` : undefined,
    baseVersion ? `base v${baseVersion}` : undefined,
  ];
  return parts.filter(Boolean).join(" · ") || "—";
}
