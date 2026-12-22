import { applyChange, checkAddress } from "./access-rules";
import {
  type AccessChange,
  AccessError,
  type AccessState,
  type Actor,
  type ServerDraft,
} from "./access-types";
import { demoState } from "./demo-data";

/** The ways a demo connection test can go wrong. Nothing is really called. */
export const connectionProblems = {
  unreachable: {
    label: "Nothing answers",
    message:
      "Auro can't reach this address. Check it, and check that Auro's network is allowed to call it.",
  },
  slow: {
    label: "Takes too long",
    message: "The server took too long to answer. Try again, or check with whoever runs it.",
  },
  certificate: {
    label: "Certificate not valid",
    message: "This server's certificate isn't valid, so Auro won't connect to it.",
  },
  key: {
    label: "Wrong key",
    message: "The server refused the sign-in. Check the API key and the header name.",
  },
  oauth: {
    label: "Each person must sign in",
    message: "This server needs people to sign in one by one. Auro can't connect to that kind yet.",
  },
  notMcp: {
    label: "Not an MCP server",
    message:
      "Something answers at this address, but it isn't an MCP server. The address often ends in /mcp.",
  },
  noTools: {
    label: "Has no tools",
    message: "Connected, but the server offers no tools, so there is nothing to allow.",
  },
} as const;
export type ConnectionProblem = keyof typeof connectionProblems;

export type FoundTool = { name: string; about?: string };

export type ConnectionTest = {
  draft: ServerDraft;
  /** The server being edited, or none for a new one. */
  editing?: string;
  /** The problem the demo should pretend to have. */
  pretend?: ConnectionProblem;
};

const foundOnNewServer: FoundTool[] = [
  { name: "Search documents", about: "Finds policy documents by words or number" },
  { name: "Read a document", about: "Opens one document" },
  { name: "Share a document", about: "Sends a document to someone" },
];

/**
 * The page's data, kept in memory. It stands in for API endpoints that don't
 * exist yet: replace this file with the generated client and the hooks above it
 * stay as they are. A reload starts it again.
 */
export function createAccessService({ initial = demoState(), delayMs = 0 } = {}) {
  let state: AccessState = initial;
  const wait = () => new Promise<void>((resolve) => setTimeout(resolve, delayMs));

  return {
    async load() {
      await wait();
      return state;
    },

    async change(change: AccessChange, actor: Actor) {
      await wait();
      state = applyChange(state, change, actor, new Date());
      return state;
    },

    /** Pretends to connect, and returns the tools the server offers. */
    async testConnection({ draft, editing, pretend }: ConnectionTest): Promise<FoundTool[]> {
      checkAddress(state.items, draft, editing);
      await wait();
      if (pretend) throw new AccessError(connectionProblems[pretend].message);
      const server = state.items.find((item) => item.id === editing);
      return server?.connection?.tools.map(({ name }) => ({ name })) ?? foundOnNewServer;
    },
  };
}

export const accessService = createAccessService({ delayMs: 350 });
