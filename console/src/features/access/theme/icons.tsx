import { Icon } from "../../../shared/components/ui/Icon";

// The console's line icons, as components Astryx's Icon can take. Astryx's class
// sets the size and colour.

type IconProps = { className?: string };

export function AgentIcon({ className }: IconProps) {
  return <Icon name="agents" className={className} />;
}

export function ServerIcon({ className }: IconProps) {
  return <Icon name="microsoft" className={className} />;
}

export function ModelIcon({ className }: IconProps) {
  return <Icon name="models" className={className} />;
}

export function AllowedIcon({ className }: IconProps) {
  return <Icon name="allowed" className={className} />;
}

export function RefusedIcon({ className }: IconProps) {
  return <Icon name="refused" className={className} />;
}

export function PersonIcon({ className }: IconProps) {
  return <Icon name="person" className={className} />;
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
