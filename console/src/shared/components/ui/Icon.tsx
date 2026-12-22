import { cx } from "./class-names";
import { type SolarName, type SolarPath, solarPaths } from "./solar-paths";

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
  | "log-out"
  | "search"
  | "info"
  | "calendar"
  | "warning";
export type IconTone = "current" | "muted" | "on-fill";

/**
 * One of the console's icons, by name, in two tones: the main one, and a greyish
 * purple behind it. It's decoration, hidden from screen readers: the text beside it carries the meaning.
 */
export type IconProps = {
  name: IconName;
  /**
   * The main tone. "current" takes the text's colour, and "muted" is
   * `text-ink-muted`. "on-fill" is for an icon on an accent fill, where the
   * greyish purple wouldn't show: its second tone is a faint text colour.
   */
  tone?: IconTone;
  className?: string;
};

// Which Solar drawing each name is.
const drawings: Record<IconName, SolarName> = {
  overview: "pulse",
  insights: "chart-square",
  approvals: "check-square",
  requests: "inbox",
  "audit-trail": "clock-circle",
  assist: "plain",
  policies: "shield-check",
  rules: "book-2",
  models: "stars",
  catalogue: "widget",
  agents: "bot",
  microsoft: "plug-circle",
  "vendor-drift": "graph-new-up",
  costs: "dollar-minimalistic",
  evidence: "file-check",
  clock: "clock-circle",
  check: "check-circle",
  dot: "record",
  refused: "forbidden-circle",
  allowed: "check-circle",
  person: "user",
  eye: "eye",
  edit: "pen",
  plus: "add-circle",
  settings: "settings",
  "log-out": "logout-2",
  search: "magnifer",
  info: "info-circle",
  calendar: "calendar",
  warning: "danger-triangle",
};

const tones: Record<IconTone, string | false> = {
  current: false,
  muted: "text-ink-muted",
  "on-fill": false,
};

export function Icon({ name, tone = "current", className }: IconProps) {
  const paths: SolarPath[] = solarPaths[drawings[name]];
  const second = tone === "on-fill" ? "fill-current opacity-30" : "fill-duotone";
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      aria-hidden="true"
      className={cx("flex-none", tones[tone], className)}
    >
      {paths.map((path) => (
        <path
          key={path.d}
          d={path.d}
          fillRule={path.evenOdd ? "evenodd" : undefined}
          className={path.soft ? second : "fill-current"}
        />
      ))}
    </svg>
  );
}
