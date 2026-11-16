import { Link } from "../../../shared/components/ui";
import type { Screen } from "../constants/screens";

export type ScreenNavProps = { screens: Screen[]; currentPath: string };

export function ScreenNav({ screens, currentPath }: ScreenNavProps) {
  return (
    <nav aria-label="Screens" className="flex items-center gap-2">
      {screens.map((screen) => (
        <Link
          key={screen.href}
          href={screen.href}
          variant="nav"
          isCurrent={currentPath === screen.href}
        >
          {screen.label}
        </Link>
      ))}
    </nav>
  );
}
