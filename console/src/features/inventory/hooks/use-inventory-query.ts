import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { useAccessQuery } from "../../../shared/hooks/use-access-query";
import { isDemo } from "../../../shared/services/demo/is-demo";
import type { Use } from "../../../shared/services/demo/usage";
import { withUses } from "../utils/uses";

/**
 * The inventory. The demo also has each item's uses, from Audit Trail's records. The
 * product has no such records yet, so it never loads them.
 */
export function useInventoryQuery() {
  const access = useAccessQuery();
  const uses = useQuery({
    // Under "demo", so a change to the demo's records reads it again.
    queryKey: ["demo", "uses", access.dataUpdatedAt],
    queryFn: async (): Promise<Map<string, Use[]>> => {
      if (!access.data) return new Map();
      const { loadUses } = await import("../../../shared/services/demo/usage");
      return loadUses(access.data);
    },
    enabled: isDemo() && access.data !== undefined,
    placeholderData: keepPreviousData,
  });
  const isWaiting = isDemo() && uses.isPending;
  const data = useMemo(
    () =>
      access.data && !isWaiting
        ? {
            items: access.data.items.map((item) => withUses(item, uses.data?.get(item.id))),
            uses: uses.data,
          }
        : undefined,
    [access.data, uses.data, isWaiting],
  );
  return { data, isError: access.isError, refetch: access.refetch };
}
