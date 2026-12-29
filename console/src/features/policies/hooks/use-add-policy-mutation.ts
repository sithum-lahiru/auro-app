import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { isDemo } from "../../../shared/services/demo/is-demo";
import { addPolicyInDemo } from "../services/demo-add";

/** Whether to offer Add: only in the demo, and only to an admin. */
export function useCanAddPolicy() {
  const { data: me } = useMeQuery();
  return isDemo() && me?.roles.includes("admin") === true;
}

/** Adds a library policy, then reads everything again, since the Overview counts policies too. */
export function useAddPolicyMutation() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: addPolicyInDemo,
    // Waits for the list, so the card goes from adding straight to Added.
    onSuccess: () => client.invalidateQueries(),
  });
}
