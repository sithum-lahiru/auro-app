import type { Tool } from "../../../shared/services/access/access-types";

/** The line under a tool's name: the data it touches, and whether a person approves it. */
export function toolNote({ data, askPolicy }: Tool) {
  return [data.join(", "), askPolicy ? "A person approves each use" : ""]
    .filter(Boolean)
    .join(". ");
}
