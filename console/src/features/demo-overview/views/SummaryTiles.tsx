import { RouterLink, Text, type TextTone } from "../../../shared/components/ui";
import { countOf } from "../../../shared/utils/plural";
import type { OverviewSummary } from "../utils/summary";
import { LeadChevron } from "./LeadChevron";

type TileProps = {
  label: string;
  value: number;
  detail: string;
  tone?: TextTone;
  /** Where the number comes from. */
  href: string;
};

function Tile({ label, value, detail, tone, href }: TileProps) {
  return (
    <li>
      <RouterLink
        href={href}
        className="group/lead flex h-full flex-col gap-1 rounded-panel border border-line bg-surface px-4.5 py-4 transition-colors duration-200 outline-none hover:border-control-line focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2"
      >
        <Text variant="number" tone={tone}>
          {value.toLocaleString("en")}
        </Text>
        <Text>{label}</Text>
        <span className="flex flex-1 justify-between gap-1">
          <Text variant="caption">{detail}</Text>
          {/* In the card's bottom corner. */}
          <span className="self-end">
            <LeadChevron />
          </span>
        </span>
      </RouterLink>
    </li>
  );
}

/** The four numbers along the top. Each opens the page that lists what it counts. */
export function SummaryTiles({ summary }: { summary: OverviewSummary }) {
  const { today } = summary;
  return (
    <ul aria-label="Today in numbers" className="grid grid-cols-2 gap-5 @3xl:grid-cols-4">
      <Tile
        label="In use"
        value={summary.agents + summary.servers}
        detail={`${countOf(summary.agents, "agent")}, ${countOf(summary.servers, "MCP server")}`}
        href="/agents"
      />
      <Tile
        label="Blocked"
        value={summary.blockedItems}
        tone={summary.blockedItems > 0 ? "danger" : "plain"}
        detail={`${countOf(today.blocked, "action")} blocked today`}
        href="/agents?status=blocked"
      />
      <Tile
        label="Waiting for a person"
        value={summary.waiting}
        tone={summary.waiting > 0 ? "brand" : "plain"}
        detail={summary.oldest ? `Oldest ${summary.oldest}` : "Nothing waiting"}
        href="/access?tab=approvals"
      />
      <Tile
        label="AI decisions today"
        value={today.all}
        detail={`${today.blocked} blocked, ${today.flagged} flagged, ${today.pending} sent for approval`}
        href="/decisions"
      />
    </ul>
  );
}
