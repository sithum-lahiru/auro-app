import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Spinner } from "@astryxdesign/core/Spinner";

/** What a list shows until it has data: a spinner, or a way to try again. */
export function LoadState({ isError, onRetry }: { isError: boolean; onRetry: () => void }) {
  if (isError) {
    return (
      <EmptyState
        title="Access couldn't load"
        actions={<Button label="Try again" onClick={onRetry} />}
      />
    );
  }
  return (
    <div className="flex justify-center py-10">
      <Spinner label="Loading access" />
    </div>
  );
}
