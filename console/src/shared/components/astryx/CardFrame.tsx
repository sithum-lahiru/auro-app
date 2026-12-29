import { Button, type ButtonProps } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import type { ComponentType, ReactNode } from "react";
import { Heading } from "../ui";

export type CardFrameProps = {
  icon: ComponentType<{ className?: string }>;
  title: string;
  description?: string;
  problem?: string;
  /** What's under the white part: a fact on the left, and the actions on the right. */
  footer: ReactNode;
};

/** A white card on a grey one, whose lower edge holds the actions. */
export function CardFrame({ icon, title, description, problem, footer }: CardFrameProps) {
  return (
    <li className="flex flex-col rounded-frame border border-line bg-surface-2 p-1">
      <div className="flex flex-1 flex-col rounded-panel border border-line bg-surface p-4">
        <span className="mb-5 flex size-10 items-center justify-center rounded-md bg-accent-soft text-accent-text">
          <Icon icon={icon} size="sm" color="inherit" />
        </span>
        <Heading level={2} size="lg">
          {title}
        </Heading>
        {/* Two lines tall, so a card doesn't move when its rule loads. */}
        <p className="mt-1 line-clamp-2 min-h-10 text-md text-ink-muted">{description}</p>
        {problem ? (
          <p role="alert" className="mt-2 text-sm text-danger-text">
            {problem}
          </p>
        ) : null}
      </div>
      <div className="flex items-center justify-end gap-2 px-1.5 py-2">{footer}</div>
    </li>
  );
}

/** A card's main action. One width for all, so Add, Added and Build line up. */
export function CardButton(props: Omit<ButtonProps, "variant" | "size" | "className">) {
  return <Button {...props} variant="primary" className="w-24" />;
}
