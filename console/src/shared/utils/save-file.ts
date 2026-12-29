// A spreadsheet runs a cell that starts with one of these as a formula, and
// names come from outside Auro. The quote mark makes it plain text.
const csvCell = (text: string) =>
  `"${(/^[=+\-@\t\r]/.test(text) ? `'${text}` : text).replaceAll('"', '""')}"`;

/** Rows of cells as a CSV file's text. */
export function csvText(rows: string[][]) {
  return rows.map((row) => `${row.map(csvCell).join(",")}\r\n`).join("");
}

/** Saves a file on the person's computer. Nothing is sent anywhere. */
export function saveBlob(name: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

/** Saves text as a file. */
export function saveText(name: string, text: string, type: string) {
  // The mark at the start tells Excel the file is UTF-8.
  const body = type === "text/csv" ? `\uFEFF${text}` : text;
  saveBlob(name, new Blob([body], { type: `${type};charset=utf-8` }));
}
