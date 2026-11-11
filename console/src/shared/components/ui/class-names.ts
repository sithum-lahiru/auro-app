/**
 * Joins a primitive's own classes with the className a screen passes for layout
 * (ADR-016). Classes are not merged, so a later class does not reliably override
 * an earlier one: a different look is a new variant.
 */
export function cx(...parts: (string | false | undefined)[]): string {
  return parts.filter(Boolean).join(" ");
}
