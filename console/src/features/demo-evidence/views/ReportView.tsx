import { useId } from "react";
import { formatDate } from "../../../shared/utils/format";
import { periodText } from "../../../shared/utils/pack-label";
import { countOf } from "../../../shared/utils/plural";
import { organization, policyNameOf, type Report } from "../utils/report";
import { ReportBlock } from "./ReportBlock";

/** The report, with its contents beside it. */
export function ReportView({ report }: { report: Report }) {
  const id = useId();
  const { pack, sections, gapCount } = report;
  const facts = [
    ["Policy", policyNameOf(pack)],
    ["Created", formatDate(pack.createdAt)],
    ["Created by", pack.createdBy],
    ["Times", "UTC"],
  ];
  return (
    <div className="@container">
      <div className="flex flex-col gap-6 @3xl:flex-row @3xl:items-start">
        <nav aria-label="Report sections" className="shrink-0 @3xl:sticky @3xl:top-8 @3xl:w-48">
          <ol className="flex flex-wrap gap-0.5 @3xl:flex-col">
            {sections.map(({ title }, index) => (
              <li key={title}>
                <button
                  type="button"
                  className="flex min-h-8 w-full items-center gap-2 rounded-md px-2.5 py-1 text-left text-base text-ink-muted outline-none hover:bg-row-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-focus"
                  onClick={() =>
                    document.getElementById(`${id}-${index}`)?.scrollIntoView({
                      behavior: matchMedia("(prefers-reduced-motion: reduce)").matches
                        ? "auto"
                        : "smooth",
                    })
                  }
                >
                  <span className="w-3 text-sm">{index + 1}</span>
                  <span className="flex-1">{title}</span>
                  {title === "Gaps" && gapCount > 0 ? (
                    <span className="rounded-pill bg-warn-soft px-2 text-sm font-medium text-warn-text">
                      <span aria-hidden="true">{gapCount}</span>
                      <span className="sr-only">{countOf(gapCount, "gap")}</span>
                    </span>
                  ) : null}
                </button>
              </li>
            ))}
          </ol>
        </nav>
        <article className="min-w-0 flex-1 overflow-clip rounded-panel border border-line bg-surface">
          <header className="flex flex-col gap-1 bg-accent px-8 py-7 text-accent-ink">
            <p className="text-accent-ink">{organization}</p>
            <h2 className="font-display text-2xl font-light text-accent-ink">AI evidence pack</h2>
            <p className="text-md text-accent-ink">{periodText(pack)}</p>
            <dl className="mt-4 flex flex-wrap gap-x-10 gap-y-3">
              {facts.map(([label, value]) => (
                <div key={label}>
                  <dt className="text-sm">{label}</dt>
                  <dd className="font-medium">{value}</dd>
                </div>
              ))}
            </dl>
          </header>
          <div className="flex flex-col divide-y divide-line px-8">
            {sections.map(({ title, blocks }, index) => (
              <section
                key={title}
                id={`${id}-${index}`}
                aria-labelledby={`${id}-${index}-title`}
                className="flex scroll-mt-4 flex-col gap-4 py-7"
              >
                <h3 id={`${id}-${index}-title`} className="text-lg font-semibold text-ink">
                  {index + 1}. {title}
                </h3>
                {blocks.map((block, at) => (
                  // The blocks never change order, since a pack never changes.
                  // biome-ignore lint/suspicious/noArrayIndexKey: as above.
                  <ReportBlock key={at} block={block} />
                ))}
              </section>
            ))}
          </div>
        </article>
      </div>
    </div>
  );
}
