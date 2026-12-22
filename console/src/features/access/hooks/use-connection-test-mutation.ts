import { useMutation } from "@tanstack/react-query";
import { accessService, type ConnectionTest } from "../services/access-service";

/** Checks an MCP server's connection, and finds its tools. */
export function useConnectionTestMutation() {
  return useMutation({ mutationFn: (test: ConnectionTest) => accessService.testConnection(test) });
}
