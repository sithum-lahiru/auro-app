import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { DiffLines } from "../../../shared/components/astryx/DiffLines";
import { EditIcon } from "../../../shared/components/astryx/icons";
import type { PolicyChange } from "../../../shared/services/demo/policy-types";
import { formatTime } from "../../../shared/utils/format";

/** Every change to a policy, newest first, with what it replaced. */
export function ChangeList({ history }: { history: PolicyChange[] }) {
  return (
    <ol aria-label="Changes, newest first" className="flex flex-col gap-5">
      {history.map(({ id, what, who, at, why, diff }) => (
        <li key={id} className="flex gap-3">
          <span className="flex h-5 items-center">
            <Icon icon={EditIcon} size="xsm" color="secondary" />
          </span>
          <div className="flex min-w-0 flex-1 flex-col">
            <Text>
              <Text weight="semibold">{what}</Text> by {who}
            </Text>
            {why ? <Text>{why}</Text> : null}
            {diff && diff.length > 0 ? (
              <div className="py-1">
                <DiffLines diff={diff} />
              </div>
            ) : null}
            <Text type="supporting" color="secondary">
              {formatTime(at)}
            </Text>
          </div>
        </li>
      ))}
    </ol>
  );
}
