import { useMutation, useQueryClient } from "@tanstack/react-query";
import { accessKey } from "../../../shared/hooks/use-access-query";
import { accessService } from "../../../shared/services/access/access-service";
import type { AccessChange } from "../../../shared/services/access/access-types";
import { useActor } from "./use-actor";

/** Makes one change as the signed-in person, and puts the answer on the page. */
export function useAccessChangeMutation() {
  const client = useQueryClient();
  const { actor } = useActor();
  return useMutation({
    mutationFn: (change: AccessChange) => accessService.change(change, actor),
    onSuccess: (state) => client.setQueryData(accessKey, state),
  });
}
