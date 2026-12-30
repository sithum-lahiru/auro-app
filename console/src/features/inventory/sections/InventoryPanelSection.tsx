import { Drawer } from "@astryxdesign/core/Drawer";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { useInventoryQuery } from "../hooks/use-inventory-query";
import { InventoryPanel } from "../views/InventoryPanel";

export type InventoryPanelSectionProps = {
  /** The open item, or none. */
  openId?: string;
  onClose: () => void;
  onOpenAccess: (id: string) => void;
};

/** The open item, in the side panel. */
export function InventoryPanelSection(props: InventoryPanelSectionProps) {
  const { openId, onClose } = props;
  const { data } = useInventoryQuery();
  // The last item stays while the panel slides out, so it doesn't empty first.
  const [shown, setShown] = useState(openId);
  if (openId && openId !== shown) setShown(openId);
  const item = data?.items.find((one) => one.id === shown);
  return (
    <Drawer
      isOpen={openId !== undefined && data !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Inventory details"
      width={620}
    >
      {item && data ? (
        <InventoryPanel
          // So another item starts on its own details, and its own first week of use.
          key={item.id}
          item={item}
          items={data.items}
          uses={data.uses?.get(item.id)}
          onClose={onClose}
          onOpenAccess={() => props.onOpenAccess(item.id)}
        />
      ) : shown ? (
        <PanelLayout title="Not found" onClose={onClose}>
          <EmptyState title="Nothing in the inventory has this address" />
        </PanelLayout>
      ) : null}
    </Drawer>
  );
}
