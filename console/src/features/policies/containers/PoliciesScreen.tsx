import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button } from "../../../shared/components/ui";
import { PolicyDetailSection } from "../sections/PolicyDetailSection";
import { PolicyListSection } from "../sections/PolicyListSection";
import { PolicyTilesSection } from "../sections/PolicyTilesSection";
import type { PoliciesSearch } from "../utils/search-params";

export type PoliciesScreenProps = {
  search: PoliciesSearch;
  onOpen: (key: string) => void;
  onClose: () => void;
};

/**
 * The policies that govern the client's AI. The actions are shown disabled,
 * with no tag, as the sidebar's unbuilt items are (design.md, decision 11).
 * The open policy sits beside the table, and sticks to the top, as on /decisions.
 */
export function PoliciesScreen({ search, onOpen, onClose }: PoliciesScreenProps) {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Policies"
        description="Named sets of rules, applied to people, apps, agents or models. Use Auro defaults, copy them, or write your own."
        actions={
          <>
            <Button variant="secondary" isDisabled>
              Browse Auro library
            </Button>
            <Button isDisabled>New policy</Button>
          </>
        }
      />
      <PolicyTilesSection />
      <div className="flex items-start gap-6">
        <div className="flex min-w-0 flex-1 flex-col">
          <PolicyListSection selectedKey={search.policy} onOpen={onOpen} />
        </div>
        {search.policy ? (
          <div className="sticky top-8 w-96 shrink-0">
            <PolicyDetailSection policyKey={search.policy} onClose={onClose} />
          </div>
        ) : null}
      </div>
    </div>
  );
}
