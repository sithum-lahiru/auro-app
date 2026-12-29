import { Button } from "@astryxdesign/core/Button";
import { CodeBlock } from "@astryxdesign/core/CodeBlock";
import { Heading } from "@astryxdesign/core/Heading";
import { Tab, TabList } from "@astryxdesign/core/TabList";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { PlainTable } from "../../../shared/components/astryx/PlainTable";
import { cx } from "../../../shared/components/ui/class-names";
import { countOf } from "../../../shared/utils/plural";
import type { PackFile, PackFiles } from "../services/pack-files";
import { jsonOf } from "../utils/sheets";
import { PageView } from "./PageView";

const about: Record<string, { short: string; long: string }> = {
  "report.pdf": {
    short: "The report, for reading",
    long: "The Report tab as a PDF, to read or print, with all 8 sections.",
  },
  "evidence.xlsx": {
    short: "The data, for checking",
    long: "Every row behind the report, in 7 tabs. An auditor can filter and count them.",
  },
  "evidence.json": {
    short: "The same data, for other software",
    long: "The same records as evidence.xlsx, with one list for each tab. Up to 2 from each list show here.",
  },
  "manifest.json": {
    short: "The files and their fingerprints",
    long: "What the ZIP holds: each file with its fingerprint, and how many rows each tab has.",
  },
};

const sizeText = (bytes: number) =>
  bytes < 1_000_000
    ? `${Math.max(1, Math.round(bytes / 1000))} KB`
    : `${(bytes / 1_000_000).toFixed(1)} MB`;

export type PackFilesViewProps = { files: PackFiles; onDownload: (file: PackFile) => void };

/** The pack's files, each with a preview of what's really in it. */
export function PackFilesView({ files: { files, pages, sheets }, onDownload }: PackFilesViewProps) {
  const [name, setName] = useState("report.pdf");
  const file = files.find((one) => one.name === name) ?? files[0];
  if (!file) return null;
  return (
    <div className="@container">
      <div className="flex flex-col gap-6 @3xl:flex-row @3xl:items-start">
        <nav aria-label="Files in the pack" className="shrink-0 @3xl:w-72">
          <ul className="flex flex-col gap-1">
            {files.map((one) => (
              <li key={one.name}>
                <button
                  type="button"
                  aria-current={one === file ? "true" : undefined}
                  onClick={() => setName(one.name)}
                  className={cx(
                    "flex w-full flex-col rounded-md border px-3.5 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-focus",
                    one === file
                      ? "border-control-line bg-row-hover"
                      : "border-transparent hover:bg-row-hover",
                  )}
                >
                  <span className="font-medium text-ink">{one.name}</span>
                  <span className="text-sm text-ink-muted">
                    {about[one.name]?.short}, {sizeText(one.bytes.length)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </nav>
        <section aria-label={file.name} className="flex min-w-0 flex-1 flex-col gap-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <Heading level={2}>{file.name}</Heading>
              <Text color="secondary">{about[file.name]?.long}</Text>
            </div>
            <Button label={`Download ${file.name}`} size="sm" onClick={() => onDownload(file)}>
              Download
            </Button>
          </div>
          <p className="flex flex-col">
            <Text type="supporting" color="secondary">
              Fingerprint (SHA-256)
            </Text>
            <span className="font-mono text-sm break-all text-ink">{file.sha256}</span>
          </p>
          {file.name === "report.pdf" ? (
            <ol className="flex flex-col gap-4 rounded-panel bg-surface-2 p-5">
              {pages.map((marks, index) => (
                // Pages have no name but their number.
                // biome-ignore lint/suspicious/noArrayIndexKey: as above.
                <li key={index}>
                  <PageView marks={marks} label={`Page ${index + 1} of ${pages.length}`} />
                </li>
              ))}
            </ol>
          ) : file.name === "evidence.xlsx" ? (
            <SheetPreview sheets={sheets} />
          ) : (
            <CodeBlock
              code={
                file.name === "evidence.json"
                  ? jsonOf(sheets, 2)
                  : new TextDecoder().decode(file.bytes)
              }
              language="json"
              hasLanguageLabel={false}
              maxHeight={560}
              isWrapped
              width="100%"
            />
          )}
        </section>
      </div>
    </div>
  );
}

const rowsShown = 12;

function SheetPreview({ sheets }: { sheets: PackFiles["sheets"] }) {
  const [name, setName] = useState("Decisions");
  const sheet = sheets.find((one) => one.name === name);
  if (!sheet) return null;
  const { rows } = sheet;
  return (
    <div className="flex flex-col gap-3">
      <TabList aria-label="Tabs in evidence.xlsx" value={name} onChange={setName} hasDivider>
        {sheets.map((one) => (
          <Tab key={one.name} value={one.name} label={one.name} />
        ))}
      </TabList>
      <PlainTable
        isSheet
        label={sheet.name}
        columns={sheet.columns}
        rows={rows.slice(0, rowsShown)}
      />
      <Text type="supporting" color="secondary">
        {sheet.about}.{" "}
        {rows.length > rowsShown
          ? `Showing ${rowsShown} of ${countOf(rows.length, "row")}.`
          : `${countOf(rows.length, "row")}.`}
      </Text>
    </div>
  );
}
