import { EmptyState } from "@astryxdesign/core/EmptyState";
import { SearchBox } from "../../../shared/components/astryx/SearchBox";
import { isDemo } from "../../../shared/services/demo/is-demo";
import { useAddPolicyMutation, useCanAddPolicy } from "../hooks/use-add-policy-mutation";
import { usePolicyQuery } from "../hooks/use-policy-query";
import type { PolicySummary } from "../services/policy-types";
import { matchesName } from "../utils/matches-name";
import { BuildCard, LibraryCard } from "../views/LibraryCard";
import { PoliciesLoader } from "./PoliciesLoader";

export type LibrarySectionProps = {
  q: string;
  onSearchChange: (q: string) => void;
  onOpen: (key: string) => void;
};

/** The ready-made policies from Auro, as cards, with a search. */
export function LibrarySection({ q, onSearchChange, onOpen }: LibrarySectionProps) {
  return (
    <PoliciesLoader>
      {(all) => {
        const shown = all.filter(
          (policy) => policy.origin === "auro_default" && matchesName(policy, q),
        );
        const isSearching = q.trim() !== "";
        return (
          <div className="flex flex-col gap-5">
            <SearchBox label="Search policies" value={q} onChange={onSearchChange} />
            {isSearching && shown.length === 0 ? (
              <EmptyState title="Nothing matches that name" isCompact />
            ) : (
              // Three to a row at most, and fewer when a card would be under 260px.
              <ul
                aria-label="Auro Library"
                className="grid grid-cols-[repeat(auto-fill,minmax(min(max(--spacing(65),(100%-3rem)/3),100%),1fr))] gap-3"
              >
                {shown.map((policy) => (
                  <LoadedCard key={policy.id} policy={policy} onOpen={onOpen} />
                ))}
                {isSearching ? null : <BuildCard isDisabled={!isDemo()} />}
              </ul>
            )}
          </div>
        );
      }}
    </PoliciesLoader>
  );
}

/**
 * A card with its policy's rules. The list only counts them, so each card asks for
 * its own policy, the same request the side panel makes. Without them, the card
 * still shows what the list has.
 */
function LoadedCard({ policy, onOpen }: { policy: PolicySummary; onOpen: (key: string) => void }) {
  const { data } = usePolicyQuery(policy.key);
  const canAdd = useCanAddPolicy();
  const add = useAddPolicyMutation();
  return (
    <LibraryCard
      policy={policy}
      rules={data?.rules}
      onOpen={onOpen}
      onAdd={canAdd ? () => add.mutate(policy.key) : undefined}
      isAdding={add.isPending}
      problem={add.isError ? "It couldn't be added. Try again." : undefined}
    />
  );
}
