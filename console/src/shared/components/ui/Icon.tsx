import { cx } from "./class-names";
import { type CoreName, corePaths, type IconPath } from "./core-paths";

/** A sidebar item's icon, by its screen. */
export type ScreenIconName =
  | "overview"
  | "insights"
  | "access"
  | "requests"
  | "audit-trail"
  | "assist"
  | "policies"
  | "rules"
  | "models"
  | "catalogue"
  | "inventory"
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
  | "cross"
  | "settings"
  | "log-out"
  | "search"
  | "info"
  | "calendar"
  | "warning"
  | "caution"
  | "copy"
  | "download"
  | "retry"
  | "collapse"
  | "expand";
export type IconTone = "current" | "muted";

/**
 * One of the console's solid icons, by name. It's decoration, hidden from screen
 * readers: the text beside it carries the meaning.
 */
export type IconProps = {
  name: IconName;
  /** "current" takes the text's colour, and "muted" is `text-ink-muted`. */
  tone?: IconTone;
  className?: string;
};

// Which Core drawing each name is.
const drawings: Record<IconName, CoreName> = {
  overview: "dashboard-circle",
  insights: "graph-dot",
  access: "key",
  requests: "inbox-tray-1",
  "audit-trail": "script-2",
  assist: "mail-send-email-message",
  policies: "justice-scale-1",
  rules: "open-book",
  models: "ai-generate-variation-spark",
  catalogue: "module-three",
  inventory: "layers-1",
  agents: "ai-chip-spark",
  microsoft: "database-server-1",
  "vendor-drift": "graph-arrow-increase",
  costs: "dollar-coin",
  evidence: "folder-check",
  clock: "circle-clock",
  check: "check",
  dot: "circle",
  allowed: "check",
  refused: "subtract-circle",
  person: "user-circle-single",
  eye: "visible",
  edit: "pencil",
  plus: "add-1",
  cross: "delete-1",
  settings: "cog",
  "log-out": "logout-1",
  search: "magnifying-glass",
  info: "information-circle",
  calendar: "blank-calendar",
  warning: "warning-triangle",
  caution: "warning-octagon",
  copy: "copy-paste",
  download: "inbox-tray-1",
  retry: "arrow-round-right",
  collapse: "move-left",
  expand: "move-right",
};

const tones: Record<IconTone, string | false> = {
  current: false,
  muted: "text-ink-muted",
};

export function Icon({ name, tone = "current", className }: IconProps) {
  const paths: IconPath[] = corePaths[drawings[name]];
  return (
    <svg
      viewBox="0 0 14 14"
      width="14"
      height="14"
      fill="currentColor"
      aria-hidden="true"
      className={cx("flex-none", tones[tone], className)}
    >
      {paths.map((path) => (
        <path key={path.d} d={path.d} fillRule={path.evenOdd ? "evenodd" : undefined} />
      ))}
    </svg>
  );
}
