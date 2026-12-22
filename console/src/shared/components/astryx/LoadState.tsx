import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Spinner } from "@astryxdesign/core/Spinner";

export type LoadStateProps = {
  /** What's loading, such as "access". */
  what: string;
  isError: boolean;
  onRetry: () => void;
};

/** What a list shows until it has data: a spinner, or a way to try again. */
export function LoadState({ what, isError, onRetry }: LoadStateProps) {
  if (isError) {
    return (
      <EmptyState
        title={`${what.charAt(0).toUpperCase()}${what.slice(1)} couldn't load`}
        actions={<Button label="Try again" onClick={onRetry} />}
      />
    );
  }
  return (
    <div className="flex justify-center py-10">
      <Spinner label={`Loading ${what}`} />
    </div>
  );
}
