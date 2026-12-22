import { useQuery } from "@tanstack/react-query";
import { accessService } from "../services/access/access-service";

export const accessKey = ["access"] as const;

/** Every agent, MCP server and request on the page. Demo data, so one query holds it all. */
export function useAccessQuery() {
  return useQuery({ queryKey: accessKey, queryFn: () => accessService.load() });
}
