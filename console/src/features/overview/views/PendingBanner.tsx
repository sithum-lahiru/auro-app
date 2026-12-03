import type { Ref } from "react";
import { Button, Card, Text } from "../../../shared/components/ui";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { askedSentence } from "../../../shared/utils/asked";
import { formatExpiresIn, formatTime, refName } from "../../../shared/utils/format";

export type PendingBannerProps = {
  approval: ApprovalSummary;
  onReview: () => void;
  reviewRef?: Ref<HTMLButtonElement>;
  /** The clock reading the expiry counts down from. The clock now, without it. */
  now?: number;
};

/**
 * The oldest pending approval, in the mockup's "needs review" banner: who asked
 * for what, as one sentence, then for whom and when it expires. The title names
 * the actor, so the line under it doesn't. Review opens it in the approval
 * panel, which decides who sees Approve and Deny, so an auditor gets the same
 * banner. The region's name reads right for both.
 */
export function PendingBanner({ approval, onReview, reviewRef, now }: PendingBannerProps) {
  return (
    <section aria-label="Waiting for a decision">
      <Card tone="review">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <p className="font-semibold text-ink">{askedSentence(approval)}</p>
            <Text as="p" variant="caption">
              {approval.onBehalfOf ? `Acting for ${refName(approval.onBehalfOf)}. ` : null}
              <time dateTime={approval.expiresAt} title={formatTime(approval.expiresAt)}>
                {formatExpiresIn(approval.expiresAt, now)}
              </time>
              .
            </Text>
          </div>
          <Button ref={reviewRef} onPress={onReview}>
            Review
          </Button>
        </div>
      </Card>
    </section>
  );
}
