import { countWaiting } from "../services/access-rules";
import { useAccessQuery } from "./use-access-query";
import { useActor } from "./use-actor";

/** How many things on /access wait for the signed-in person. Demo data, like the page. */
export function useWaitingForMe() {
  const { data } = useAccessQuery();
  const { actor } = useActor();
  return data ? countWaiting(data, actor, new Date()) : undefined;
}
