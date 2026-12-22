import { itemStatusLabels, kindLabels } from "../../../shared/constants/access-labels";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatTime } from "../../../shared/utils/format";
import { canReach, modelOf } from "./describe";
import { reviewText } from "./review";

export const ExportFormat = { csv: "csv", markdown: "md" } as const;
export type ExportFormat = (typeof ExportFormat)[keyof typeof ExportFormat];

const headings = [
  "Name",
  "Type",
  "Platform",
  "Status",
  "Owner",
  "Created by",
  "Can reach",
  "Model",
  "Review",
  "Last used",
  "Users, last 30 days",
];

function cellsOf(item: AccessItem, items: AccessItem[]) {
  return [
    item.name,
    kindLabels[item.kind],
    item.platform,
    itemStatusLabels[item.status],
    item.owner ?? "Not set",
    item.createdBy,
    canReach(item, items),
    modelOf(item),
    reviewText(item),
    item.usage ? formatTime(item.usage.lastAt) : "Not used yet",
    String(item.usage?.people ?? 0),
  ];
}

// A spreadsheet runs a cell that starts with one of these as a formula, and
// names come from outside Auro. The quote mark makes it plain text.
const csvCell = (text: string) =>
  `"${(/^[=+\-@\t\r]/.test(text) ? `'${text}` : text).replaceAll('"', '""')}"`;

const markdownCell = (text: string) => text.replace(/[\\|]/g, "\\$&").replace(/\s+/g, " ");

/** The listed items as a file's text. `items` is every item, to name the servers an agent uses. */
export function exportText(format: ExportFormat, listed: AccessItem[], items: AccessItem[]) {
  const rows = listed.map((item) => cellsOf(item, items));
  if (format === ExportFormat.csv) {
    return [headings, ...rows].map((row) => `${row.map(csvCell).join(",")}\r\n`).join("");
  }
  const line = (cells: string[]) => `| ${cells.join(" | ")} |\n`;
  return [
    line(headings),
    line(headings.map(() => "---")),
    ...rows.map((row) => line(row.map(markdownCell))),
  ].join("");
}

const types: Record<ExportFormat, string> = { csv: "text/csv", md: "text/markdown" };

/** Saves text as a file on the person's computer. Nothing is sent anywhere. */
export function saveFile(format: ExportFormat, text: string) {
  // The mark at the start tells Excel the file is UTF-8.
  const body = format === ExportFormat.csv ? `\uFEFF${text}` : text;
  const url = URL.createObjectURL(new Blob([body], { type: `${types[format]};charset=utf-8` }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `inventory.${format}`;
  link.click();
  URL.revokeObjectURL(url);
}
