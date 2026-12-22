import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import {
  AllowedIcon,
  EditIcon,
  EyeIcon,
  RefusedIcon,
} from "../../../shared/components/astryx/icons";
import type { HistoryEntry, HistoryKind } from "../../../shared/services/access/access-types";
import { formatTime } from "../../../shared/utils/format";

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
    <ol className="flex flex-col divide-y divide-line">
      {history.map((entry) => (
        <li key={`${entry.at} ${entry.what}`} className="flex gap-3 py-3 first:pt-0">
          <span className="pt-0.5">
            <Icon {...icons[entry.kind]} size="sm" />
          </span>
          <div className="flex min-w-0 flex-col">
            <Text>
              <Text weight="semibold">{entry.what}</Text> by {entry.who}
            </Text>
            <Text type="supporting" color="secondary">
              {formatTime(entry.at)}
            </Text>
            {entry.why ? <Text>{entry.why}</Text> : null}
          </div>
        </li>
      ))}
    </ol>
  );
}
