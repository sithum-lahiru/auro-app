/**
 * Where `/` sends a signed-in person. An approver with no other role can't read
 * the Overview, so they land on the inbox; everyone else lands on the Overview.
 */
export function landingPath(roles: string[]) {
  return roles.length === 1 && roles[0] === "approver" ? "/approvals" : "/overview";
}
