/**
 * Where `/` sends a signed-in person. An approver with no other role can't read
 * decisions, so they land on the inbox; everyone else lands on decisions.
 */
export function landingPath(roles: string[]) {
  return roles.length === 1 && roles[0] === "approver" ? "/approvals" : "/decisions";
}
