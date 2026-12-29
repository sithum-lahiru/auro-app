import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { DiffLines } from "../../../shared/components/astryx/DiffLines";
import { EditIcon } from "../../../shared/components/astryx/icons";
import type { PolicyChange } from "../../../shared/services/demo/policy-types";
import { formatTime } from "../../../shared/utils/format";

/** Every change to a policy, newest first, with what it replaced. */
export function ChangeList({ history }: { history: PolicyChange[] }) {
  return (
    <ol aria-label="Changes, newest first" className="flex flex-col divide-y divide-line">
      {history.map(({ id, what, who, at, why, diff }) => (
        <li key={id} className="flex gap-3 py-3 first:pt-0">
          <span className="pt-0.5">
            <Icon icon={EditIcon} size="sm" color="secondary" />
          </span>
          <div className="flex min-w-0 flex-1 flex-col gap-1">
            <Text>
              <Text weight="semibold">{what}</Text> by {who}
            </Text>
            <Text type="supporting" color="secondary">
              {formatTime(at)}
            </Text>
            {why ? <Text>{why}</Text> : null}
            {diff && diff.length > 0 ? <DiffLines diff={diff} /> : null}
          </div>
        </li>
      ))}
    </ol>
  );
}
