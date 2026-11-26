import { useDeploymentQuery } from "../../../shared/hooks/use-deployment-query";
import { OrganisationName } from "../views/OrganisationName";

/**
 * The organisation's name in the sidebar's footer. While it loads, when the
 * deployment sets none, or when the request fails, the line is left out: the
 * footer isn't the place for an error, and the person's own line still shows.
 */
export function OrganisationSection() {
  const { data: deployment } = useDeploymentQuery();
  if (!deployment?.organisationName) {
    return null;
  }
  return <OrganisationName name={deployment.organisationName} />;
}
