import type { PropsWithChildren } from "react";
import { AccessSection } from "../sections/AccessSection";
import { CurrentUserSection } from "../sections/CurrentUserSection";
import { ScreenNavSection } from "../sections/ScreenNavSection";
import { Brand } from "../views/Brand";

export type SessionFrameProps = PropsWithChildren<{ currentPath: string }>;

/**
 * The frame around every screen: the sidebar, with the screens, and the
 * signed-in person in its footer, and the screen beside it on a rounded panel.
 * The sidebar has no surface of its own: the ground's aurora shows behind it.
 * The page scrolls, and the sidebar and the aurora stay in place.
 */
export function SessionFrame(props: SessionFrameProps) {
  return (
    <div className="grid min-h-dvh grid-cols-[256px_minmax(0,1fr)] bg-ground bg-aurora bg-fixed p-2 text-ink">
      <div>
        <div className="sticky top-2 flex h-[calc(100dvh-1rem)] flex-col overflow-y-auto pt-4 pr-3 pb-3 pl-1">
          <Brand />
          <ScreenNavSection currentPath={props.currentPath} />
          <div className="mt-auto pt-3">
            <CurrentUserSection />
          </div>
        </div>
      </div>
      <main className="rounded-panel border border-line bg-canvas px-8 py-8 xl:px-15">
        <AccessSection>{props.children}</AccessSection>
      </main>
    </div>
  );
}
