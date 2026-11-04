import type { PropsWithChildren } from "react";
import { AccessSection } from "../sections/AccessSection";
import { CurrentUserSection } from "../sections/CurrentUserSection";

export type SessionFrameProps = PropsWithChildren;

/**
 * The frame around every screen: a header with the signed-in person, and the
 * screen below it. The full sidebar and navigation arrive with U-001.
 */
export function SessionFrame(props: SessionFrameProps) {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex items-center justify-between border-b border-line bg-surface px-6 py-3">
        <span className="font-semibold text-ink">Auro</span>
        <CurrentUserSection />
      </header>
      <main className="flex-1 px-6 py-8">
        <AccessSection>{props.children}</AccessSection>
      </main>
    </div>
  );
}
