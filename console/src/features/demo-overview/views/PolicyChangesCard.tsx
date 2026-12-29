import { Card, Link, Text } from "../../../shared/components/ui";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { newestFirst } from "../../../shared/services/demo/trail-records";
import { formatTime } from "../../../shared/utils/format";
import { CardRow } from "./CardRow";

/** The last three changes to any policy, each a link to its audit log. */
export function PolicyChangesCard({ policies }: { policies: DemoPolicy[] }) {
  const changes = policies
    .flatMap((policy) => policy.history.map((change) => ({ ...change, policy })))
    .sort(newestFirst)
    .slice(0, 3);
  return (
    <Card title="Latest policy changes">
      <ul className="flex flex-col">
        {changes.map(({ id, what, who, at, policy }) => (
          <CardRow key={id}>
            <Link href={`/policies?policy=${policy.id}&view=log`} className="self-start">
              {policy.name}
            </Link>
            <Text>{what}</Text>
            <Text variant="caption">
              {who}, {formatTime(at)}
            </Text>
          </CardRow>
        ))}
      </ul>
    </Card>
  );
}
