import { Card, Text } from "../../../shared/components/ui";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { newestFirst } from "../../../shared/services/demo/trail-records";
import { formatTime } from "../../../shared/utils/format";
import { LinkRow } from "./LinkRow";

/** The last three changes to any policy. Each opens that policy's audit log. */
export function PolicyChangesCard({ policies }: { policies: DemoPolicy[] }) {
  const changes = policies
    .flatMap((policy) => policy.history.map((change) => ({ ...change, policy })))
    .sort(newestFirst)
    .slice(0, 3);
  return (
    <Card title="Latest policy changes">
      <ul className="flex flex-col">
        {changes.map(({ id, what, who, at, policy }) => (
          <LinkRow key={id} href={`/policies?policy=${policy.id}&view=log`}>
            <span className="font-medium">
              <Text>{policy.name}</Text>
            </span>
            <Text>{what}</Text>
            <Text variant="caption">
              {who} on {formatTime(at)}
            </Text>
          </LinkRow>
        ))}
      </ul>
    </Card>
  );
}
