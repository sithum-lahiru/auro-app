import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { type DemoService, demoService } from "../services/demo/demo-service";
import { trailOf } from "../services/demo/trail";
import { useAccessQuery } from "./use-access-query";
import { useMeQuery } from "./use-me-query";

const demoKey = ["demo"] as const;

/** What only the demo has: policies that can be written, packs, and what AI did. */
export function useDemoQuery() {
  return useQuery({
    queryKey: demoKey,
    queryFn: () => demoService().load(),
    // Asks again while a pack is being made, to see it finish.
    refetchInterval: ({ state }) =>
      state.data?.packs.some((pack) => pack.status === "building") ? 500 : false,
  });
}

/** Every record, with the policies, the packs and Access Control's items they came from. */
export function useTrailQuery() {
  const demo = useDemoQuery();
  const access = useAccessQuery();
  const data = useMemo(
    () =>
      demo.data && access.data
        ? { ...demo.data, access: access.data, trail: trailOf(demo.data, access.data) }
        : undefined,
    [demo.data, access.data],
  );
  return {
    data,
    isError: demo.isError || access.isError,
    refetch: () => Promise.all([demo.refetch(), access.refetch()]),
  };
}

/** Changes the demo's records as the signed-in person, then reads them again. */
export function useDemoMutation<Input, Output = void>(
  change: (service: DemoService, input: Input, who: string) => Promise<Output>,
) {
  const client = useQueryClient();
  const { data: me } = useMeQuery();
  return useMutation({
    mutationFn: (input: Input) => change(demoService(), input, me?.displayName ?? "Someone"),
    onSuccess: () => client.invalidateQueries({ queryKey: demoKey }),
  });
}

/** Whether the signed-in person can change things, which takes an admin. */
export function useIsAdmin() {
  const { data: me } = useMeQuery();
  return me?.roles.includes("admin") === true;
}
