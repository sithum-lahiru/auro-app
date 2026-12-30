import { Card, Chip, Text } from "../../../shared/components/ui";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { countOf } from "../../../shared/utils/plural";
import { LinkRow } from "./LinkRow";

/** The policies that are on. Each opens its rules. */
export function ActivePoliciesCard({ policies }: { policies: DemoPolicy[] }) {
  return (
    <Card title="Active policies" aside={policies.length}>
      {policies.length === 0 ? (
        <Text as="p" variant="muted">
          No policy is on.
        </Text>
      ) : (
        <ul className="flex flex-col">
          {policies.map(({ id, name, libraryId, rules }) => (
            <LinkRow
              key={id}
              href={`/policies?policy=${id}`}
              aside={<Chip tone="success">On</Chip>}
            >
              <span className="font-medium">
                <Text>{name}</Text>
              </span>
              <Text variant="caption">
                {libraryId ? "Auro library" : "Your own"}, {countOf(rules.length, "rule")}
              </Text>
            </LinkRow>
          ))}
        </ul>
      )}
    </Card>
  );
}
