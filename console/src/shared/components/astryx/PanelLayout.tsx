import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { DrawerHeader } from "@astryxdesign/core/Drawer";
import { Layout, LayoutContent, LayoutFooter } from "@astryxdesign/core/Layout";
import { Text } from "@astryxdesign/core/Text";
import type { ReactNode } from "react";
import type { Refusal } from "../../utils/refusal";

export type PanelNotice = {
  status: "info" | "success" | "warning" | "error";
  title: string;
  description?: string;
  /** To have a screen reader say it at once. */
  role?: "alert";
};

export type PanelLayoutProps = {
  title: string;
  /** Its status, as a Chip, just before the close button. */
  badge?: ReactNode;
  onClose: () => void;
  /** Goes back a step, from a Back button to the left of the other actions. */
  onBack?: () => void;
  /** While something is being saved. */
  isBackDisabled?: boolean;
  /** What its status means, in a plain strip under the header, with what can change it at the right end. */
  about?: { text: string; action?: ReactNode };
  /** What just worked, or what to know first. They stay in view, under the header. */
  notices?: (PanelNotice | undefined)[];
  /** What the choices so far will do. Above the actions, so it doesn't move what's being ticked. */
  caution?: Omit<PanelNotice, "status" | "role">;
  /** Why the last change was refused. It stays in view, above the actions. */
  error?: Refusal;
  /** The actions, with the main one last, so it's at the right end. */
  footer?: ReactNode;
  /** Absent when a notice says it all. */
  children?: ReactNode;
};

/** The side panel's frame: a header that stays, a body that scrolls, and actions that stay. */
export function PanelLayout(props: PanelLayoutProps) {
  return (
    <Layout
      header={
        <>
          <DrawerHeader
            title={props.title}
            endContent={props.badge}
            onOpenChange={() => props.onClose()}
            hasDivider
          />
          {props.about ? (
            <div className="flex min-h-14 items-center gap-3 bg-ground px-6 py-3">
              <Text className="min-w-0 flex-1">{props.about.text}</Text>
              {props.about.action}
            </div>
          ) : null}
          {props.notices?.map((notice) =>
            notice ? <Banner key={notice.title} container="section" {...notice} /> : null,
          )}
        </>
      }
      content={
        // 24px on every side, as at the header's and footer's sides.
        <LayoutContent padding={6}>
          <div className="flex flex-col gap-5">{props.children}</div>
        </LayoutContent>
      }
      footer={
        props.error || props.caution || props.onBack || props.footer ? (
          <>
            {props.caution ? (
              <div role="status">
                <Banner container="section" status="warning" {...props.caution} />
              </div>
            ) : null}
            {props.error ? (
              <div role="alert">
                <Banner
                  container="section"
                  status="error"
                  title={props.error.title}
                  description={props.error.help}
                />
              </div>
            ) : null}
            {props.onBack || props.footer ? (
              <LayoutFooter hasDivider>
                <div className="flex flex-wrap justify-end gap-2">
                  {props.onBack ? (
                    <Button label="Back" isDisabled={props.isBackDisabled} onClick={props.onBack} />
                  ) : null}
                  {props.footer}
                </div>
              </LayoutFooter>
            ) : null}
          </>
        ) : undefined
      }
    />
  );
}
