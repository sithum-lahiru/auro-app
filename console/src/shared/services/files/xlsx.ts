import { bytesOf, zipOf } from "./zip";

// Writes an Excel file: a ZIP of XML, with one part for each tab.

export type Cell = string | number;
export type Sheet = { name: string; columns: string[]; rows: Cell[][] };

const header = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';
const main = "http://schemas.openxmlformats.org/spreadsheetml/2006/main";
const office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
const packageRels = "http://schemas.openxmlformats.org/package/2006/relationships";
const partType = "application/vnd.openxmlformats-officedocument.spreadsheetml";

const escapes: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };
const xml = (text: string) =>
  text
    // XML has no way to write these, and Excel won't open a file that holds one.
    // biome-ignore lint/suspicious/noControlCharactersInRegex: removing them is the point.
    .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, "")
    .replace(/[&<>"]/g, (one) => escapes[one] ?? one);

/** A column's letters: A, B, up to Z, then AA. */
export function columnName(index: number): string {
  const rest = Math.floor(index / 26);
  return (rest > 0 ? columnName(rest - 1) : "") + String.fromCharCode(65 + (index % 26));
}

// Text goes in as text, so Excel never runs a cell that starts with "=".
function cellXml(cell: Cell, at: string, isHeading: boolean) {
  const style = isHeading ? ' s="1"' : "";
  if (typeof cell === "number") return `<c r="${at}"${style}><v>${cell}</v></c>`;
  if (cell === "") return "";
  return `<c r="${at}"${style} t="inlineStr"><is><t xml:space="preserve">${xml(cell)}</t></is></c>`;
}

function sheetXml({ columns, rows }: Sheet) {
  const widths = columns.map((column, index) =>
    rows
      .slice(0, 200)
      .reduce((widest, row) => Math.max(widest, String(row[index] ?? "").length), column.length),
  );
  const cols = widths
    .map((width, index) => {
      const wide = Math.min(60, Math.max(10, width + 2));
      return `<col min="${index + 1}" max="${index + 1}" width="${wide}" customWidth="1"/>`;
    })
    .join("");
  const lines = [columns, ...rows]
    .map((row, index) => {
      const cells = row.map((cell, column) =>
        cellXml(cell, `${columnName(column)}${index + 1}`, index === 0),
      );
      return `<row r="${index + 1}">${cells.join("")}</row>`;
    })
    .join("");
  const range = `A1:${columnName(columns.length - 1)}${rows.length + 1}`;
  return `${header}<worksheet xmlns="${main}"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>${cols}</cols><sheetData>${lines}</sheetData><autoFilter ref="${range}"/></worksheet>`;
}

const styles = `${header}<styleSheet xmlns="${main}"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="2"><xf xfId="0"/><xf xfId="0" fontId="1" applyFont="1"/></cellXfs></styleSheet>`;

/** The tabs as one Excel file. A tab's name can be 31 letters at most. */
export function xlsxOf(sheets: Sheet[], at: Date) {
  const each = (write: (sheet: Sheet, number: number) => string) =>
    sheets.map((sheet, index) => write(sheet, index + 1)).join("");
  const parts: [name: string, text: string][] = [
    [
      "[Content_Types].xml",
      `${header}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="${partType}.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="${partType}.styles+xml"/>${each((_, number) => `<Override PartName="/xl/worksheets/sheet${number}.xml" ContentType="${partType}.worksheet+xml"/>`)}</Types>`,
    ],
    [
      "_rels/.rels",
      `${header}<Relationships xmlns="${packageRels}"><Relationship Id="rId1" Type="${office}/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    ],
    [
      "xl/workbook.xml",
      `${header}<workbook xmlns="${main}" xmlns:r="${office}"><sheets>${each(({ name }, number) => `<sheet name="${xml(name.slice(0, 31))}" sheetId="${number}" r:id="rId${number}"/>`)}</sheets></workbook>`,
    ],
    [
      "xl/_rels/workbook.xml.rels",
      `${header}<Relationships xmlns="${packageRels}">${each((_, number) => `<Relationship Id="rId${number}" Type="${office}/worksheet" Target="worksheets/sheet${number}.xml"/>`)}<Relationship Id="rId${sheets.length + 1}" Type="${office}/styles" Target="styles.xml"/></Relationships>`,
    ],
    ["xl/styles.xml", styles],
    ...sheets.map((sheet, index): [string, string] => [
      `xl/worksheets/sheet${index + 1}.xml`,
      sheetXml(sheet),
    ]),
  ];
  return zipOf(
    parts.map(([name, text]) => ({ name, bytes: bytesOf(text) })),
    at,
  );
}

export const xlsxType = `${partType}.sheet`;
