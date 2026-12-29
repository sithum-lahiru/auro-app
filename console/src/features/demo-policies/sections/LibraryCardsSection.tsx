import { EmptyState } from "@astryxdesign/core/EmptyState";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { SearchBox } from "../../../shared/components/astryx/SearchBox";
import { useDemoQuery, useIsAdmin } from "../../../shared/hooks/use-demo-query";
import { library } from "../../../shared/services/demo/policy-library";
import { BuildOwnCard, ReadyCard } from "../views/ReadyCard";

export type LibraryCardsSectionProps = {
  q: string;
  onSearchChange: (q: string) => void;
  onOpen: (id: string) => void;
  /** Starts the builder, from a library policy or from nothing. */
  onBuild: (id?: string) => void;
};

/** Auro's ready-made policies, as cards. */
export function LibraryCardsSection(props: LibraryCardsSectionProps) {
  const { q, onSearchChange, onOpen, onBuild } = props;
  const { data, isError, refetch } = useDemoQuery();
  const isAdmin = useIsAdmin();
  if (!data) return <LoadState what="library" isError={isError} onRetry={refetch} />;
  const words = q.trim().toLowerCase();
  const shown = library.filter(({ name, purpose }) =>
    `${name} ${purpose}`.toLowerCase().includes(words),
  );
  return (
    <div className="flex flex-col gap-5">
      <SearchBox label="Search policies" value={q} onChange={onSearchChange} />
      {shown.length === 0 ? (
        <EmptyState title="No policy matches" isCompact />
      ) : (
        // Three to a row at most, and fewer when a card would be under 260px.
        <ul
          aria-label="Auro Library"
          className="grid grid-cols-[repeat(auto-fill,minmax(min(max(--spacing(65),(100%-3rem)/3),100%),1fr))] gap-3"
        >
          {shown.map((policy) => (
            <ReadyCard
              key={policy.id}
              policy={policy}
              isAdded={data.policies.some((one) => one.libraryId === policy.id)}
              onOpen={() => onOpen(policy.id)}
              onAdd={isAdmin ? () => onBuild(policy.id) : undefined}
            />
          ))}
          {isAdmin && !words ? <BuildOwnCard onBuild={() => onBuild()} /> : null}
        </ul>
      )}
    </div>
  );
}
