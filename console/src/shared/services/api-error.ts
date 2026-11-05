import type { Problem } from "../api/model";

// The one place the console reads what the generated client throws (ADR-030).
// With forceSuccessResponse, any status that isn't ok throws an Error carrying
// status and, when the body was a Problem, info.

/** The HTTP status the generated client puts on what it throws, if any. */
export function statusOf(error: unknown): number | undefined {
  if (typeof error === "object" && error !== null && "status" in error) {
    return typeof error.status === "number" ? error.status : undefined;
  }
  return undefined;
}

/** Whether a value has a Problem's shape: a numeric status and a string title. */
export function isProblem(value: unknown): value is Problem {
  return (
    typeof value === "object" &&
    value !== null &&
    "status" in value &&
    typeof value.status === "number" &&
    "title" in value &&
    typeof value.title === "string"
  );
}

/** The Problem the generated client threw with, if it threw one. A Section shows its title. */
export function problemOf(error: unknown): Problem | undefined {
  if (typeof error === "object" && error !== null && "info" in error && isProblem(error.info)) {
    return error.info;
  }
  return undefined;
}
