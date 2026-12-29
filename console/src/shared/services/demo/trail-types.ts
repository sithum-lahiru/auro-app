import type { AccessItem, RequestStatus } from "../access/access-types";
import type { DemoPolicy, DiffLine } from "./policy-types";

export const TrailResult = {
  allowed: "allowed",
  blocked: "blocked",
  flagged: "flagged",
  pending: "pending",
  changed: "changed",
} as const;
export type TrailResult = (typeof TrailResult)[keyof typeof TrailResult];

/** How a record reached Auro. `console` is a person using Auro's own screens. */
export const TrailEntry = {
  gateway: "gateway",
  hook: "hook",
  connect: "connect",
  console: "console",
} as const;
export type TrailEntry = (typeof TrailEntry)[keyof typeof TrailEntry];

export type TrailApproval = {
  status: RequestStatus;
  /** When the agent asked, which names the request in an evidence pack. */
  askedAt: string;
  by?: string;
  /** When it was answered or expired. */
  at?: string;
  /** The request in Access Control, for a recent one. */
  requestId?: string;
};

/** What a record leads to. */
export type TrailLink = { to: "item" | "request" | "policy" | "pack"; id: string };

/**
 * One thing an agent did, or one change a person made. Who, what, when and why,
 * and never a prompt, an answer or a file's contents (ADR-022).
 */
export type TrailRecord = {
  /** 8 hex characters. */
  id: string;
  /** ISO 8601. */
  at: string;
  /** Absent for a person's change. */
  agent?: string;
  /** Who it was for, or who made the change. */
  person?: string;
  did: string;
  on?: string;
  data?: string;
  entry: TrailEntry;
  result: TrailResult;
  reason: string;
  policyId?: string;
  approval?: TrailApproval;
  /** A second record of an action already counted, such as going ahead after a yes. */
  isRepeat?: boolean;
  diff?: DiffLine[];
  link?: TrailLink;
};

export type PackStatus = "building" | "ready" | "failed";

export type DemoPack = {
  id: string;
  /** The one policy it covers, or none for all of them. */
  policy?: { id: string; name: string };
  /** The first and last day it covers, as plain dates. */
  from: string;
  to: string;
  /** ISO 8601. */
  createdAt: string;
  createdBy: string;
  status: PackStatus;
  /** When one still building is done. */
  readyAt?: number;
  /** The inventory and the policies when it was made, since a pack never changes. */
  items: AccessItem[];
  policies: DemoPolicy[];
};

/** Something a person did that changes no record, such as an export. */
export type ConsoleEvent = {
  at: string;
  who: string;
  did: string;
  on: string;
  why?: string;
  link?: TrailLink;
};
