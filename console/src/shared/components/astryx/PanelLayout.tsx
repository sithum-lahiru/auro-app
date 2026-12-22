import { Banner } from "@astryxdesign/core/Banner";
import { DrawerHeader } from "@astryxdesign/core/Drawer";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { Layout, LayoutContent, LayoutFooter } from "@astryxdesign/core/Layout";
import type { ReactNode } from "react";

export type PanelLayoutProps = {
  title: string;
  subtitle?: ReactNode;
  onClose: () => void;
  onBack?: () => void;
  /** Why the last change was refused. */
  error?: string;
  footer?: ReactNode;
  children: ReactNode;
};

/** The side panel's frame: a header that stays, a body that scrolls, and actions that stay. */
export function PanelLayout(props: PanelLayoutProps) {
  return (
    <Layout
      header={
        <DrawerHeader
          title={props.title}
          subtitle={props.subtitle}
          onOpenChange={() => props.onClose()}
          startContent={
            props.onBack ? (
              <IconButton
                label="Back"
                variant="ghost"
                icon={<Icon icon="chevronLeft" />}
                onClick={props.onBack}
              />
            ) : undefined
          }
          hasDivider
        />
      }
      content={
        <LayoutContent>
          <div className="flex flex-col gap-5">
            {props.error ? (
              <div role="alert">
                <Banner status="error" title={props.error} description="Nothing was saved." />
              </div>
            ) : null}
            {props.children}
          </div>
        </LayoutContent>
      }
      footer={
        props.footer ? (
          <LayoutFooter hasDivider>
            <div className="flex flex-wrap justify-end gap-2">{props.footer}</div>
          </LayoutFooter>
        ) : undefined
      }
    />
  );
}
