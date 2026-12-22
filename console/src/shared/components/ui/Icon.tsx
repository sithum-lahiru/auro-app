import type { ReactNode } from "react";
import { cx } from "./class-names";

/** A sidebar item's icon, by its screen. */
export type ScreenIconName =
  | "overview"
  | "insights"
  | "approvals"
  | "requests"
  | "audit-trail"
  | "assist"
  | "policies"
  | "rules"
  | "models"
  | "catalogue"
  | "agents"
  | "microsoft"
  | "vendor-drift"
  | "costs"
  | "evidence";

export type IconName =
  | ScreenIconName
  | "clock"
  | "check"
  | "dot"
  | "allowed"
  | "refused"
  | "person"
  | "eye"
  | "edit"
  | "plus"
  | "settings"
  | "log-out";
export type IconTone = "current" | "muted";

/**
 * One of the console's line icons, by name. It's decoration, hidden from screen
 * readers: the text beside it carries the meaning.
 */
export type IconProps = {
  name: IconName;
  /** "current" takes the text's colour, and "muted" is `text-ink-muted`. */
  tone?: IconTone;
  className?: string;
};

// The mockup's line icons, drawn on a 24px grid. The sidebar's clock and the
// approval panel's are the same drawing.
const clockFace = (
  <>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 7v5l3 2" />
  </>
);

const paths: Record<IconName, ReactNode> = {
  overview: <path d="M3 12h4l3-8 4 16 3-8h4" />,
  insights: (
    <path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5L18 18M6 18l2.5-2.5M15.5 8.5L18 6" />
  ),
  approvals: (
    <>
      <path d="M9 11l3 3 8-8" />
      <path d="M20 12v6a2 2 0 01-2 2H6a2 2 0 01-2-2V6a2 2 0 012-2h9" />
    </>
  ),
  requests: <path d="M22 12h-6l-2 3h-4l-2-3H2M5.5 5h13L22 12v6a2 2 0 01-2 2H4a2 2 0 01-2-2v-6z" />,
  "audit-trail": clockFace,
  assist: <path d="M4 12l16-8-6 16-2-7z" />,
  policies: <path d="M12 2l8 4v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6z" />,
  rules: (
    <path d="M2 4h7a3 3 0 013 3v13a2.5 2.5 0 00-2.5-2.5H2zM22 4h-7a3 3 0 00-3 3v13a2.5 2.5 0 012.5-2.5H22z" />
  ),
  models: <path d="M12 3l1.9 5.6L19.5 10l-5.6 1.9L12 17.5l-1.9-5.6L4.5 10l5.6-1.4z" />,
  catalogue: (
    <>
      <rect x="4" y="4" width="7" height="7" rx="1.5" />
      <rect x="13" y="4" width="7" height="7" rx="1.5" />
      <rect x="4" y="13" width="7" height="7" rx="1.5" />
      <rect x="13" y="13" width="7" height="7" rx="1.5" />
    </>
  ),
  agents: (
    <>
      <rect x="4" y="7" width="16" height="12" rx="3" />
      <path d="M12 3v4M9 13h.01M15 13h.01" />
    </>
  ),
  microsoft: <path d="M9 2v5M15 2v5M6 7h12v4a6 6 0 01-12 0zM12 17v5" />,
  "vendor-drift": (
    <>
      <path d="M4.9 17a8 8 0 1114.2 0" />
      <path d="M12 13l3.5-3.5" />
    </>
  ),
  costs: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M14.5 9.5c-.5-1-1.5-1.5-2.5-1.5-1.4 0-2.5.8-2.5 2s1.1 1.7 2.5 2 2.5.8 2.5 2-1.1 2-2.5 2c-1 0-2-.5-2.5-1.5M12 6.5v1.5M12 16v1.5" />
    </>
  ),
  evidence: (
    <>
      <path d="M14 3H6a2 2 0 00-2 2v14a2 2 0 002 2h12a2 2 0 002-2V9z" />
      <path d="M14 3v6h6M9 15l2 2 4-4" />
    </>
  ),
  clock: clockFace,
  check: <path d="M5 12.5l4.5 4.5L19 7.5" />,
  dot: <circle cx="12" cy="12" r="3" />,
  allowed: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M8 12.5l2.7 2.7L16 9.5" />
    </>
  ),
  refused: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M5.7 5.7l12.6 12.6" />
    </>
  ),
  person: (
    <>
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21a8 8 0 0116 0" />
    </>
  ),
  eye: (
    <>
      <path d="M2 12s3.5-6.5 10-6.5S22 12 22 12s-3.5 6.5-10 6.5S2 12 2 12z" />
      <circle cx="12" cy="12" r="2.5" />
    </>
  ),
  edit: <path d="M4 20h4L19 9l-4-4L4 16zM13 7l4 4" />,
  plus: <path d="M12 5v14M5 12h14" />,
  settings: (
    <>
      <path d="M4 7h9M19 7h1M4 17h1M11 17h9" />
      <circle cx="16" cy="7" r="3" />
      <circle cx="8" cy="17" r="3" />
    </>
  ),
  "log-out": <path d="M9 4H6a2 2 0 00-2 2v12a2 2 0 002 2h3M15 8l4 4-4 4M19 12H9" />,
};

const tones: Record<IconTone, string | false> = {
  current: false,
  muted: "text-ink-muted",
};

export function Icon({ name, tone = "current", className }: IconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      width="15"
      height="15"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className={cx("flex-none", tones[tone], className)}
    >
      {paths[name]}
    </svg>
  );
}
