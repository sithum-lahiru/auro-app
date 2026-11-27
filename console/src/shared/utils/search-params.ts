/** The enum value equal to `value`, or undefined when it isn't one. */
export function oneOf<T extends string>(values: Record<string, T>, value: unknown): T | undefined {
  return Object.values(values).find((known) => known === value);
}

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** `value` when it's a UUID, the shape of every Auro id, or undefined when it isn't. */
export function uuidOf(value: unknown): string | undefined {
  return typeof value === "string" && uuidPattern.test(value) ? value : undefined;
}

/** Whether validation dropped anything from the raw params, so the URL should lose it too. */
export function droppedSearchParams(raw: Record<string, unknown>, valid: object) {
  return Object.keys(raw).some((key) => !(key in valid));
}
