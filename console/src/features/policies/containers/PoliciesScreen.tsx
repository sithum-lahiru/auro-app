import { ListWithPanel } from "../../../shared/components/layout/ListWithPanel";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button, Icon } from "../../../shared/components/ui";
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
    <div className="flex flex-col gap-8">
      <PageHeader
        title="Policies"
        actions={
          <>
            <Button variant="secondary" isDisabled>
              Browse Auro library
            </Button>
            <Button isDisabled>
              <Icon name="plus" className="size-3" />
              New policy
            </Button>
          </>
        }
      />
      <PolicyTilesSection />
      <ListWithPanel
        panel={
          search.policy ? (
            <PolicyDetailSection policyKey={search.policy} onClose={onClose} />
          ) : undefined
        }
      >
        <PolicyListSection selectedKey={search.policy} onOpen={onOpen} />
      </ListWithPanel>
    </div>
  );
}
