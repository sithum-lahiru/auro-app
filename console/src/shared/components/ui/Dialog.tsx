import type { PropsWithChildren } from "react";
import { Dialog as AriaDialog, Heading, Modal, ModalOverlay } from "react-aria-components";
import { cx } from "./class-names";

/**
 * A modal, for a step that needs an answer before the screen goes on, such as
 * confirming a decision. React Aria traps focus inside it, closes it on Escape,
 * and returns focus to what had it before it opened. Clicking outside doesn't
 * close it, so a half-typed note isn't lost. The caller passes the body and its
 * buttons as children.
 */
export type DialogProps = PropsWithChildren<{
  title: string;
  isOpen: boolean;
  onClose: () => void;
  className?: string;
}>;

export function Dialog({ title, isOpen, onClose, className, children }: DialogProps) {
  return (
    <ModalOverlay
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      className="fixed inset-0 z-10 flex items-center justify-center bg-scrim p-4"
    >
      <Modal
        className={cx(
          "w-full max-w-md rounded-panel border border-line bg-surface shadow-(--shadow-md)",
          className,
        )}
      >
        <AriaDialog className="flex flex-col gap-4 p-4 outline-none">
          <Heading slot="title" className="text-base font-semibold text-ink">
            {title}
          </Heading>
          {children}
        </AriaDialog>
      </Modal>
    </ModalOverlay>
  );
}
