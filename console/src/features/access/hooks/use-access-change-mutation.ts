import { useMutation, useQueryClient } from "@tanstack/react-query";
import { accessService } from "../services/access-service";
import type { AccessChange } from "../services/access-types";
import { accessKey } from "./use-access-query";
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
