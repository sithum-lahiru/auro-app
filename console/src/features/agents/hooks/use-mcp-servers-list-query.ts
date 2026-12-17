import { useMcpServersListInfinite } from "../../../shared/api/client";

/** The MCP servers, a page at a time. The cursor never leaves this hook (ADR-030). */
export function useMcpServersListQuery() {
  return useMcpServersListInfinite(undefined, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
