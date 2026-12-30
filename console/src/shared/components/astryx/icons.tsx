import { useIcon } from "@astryxdesign/core/Icon";
import { cx } from "../ui/class-names";
import { Icon } from "../ui/Icon";

// The console's icons, as components Astryx's Icon can take. Astryx's class
// sets the size and colour.

type IconProps = { className?: string };

export function AgentIcon({ className }: IconProps) {
  return <Icon name="agents" className={className} />;
}

export function ServerIcon({ className }: IconProps) {
  return <Icon name="microsoft" className={className} />;
}

export function AllowedIcon({ className }: IconProps) {
  return <Icon name="allowed" className={className} />;
}

export function RefusedIcon({ className }: IconProps) {
  return <Icon name="refused" className={className} />;
}

export function EyeIcon({ className }: IconProps) {
  return <Icon name="eye" className={className} />;
}

export function EditIcon({ className }: IconProps) {
  return <Icon name="edit" className={className} />;
}

export function PlusIcon({ className }: IconProps) {
  return <Icon name="plus" className={className} />;
}

/** Drawn at 80%: its lines reach every corner, so at full size it looks bigger than the check beside it. */
export function CrossIcon({ className }: IconProps) {
  return <Icon name="cross" className={cx(className, "scale-80")} />;
}

export function CopyIcon({ className }: IconProps) {
  return <Icon name="copy" className={className} />;
}

export function DownloadIcon({ className }: IconProps) {
  return <Icon name="download" className={className} />;
}

export function RetryIcon({ className }: IconProps) {
  return <Icon name="retry" className={className} />;
}

export function PolicyIcon({ className }: IconProps) {
  return <Icon name="policies" className={className} />;
}

export function LibraryIcon({ className }: IconProps) {
  return <Icon name="rules" className={className} />;
}

export function EvidenceIcon({ className }: IconProps) {
  return <Icon name="evidence" className={className} />;
}

export function CautionIcon({ className }: IconProps) {
  return <Icon name="caution" className={className} />;
}

export function AccessIcon({ className }: IconProps) {
  return <Icon name="access" className={className} />;
}

export function ModelIcon({ className }: IconProps) {
  return <Icon name="models" className={className} />;
}

export function DocumentIcon({ className }: IconProps) {
  return <Icon name="audit-trail" className={className} />;
}

// The sort buttons' icons in table headings, made from Astryx's own chevron.
function SortIcon({ direction }: { direction?: "up" | "down" }) {
  const chevron = useIcon("chevronDown");
  if (direction === "down") return chevron;
  if (direction === "up") return <span className="flex rotate-180">{chevron}</span>;
  return (
    <span className="flex flex-col text-[0.75em]">
      <span className="-mb-[0.2em] flex rotate-180">{chevron}</span>
      <span className="-mt-[0.2em] flex">{chevron}</span>
    </span>
  );
}

// Astryx's own icons, by the names its components ask for, sized by the text
// size they set. Plain controls, such as chevrons and the close cross, stay Astryx's.
export const astryxIcons = {
  search: <Icon name="search" className="size-[1em]" />,
  clock: <Icon name="clock" className="size-[1em]" />,
  calendar: <Icon name="calendar" className="size-[1em]" />,
  info: <Icon name="info" className="size-[1em]" />,
  success: <Icon name="allowed" className="size-[1em]" />,
  error: <Icon name="refused" className="size-[1em]" />,
  warning: <Icon name="warning" className="size-[1em]" />,
  // Astryx's are arrows. Only its sort buttons use these, and its chat, which we don't have.
  arrowUp: <SortIcon direction="up" />,
  arrowDown: <SortIcon direction="down" />,
  arrowsUpDown: <SortIcon />,
};
