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
 * it. The sidebar stays in view as the screen scrolls.
 */
export function SessionFrame(props: SessionFrameProps) {
  return (
    <div className="grid min-h-dvh grid-cols-[232px_minmax(0,1fr)]">
      <div className="sticky top-0 flex h-dvh flex-col overflow-y-auto border-r border-line bg-canvas px-2.5 py-4 text-ink">
        <Brand />
        <ScreenNavSection currentPath={props.currentPath} waiting={props.waiting} />
        <div className="mt-auto flex flex-col gap-3 border-t border-line px-2.5 pt-3">
          <OrganisationSection />
          <CurrentUserSection />
        </div>
      </div>
      <main className="px-7.5 py-6.5">
        <AccessSection>{props.children}</AccessSection>
      </main>
    </div>
  );
}
