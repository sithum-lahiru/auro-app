import { Button } from "@astryxdesign/core/Button";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import { Text } from "@astryxdesign/core/Text";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";

export type ExportPanelProps = {
  name: string;
  text: string;
  onBack: () => void;
  onClose: () => void;
  onDownload: () => void;
};

/** A policy as a file, shown before it's saved. */
export function ExportPanel({ name, text, onBack, onClose, onDownload }: ExportPanelProps) {
  return (
    <PanelLayout
      title={`Export ${name}`}
      onBack={onBack}
      onClose={onClose}
      footer={<Button label="Download" variant="primary" onClick={onDownload} />}
    >
      <Text as="p">
        Anyone can read this file. Another Auro can also add it as a policy. It holds no personal
        information and no history.
      </Text>
      <CodeBlock code={text} hasLanguageLabel={false} isWrapped width="100%" />
    </PanelLayout>
  );
}
