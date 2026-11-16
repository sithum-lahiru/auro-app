/** The enum value equal to `value`, or undefined when it isn't one. */
export function oneOf<T extends string>(values: Record<string, T>, value: unknown): T | undefined {
  return Object.values(values).find((known) => known === value);
}

/** Whether validation dropped anything from the raw params, so the URL should lose it too. */
export function droppedSearchParams(raw: Record<string, unknown>, valid: object) {
  return Object.keys(raw).some((key) => !(key in valid));
}
