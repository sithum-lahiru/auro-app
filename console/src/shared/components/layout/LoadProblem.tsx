import { Button } from "../ui";
import { EmptyState, type EmptyStateVariant } from "./EmptyState";

export type LoadProblemProps = {
  /** The Problem's title, when the API sent one. */
  title?: string;
  denied: boolean;
  /** The record isn't there. A retry gets the same answer, so none is offered. */
  notFound?: boolean;
  onRetry: () => void;
  /** `bare` inside a table row or a card, which already draw a panel. */
  variant?: EmptyStateVariant;
};

/**
 * The denied, not-found and error branches of a Section. Each shows the API's
 * own words, and none shows a status code. Retrying a refusal or a missing
 * record won't help, so only the error branch offers it.
 */
export function LoadProblem({ title, denied, notFound, onRetry, variant }: LoadProblemProps) {
  if (denied) {
    return (
      <EmptyState
        variant={variant}
        title={title ?? "You can't see this"}
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  if (notFound) {
    return (
      <EmptyState
        variant={variant}
        title={title ?? "This isn't here"}
        description="It may be from another environment, or the link is wrong."
      />
    );
  }
  return (
    <EmptyState
      variant={variant}
      title={title ?? "This didn't load"}
      description="Auro couldn't get an answer. Try again in a minute."
      action={<Button onPress={onRetry}>Try again</Button>}
    />
  );
}
