import { Button } from "@astryxdesign/core/Button";
import { useId } from "react";
import { Heading, RouterLink } from "../../../shared/components/ui";
import { Sunrise } from "./Sunrise";

export type WaitingCardProps = {
  /** Requests sent to this person. */
  toDecide: number;
  /** Agents nobody has reviewed. */
  toReview: number;
};

/** What the signed-in person can act on now. With nothing to do, it isn't there. */
export function WaitingCard({ toDecide, toReview }: WaitingCardProps) {
  const titleId = useId();
  if (toDecide + toReview === 0) return null;
  return (
    <section
      aria-labelledby={titleId}
      className="group/waiting relative isolate flex min-h-30 flex-wrap items-center justify-between gap-x-6 gap-y-4 overflow-hidden rounded-panel bg-dawn px-6 py-5"
    >
      <Sunrise requests={toDecide} agents={toReview} />
      <Heading level={2} size="xl" id={titleId}>
        Waiting for you
      </Heading>
      <div className="flex flex-wrap gap-2">
        {toReview > 0 ? (
          <Button
            as={RouterLink}
            href="/access"
            data-lights="agents"
            label={`Review agents (${toReview})`}
            variant={toDecide > 0 ? "secondary" : "primary"}
            className={toDecide > 0 ? "bg-surface" : undefined}
          />
        ) : null}
        {/* An agent has stopped until someone answers, so this one leads. */}
        {toDecide > 0 ? (
          <Button
            as={RouterLink}
            href="/access?tab=approvals"
            data-lights="requests"
            label={`Review requests (${toDecide})`}
            variant="primary"
          />
        ) : null}
      </div>
    </section>
  );
}
