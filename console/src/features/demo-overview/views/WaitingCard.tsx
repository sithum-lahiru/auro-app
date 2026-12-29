import { Card, Link, Text } from "../../../shared/components/ui";
import { countOf } from "../../../shared/utils/plural";
import { CardRow } from "./CardRow";

export type WaitingCardProps = {
  /** Requests sent to this person. */
  toDecide: number;
  /** Agents nobody has reviewed. */
  toReview: number;
};

/** What the signed-in person can act on now. */
export function WaitingCard({ toDecide, toReview }: WaitingCardProps) {
  return (
    <Card title="Waiting for you">
      {toDecide + toReview === 0 ? (
        <Text as="p" variant="muted">
          Nothing is waiting for you.
        </Text>
      ) : (
        <ul className="flex flex-col">
          {toDecide > 0 ? (
            <CardRow aside={<Link href="/access?tab=approvals">Review requests</Link>}>
              <Text>{countOf(toDecide, "request")} to approve or deny</Text>
              <Text variant="caption">An agent asked to do something a policy sends to you</Text>
            </CardRow>
          ) : null}
          {toReview > 0 ? (
            <CardRow aside={<Link href="/access">Review agents</Link>}>
              <Text>{countOf(toReview, "agent")} to review</Text>
              <Text variant="caption">Auro found them, and nobody has approved them yet</Text>
            </CardRow>
          ) : null}
        </ul>
      )}
    </Card>
  );
}
