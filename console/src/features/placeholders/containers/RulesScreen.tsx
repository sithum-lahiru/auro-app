import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button, Select } from "../../../shared/components/ui";
import { openRule, rules } from "../constants/placeholder-rows";
import { RuleCard } from "../views/RuleCard";
import { RuleTable } from "../views/RuleTable";

const ignore = () => {};

/**
 * The rule library with Rule 2 open, as the mockup draws it. Nothing loads, and
 * every control is disabled (design.md, decisions 2 and 6).
 */
export function RulesScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Rules"
        description="The rule library. Each rule is written once and reused by every policy that needs it."
        actions={<Button isDisabled>Open in Git</Button>}
      />
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap gap-3">
            <Select
              label="Policy"
              options={[{ id: "all", label: "All" }]}
              value="all"
              onChange={ignore}
              isDisabled
            />
            <Select
              label="Source"
              options={[{ id: "all", label: "Auro + custom" }]}
              value="all"
              onChange={ignore}
              isDisabled
            />
          </div>
          <RuleTable rules={rules} />
        </div>
        <RuleCard rule={openRule} />
      </div>
    </div>
  );
}
