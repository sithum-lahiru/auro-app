import { CautionIcon } from "../../../shared/components/astryx/icons";
import { PlainTable } from "../../../shared/components/astryx/PlainTable";
import { Text } from "../../../shared/components/ui";
import type { Block } from "../utils/report";
import { MonthBars } from "./MonthBars";

/** One part of the report. The PDF draws the same parts (utils/report-pages.ts). */
export function ReportBlock({ block }: { block: Block }) {
  switch (block.kind) {
    case "text":
      return (
        <Text
          as="p"
          variant={block.isNote ? "caption" : "body"}
          className="max-w-prose leading-relaxed"
        >
          {block.text}
        </Text>
      );
    case "heading":
      return <h4 className="pt-2 text-md font-semibold text-ink">{block.text}</h4>;
    case "stats":
      return (
        <dl className="grid grid-cols-2 gap-4 @2xl:grid-cols-4">
          {block.items.map(({ value, label }) => (
            <div key={label} className="flex flex-col-reverse justify-end">
              <dt className="text-sm text-ink-muted">{label}</dt>
              <dd className="font-display text-2xl font-semibold tracking-display text-ink">
                {value.toLocaleString("en")}
              </dd>
            </div>
          ))}
        </dl>
      );
    case "table":
      return (
        <PlainTable
          label={block.label}
          columns={block.columns}
          rows={block.rows}
          numbers={block.numbers}
        />
      );
    case "bars":
      return <MonthBars months={block.months} />;
    case "gaps":
      return (
        <ul className="flex flex-col gap-3">
          {block.gaps.map(({ title, detail }) => (
            <li key={title} className="flex gap-2.5">
              <CautionIcon className="mt-0.5 size-4 shrink-0 text-warn-mark" />
              <span className="flex flex-col">
                <span className="font-semibold text-ink">{title}</span>
                <Text variant="muted">{detail}</Text>
              </span>
            </li>
          ))}
        </ul>
      );
    case "steps":
      return (
        <ol className="flex max-w-prose list-decimal flex-col gap-2 pl-5 leading-relaxed text-ink">
          {block.steps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
      );
  }
}
