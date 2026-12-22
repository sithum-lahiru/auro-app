import type { PropsWithChildren } from "react";
import { AccessSection } from "../sections/AccessSection";
import { CurrentUserSection } from "../sections/CurrentUserSection";
import { OrganisationSection } from "../sections/OrganisationSection";
import { ScreenNavSection } from "../sections/ScreenNavSection";
import { Brand } from "../views/Brand";

export type SessionFrameProps = PropsWithChildren<{
  currentPath: string;
  /** How many things wait for this person, for the sidebar. */
  waiting?: number;
}>;

/**
 * The frame around every screen: the sidebar, with the screens, and the
 * organisation and the signed-in person in its footer, and the screen beside
 * it, both on one rounded panel. The page scrolls, and the sidebar stays in view.
 */
export function SessionFrame(props: SessionFrameProps) {
  return (
    <div className="min-h-dvh bg-ground p-2">
      <div className="grid min-h-[calc(100dvh-1rem)] grid-cols-[256px_minmax(0,1fr)] rounded-panel border border-line bg-canvas">
        <div className="rounded-l-panel border-r border-line bg-sidebar text-ink">
          <div className="sticky top-2 flex h-[calc(100dvh-1.125rem)] flex-col overflow-y-auto px-3 pt-4 pb-3">
            <Brand />
            <ScreenNavSection currentPath={props.currentPath} waiting={props.waiting} />
            <div className="mt-auto flex flex-col gap-2 border-t border-line px-2.5 pt-3">
              <OrganisationSection />
              <CurrentUserSection />
            </div>
          </div>
        </div>
        <main className="px-8 py-8">
          <AccessSection>{props.children}</AccessSection>
        </main>
      </div>
    </div>
  );
}
