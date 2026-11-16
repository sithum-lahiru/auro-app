import type { PropsWithChildren } from "react";
import { AccessSection } from "../sections/AccessSection";
import { CurrentUserSection } from "../sections/CurrentUserSection";
import { ScreenNavSection } from "../sections/ScreenNavSection";

export type SessionFrameProps = PropsWithChildren<{ currentPath: string }>;

/**
 * The frame around every screen: a header with the links to the screens and
 * the signed-in person, and the screen below it. The full sidebar arrives with
 * U-001.
 */
export function SessionFrame(props: SessionFrameProps) {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex items-center justify-between border-b border-line bg-surface px-6 py-3">
        <div className="flex items-center gap-6">
          <span className="font-semibold text-ink">Auro</span>
          <ScreenNavSection currentPath={props.currentPath} />
        </div>
        <CurrentUserSection />
      </header>
      <main className="flex-1 px-6 py-8">
        <AccessSection>{props.children}</AccessSection>
      </main>
    </div>
  );
}
