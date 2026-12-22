import type { PropsWithChildren } from "react";
import { useSideMenu } from "../hooks/use-side-menu";
import { AccessSection } from "../sections/AccessSection";
import { CurrentUserSection } from "../sections/CurrentUserSection";
import { ScreenNavSection } from "../sections/ScreenNavSection";
import { Brand } from "../views/Brand";

export type SessionFrameProps = PropsWithChildren<{ currentPath: string }>;

/**
 * The frame around every screen: the sidebar, with the screens, and the
 * signed-in person in its footer, and the screen beside it on a rounded panel.
 * The sidebar has no surface of its own: the ground's aurora shows behind it.
 * The sidebar collapses to its icons, and the screen takes the width it gives up.
 * The page scrolls, and the sidebar and the aurora stay in place.
 */
export function SessionFrame(props: SessionFrameProps) {
  const { isCollapsed, toggle } = useSideMenu();
  return (
    <div
      className={`grid min-h-dvh bg-ground bg-aurora bg-fixed p-2 text-ink transition-[grid-template-columns] duration-200 ease-out ${isCollapsed ? "grid-cols-[60px_minmax(0,1fr)]" : "grid-cols-[256px_minmax(0,1fr)]"}`}
    >
      <div>
        <div className="group/side sticky top-2 flex h-[calc(100dvh-1rem)] flex-col overflow-x-hidden overflow-y-auto pt-4 pr-3 pb-3 pl-1 whitespace-nowrap">
          <Brand isCollapsed={isCollapsed} onToggle={toggle} />
          <ScreenNavSection currentPath={props.currentPath} isCollapsed={isCollapsed} />
          <div className="mt-auto pt-3">
            <CurrentUserSection isCollapsed={isCollapsed} />
          </div>
        </div>
      </div>
      <main className="rounded-panel border border-line bg-canvas px-8 py-8 xl:px-12">
        <AccessSection>{props.children}</AccessSection>
      </main>
    </div>
  );
}
