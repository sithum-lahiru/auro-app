import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import type { HistoryEntry, HistoryKind } from "../../services/access/access-types";
import { formatTime } from "../../utils/format";
import { AllowedIcon, EditIcon, EyeIcon, RefusedIcon } from "./icons";

const icons = {
  seen: { icon: EyeIcon, color: "secondary" },
  allowed: { icon: AllowedIcon, color: "success" },
  refused: { icon: RefusedIcon, color: "error" },
  changed: { icon: EditIcon, color: "secondary" },
  waiting: { icon: "clock", color: "secondary" },
} as const satisfies Record<HistoryKind, object>;

/** What happened to an item or request, newest first. */
export function HistoryList({ history }: { history: HistoryEntry[] }) {
  if (history.length === 0) {
    return (
      <Text as="p" color="secondary">
        This was here before Auro kept an audit log. New changes will show.
      </Text>
    );
  }
  return (
    <ol className="flex flex-col gap-5">
      {history.map((entry) => (
        <li key={`${entry.at} ${entry.what}`} className="flex gap-3">
          <span className="flex h-5 items-center">
            <Icon {...icons[entry.kind]} size="xsm" />
          </span>
          <div className="flex min-w-0 flex-col">
            <Text>
              <Text weight="semibold">{entry.what}</Text> by {entry.who}
            </Text>
            {entry.why ? <Text>{entry.why}</Text> : null}
            <Text type="supporting" color="secondary">
              {formatTime(entry.at)}
            </Text>
          </div>
        </li>
      ))}
    </ol>
  );
}
