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
    title: "Can't reach the server",
    help: "Check the address, and that Auro's network is allowed to call it.",
  },
  slow: {
    label: "Takes too long",
    title: "The server took too long",
    help: "Try again. If it keeps happening, ask whoever runs the server.",
  },
  certificate: {
    label: "Certificate not valid",
    title: "The certificate isn't valid",
    help: "Auro can't be sure this is the right server. Ask whoever runs it to fix the certificate.",
  },
  key: {
    label: "Wrong key",
    title: "The sign-in was refused",
    help: "Check the API key and the header name, then connect again.",
  },
  oauth: {
    label: "Each person must sign in",
    title: "This sign-in isn't supported yet",
    help: "The server wants each person to sign in. Auro can only use one API key, or no sign-in.",
  },
  notMcp: {
    label: "Not an MCP server",
    title: "This isn't an MCP server",
    help: "Something else answers at this address. The right one often ends in /mcp.",
  },
  noTools: {
    label: "Has no tools",
    title: "No tools found",
    help: "Auro connected, but this server has no tools to give agents. Ask whoever runs it to add some.",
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
      if (pretend) {
        const { title, help } = connectionProblems[pretend];
        throw new AccessError(title, help);
      }
      const server = state.items.find((item) => item.id === editing);
      return server?.connection?.tools.map(({ name }) => ({ name })) ?? foundOnNewServer;
    },
  };
}

export const accessService = createAccessService({ delayMs: 350 });
