import type { Ref } from "react";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { useDeploymentQuery } from "../../../shared/hooks/use-deployment-query";

/**
 * The screen's title, with the mockup's line naming the organisation. While
 * it loads, when the deployment sets no name, or when the request fails, the
 * line is left out, and the title still shows.
 */
export type OverviewHeaderSectionProps = {
  /** The title, which takes focus when a decision leaves nothing pending. */
  titleRef?: Ref<HTMLHeadingElement>;
};

export function OverviewHeaderSection({ titleRef }: OverviewHeaderSectionProps) {
  const { data: deployment } = useDeploymentQuery();
  const name = deployment?.organisationName;
  return (
    <PageHeader
      title="Overview"
      titleRef={titleRef}
      description={
        name
          ? `Every AI decision at ${name}, checked against your policies and on the record.`
          : undefined
      }
    />
  );
}
