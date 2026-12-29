import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { useIsAdmin } from "../../../shared/hooks/use-demo-query";
import { BuilderSection } from "../sections/BuilderSection";
import { LibraryCardsSection } from "../sections/LibraryCardsSection";
import { LibraryPanelSection } from "../sections/LibraryPanelSection";
import { PoliciesSection } from "../sections/PoliciesSection";
import { PolicyPanelSection } from "../sections/PolicyPanelSection";
import { type PolicySearch, PolicyTab } from "../utils/search-params";

export type PolicyScreenProps = {
  search: PolicySearch;
  /** A tab, filter or search changed. */
  onFilter: (search: PolicySearch) => void;
  /** Opens or closes a panel or the builder. */
  onOpen: (search: PolicySearch) => void;
};

/** The policies, Auro's library, and the builder that writes one. */
export function PolicyScreen({ search, onFilter, onOpen }: PolicyScreenProps) {
  const isAdmin = useIsAdmin();
  const { tab, mode, q = "", policy, view, library, build } = search;
  const filters = { tab, mode, q: search.q };
  const close = () => onOpen(filters);

  if (build && isAdmin) {
    return (
      <AstryxTheme>
        <BuilderSection
          key={`${build} ${policy ?? library ?? ""}`}
          build={build}
          policyId={policy}
          libraryId={library}
          onCancel={() => onOpen(build === "new" ? filters : { ...filters, policy })}
          onSaved={(id) => onOpen({ policy: id })}
        />
      </AstryxTheme>
    );
  }
  return (
    <AstryxTheme>
      <div className="flex flex-col gap-8">
        <div className="flex flex-col gap-5">
          <PageHeader title="Policies" />
          <PageTabs
            tabs={[
              { value: PolicyTab.yours, label: "Your Policies" },
              { value: PolicyTab.library, label: "Auro Library" },
            ]}
            value={tab ?? PolicyTab.yours}
            onChange={(next) => onFilter(next === "library" ? { tab: next } : {})}
          />
        </div>
        {tab === "library" ? (
          <LibraryCardsSection
            q={q}
            onSearchChange={(next) => onFilter({ tab, q: next || undefined })}
            onOpen={(id) => onOpen({ ...filters, library: id })}
            onBuild={(id) => onOpen({ ...filters, build: "new", library: id })}
          />
        ) : (
          <PoliciesSection
            mode={mode}
            q={q}
            onModeChange={(next) => onFilter({ ...filters, mode: next })}
            onSearchChange={(next) => onFilter({ ...filters, q: next || undefined })}
            onOpen={(id) => onOpen({ ...filters, policy: id })}
            onNew={() => onOpen({ ...filters, build: "new" })}
          />
        )}
      </div>
      <PolicyPanelSection
        policyId={policy}
        view={view ?? "rules"}
        onViewChange={(next) =>
          onFilter({ ...filters, policy, view: next === "log" ? next : undefined })
        }
        onClose={close}
        onBuild={(next) => onOpen({ ...filters, policy, build: next })}
      />
      <LibraryPanelSection
        libraryId={library}
        onClose={close}
        onBuild={(id) => onOpen({ ...filters, build: "new", library: id })}
      />
    </AstryxTheme>
  );
}
