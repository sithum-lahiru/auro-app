/** Why a change was refused: a short title, and what the person can do about it. */
export type Refusal = { title: string; help: string };

/** A change that was refused. Its message is the title. */
export class RefusedError extends Error {
  override name = "RefusedError";
  readonly help: string;

  constructor(title: string, help: string) {
    super(title);
    this.help = help;
  }
}

/** What to show for an error. One nobody expected gets general advice, not its own text. */
export function refusalOf(error: Error | null): Refusal | undefined {
  if (!error) return undefined;
  if (error instanceof RefusedError) return { title: error.message, help: error.help };
  return { title: "Something went wrong", help: "Nothing was saved. Try again in a moment." };
}
