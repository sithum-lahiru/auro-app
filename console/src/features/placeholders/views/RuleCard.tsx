import { Card, Chip, DescriptionList } from "../../../shared/components/ui";
import type { openRule } from "../constants/placeholder-rows";

export type RuleCardProps = { rule: typeof openRule };

/**
 * One rule in full, where the mockup draws its panel. A card, not a
 * DetailPanel, since nothing opens or closes it (design.md, decision 5).
 */
export function RuleCard({ rule }: RuleCardProps) {
  return (
    <Card title={`Rule ${rule.number}`} aside={<Chip tone="success">Auro default</Chip>}>
      <div className="flex flex-col gap-4">
        <p className="text-sm text-ink">{rule.text}</p>
        <DescriptionList
          items={[
            { label: "Who", value: rule.who },
            { label: "Does", value: rule.does },
            { label: "What", value: rule.what },
            { label: "When", value: rule.when },
          ]}
        />
        <div className="flex flex-col gap-2">
          <h3 className="text-sm font-semibold text-ink">{`Used in ${rule.usedIn.length} policies`}</h3>
          <ul aria-label="Used in" className="flex flex-col gap-2">
            {rule.usedIn.map((policy) => (
              <li key={policy.name} className="flex items-center justify-between gap-3 text-sm">
                <span className="text-ink">{policy.name}</span>
                <Chip tone={policy.source === "Auro" ? "success" : "neutral"}>{policy.source}</Chip>
              </li>
            ))}
          </ul>
        </div>
        <div className="flex flex-col gap-2">
          <h3 className="text-sm font-semibold text-ink">Tests</h3>
          <ul aria-label="Tests" className="flex flex-col gap-2">
            {rule.tests.map((test) => (
              <li key={test} className="text-sm text-ink">
                {test}
              </li>
            ))}
          </ul>
        </div>
        <p className="text-xs text-ink-muted">{rule.note}</p>
      </div>
    </Card>
  );
}
