import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Card, Chip } from "../../../shared/components/ui";
import {
  flaggedInteractions,
  liveDecisions,
  microsoftFigures,
} from "../constants/placeholder-rows";
import { CopilotChatNote } from "../views/CopilotChatNote";
import { DecisionTable } from "../views/DecisionTable";
import { MicrosoftTiles } from "../views/MicrosoftTiles";

/**
 * Copilot activity and Copilot Studio's live decisions, as the mockup draws
 * them. Nothing loads, and Add to review is disabled (design.md, decisions 2
 * and 6).
 */
export function MicrosoftScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Microsoft"
        description="Copilot activity read through Microsoft's own APIs, and Copilot Studio agents checked before they act."
        actions={<Chip tone="success">Connected · read-only + live hook</Chip>}
      />
      <MicrosoftTiles figures={microsoftFigures} />
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
        <Card title="Copilot Studio · live decisions" padding="none">
          <DecisionTable
            label="Copilot Studio · live decisions"
            first="Agent and action"
            rows={liveDecisions}
            kind="live"
          />
        </Card>
        <Card title="Microsoft 365 Copilot · flagged after the fact" padding="none">
          <DecisionTable
            label="Microsoft 365 Copilot · flagged after the fact"
            first="Interaction"
            rows={flaggedInteractions}
            kind="flagged"
          />
        </Card>
      </div>
      <CopilotChatNote />
    </div>
  );
}
