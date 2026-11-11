import type { PropsWithChildren } from "react";
import { RouterProvider } from "react-aria-components";

/**
 * Hands the app's router to every React Aria link inside it, keeping React Aria
 * in ui/ (ADR-016). Only a Page may use the router, so a Page wires it (ADR-017).
 */
export type RouterBridgeProps = PropsWithChildren<{
  navigate: (href: string) => void;
  useHref?: (href: string) => string;
}>;

export function RouterBridge({ navigate, useHref, children }: RouterBridgeProps) {
  return (
    <RouterProvider navigate={(href) => navigate(href)} useHref={useHref}>
      {children}
    </RouterProvider>
  );
}
