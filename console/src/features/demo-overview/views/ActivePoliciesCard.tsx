import { Card, Chip, Link, Text } from "../../../shared/components/ui";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { countOf } from "../../../shared/utils/plural";
import { CardRow } from "./CardRow";

/** The policies that are on, each a link to its rules. */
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
            <CardRow key={id} aside={<Chip tone="success">On</Chip>}>
              <Link href={`/policies?policy=${id}`} className="self-start">
                {name}
              </Link>
              <Text variant="caption">
                {libraryId ? "Auro library" : "Your own"}, {countOf(rules.length, "rule")}
              </Text>
            </CardRow>
          ))}
        </ul>
      )}
    </Card>
  );
}
