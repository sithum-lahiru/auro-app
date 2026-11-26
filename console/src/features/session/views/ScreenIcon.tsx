import type { ReactNode } from "react";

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

// The mockup's line icons, drawn on a 24px grid in the item's own colour.
const paths: Record<ScreenIconName, ReactNode> = {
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
  "audit-trail": (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5l3 2" />
    </>
  ),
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
};

/** A sidebar item's icon. It's decoration: the item's label is its name. */
export function ScreenIcon({ name }: { name: ScreenIconName }) {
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
      className="flex-none"
    >
      {paths[name]}
    </svg>
  );
}
