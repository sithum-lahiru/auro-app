import { useQuery } from "@tanstack/react-query";
import type { DemoPack, TrailRecord } from "../../../shared/services/demo/trail-types";
import { makePackFiles } from "../services/pack-files";

/** A pack's files. A pack never changes, so they're made once and kept. */
export function usePackFilesQuery(pack: DemoPack, trail: TrailRecord[]) {
  return useQuery({
    queryKey: ["demo-pack-files", pack.id, pack.createdAt],
    queryFn: () => makePackFiles(pack, trail),
    staleTime: Number.POSITIVE_INFINITY,
    retry: false,
  });
}
