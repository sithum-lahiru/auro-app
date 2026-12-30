import { Button } from "@astryxdesign/core/Button";
import { Drawer } from "@astryxdesign/core/Drawer";
import { Heading } from "@astryxdesign/core/Heading";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { Chip } from "../../../shared/components/ui";
import { useDemoQuery, useIsAdmin } from "../../../shared/hooks/use-demo-query";
import { emptySettings, library } from "../../../shared/services/demo/policy-library";
import { whoText } from "../../../shared/services/demo/policy-rules";
import { settingLabels } from "../constants/choices";
import { RuleList } from "../views/RuleList";

export type LibraryPanelSectionProps = {
  libraryId?: string;
  onClose: () => void;
  onBuild: (id: string) => void;
};

/** A library policy, before it's added. */
export function LibraryPanelSection({ libraryId, onClose, onBuild }: LibraryPanelSectionProps) {
  const { data } = useDemoQuery();
  const isAdmin = useIsAdmin();
  const open = library.find((one) => one.id === libraryId);
  // The last one stays while the panel slides out, so it doesn't empty first.
  const [shown, setShown] = useState(open);
  if (open && open !== shown) setShown(open);
  const isAdded = data?.policies.some((policy) => policy.libraryId === shown?.id);
  return (
    <Drawer
      isOpen={open !== undefined}
      onOpenChange={(isOpen) => {
        if (!isOpen) onClose();
      }}
      label="Library policy"
      width={620}
    >
      {shown ? (
        <PanelLayout
          title={shown.name}
          badge={<Chip>Auro library</Chip>}
          onClose={onClose}
          notices={[
            isAdded
              ? { status: "info", title: "This is one of your policies already." }
              : undefined,
          ]}
          footer={
            isAdmin && data && !isAdded ? (
              <Button label="Add this policy" variant="primary" onClick={() => onBuild(shown.id)} />
            ) : undefined
          }
        >
          <Text as="p">{shown.purpose}</Text>
          <Text as="p" color="secondary">
            Applies to {whoText({ scope: shown.scope, agents: [] })}.
            {shown.needs.length > 0
              ? ` Asks for ${shown.needs.map((need) => settingLabels[need].short).join(", ")}.`
              : ""}
          </Text>
          <section className="flex flex-col gap-3">
            <Heading level={3}>Rules</Heading>
            <RuleList
              policy={{ scope: shown.scope, agents: [], rules: shown.rules(emptySettings) }}
            />
          </section>
        </PanelLayout>
      ) : null}
    </Drawer>
  );
}
