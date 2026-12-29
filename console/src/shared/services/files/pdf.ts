import { bytesOf, joinBytes } from "./zip";

// Writes a PDF of text and filled boxes. A page is a list of marks, so the same
// page can be drawn on screen too. Places are in points from the top left.

export type Mark =
  | {
      kind: "text";
      x: number;
      y: number;
      size: number;
      isBold: boolean;
      color: string;
      text: string;
    }
  | { kind: "box"; x: number; y: number; width: number; height: number; color: string };

export type Bookmark = { title: string; page: number; y: number };

export const pageSize = { width: 595, height: 842 };

// Helvetica's own letter widths, from the space to "~", in thousandths of the size.
const digits = Array<number>(10).fill(556);
// biome-ignore format: one line a face reads better than one number a line.
const regular = [278,278,355,556,556,889,667,191,333,333,389,584,278,333,278,278,...digits,278,278,584,584,584,556,1015,667,667,722,722,667,611,778,722,278,500,667,556,833,722,778,667,778,722,667,611,722,667,944,667,667,611,278,278,278,469,556,333,556,556,500,556,556,278,556,556,222,222,500,222,833,556,556,556,556,333,500,278,556,500,722,500,500,500,334,260,334,584];
// biome-ignore format: as above.
const bold = [278,333,474,556,556,889,722,238,333,333,389,584,278,333,278,278,...digits,333,333,584,584,584,611,975,722,722,722,722,667,611,778,722,278,556,722,611,833,722,778,667,778,722,667,611,722,667,944,667,667,611,333,278,333,584,556,333,556,611,556,611,556,333,611,611,278,278,556,278,889,611,611,611,611,389,556,333,611,556,778,556,556,500,389,280,389,584];

export function textWidth(text: string, size: number, isBold = false) {
  const widths = isBold ? bold : regular;
  let sum = 0;
  for (const letter of text) sum += widths[letter.charCodeAt(0) - 32] ?? 556;
  return (sum * size) / 1000;
}

/** The text in lines no wider than `width`. A word longer than a line is cut. */
export function wrapText(text: string, width: number, size: number, isBold = false) {
  const lines: string[] = [];
  for (const paragraph of text.split("\n")) {
    let line = "";
    for (const word of paragraph.split(" ")) {
      let rest = word;
      const joined = line ? `${line} ${rest}` : rest;
      if (textWidth(joined, size, isBold) <= width) {
        line = joined;
        continue;
      }
      if (line) lines.push(line);
      while (rest.length > 1 && textWidth(rest, size, isBold) > width) {
        let fits = rest.length - 1;
        while (fits > 1 && textWidth(rest.slice(0, fits), size, isBold) > width) fits -= 1;
        lines.push(rest.slice(0, fits));
        rest = rest.slice(fits);
      }
      line = rest;
    }
    lines.push(line);
  }
  return lines;
}

const number = (value: number) => String(Math.round(value * 100) / 100);

function colorOf(hex: string) {
  const part = (at: number) => number(Number.parseInt(hex.slice(at, at + 2), 16) / 255);
  return `${part(1)} ${part(3)} ${part(5)}`;
}

// The font has Latin letters only, one byte each. Anything else shows as "?".
const quoted = (text: string) =>
  `(${text.replace(/[^\u0020-\u007e\u00a0-\u00ff]/g, "?").replace(/[\\()]/g, "\\$&")})`;

function drawn(mark: Mark) {
  if (mark.kind === "box") {
    const { x, y, width, height, color } = mark;
    const place = [x, pageSize.height - y - height, width, height].map(number).join(" ");
    return `${colorOf(color)} rg ${place} re f`;
  }
  const { x, y, size, isBold, color, text } = mark;
  return `BT /${isBold ? "F2" : "F1"} ${number(size)} Tf ${colorOf(color)} rg ${number(x)} ${number(pageSize.height - y)} Td ${quoted(text)} Tj ET`;
}

/** One byte a letter, as the font's encoding has it. */
const latinBytes = (text: string) => Uint8Array.from(text, (letter) => letter.charCodeAt(0) & 0xff);

/** The pages as one PDF, with a bookmark for each section. */
export function pdfOf(
  pages: Mark[][],
  { title, bookmarks, at }: { title: string; bookmarks: Bookmark[]; at: Date },
) {
  // The objects, by number from 1: the catalogue, the page tree, two fonts, the
  // details and the outline, then two for each page and one for each bookmark.
  const firstPage = 7;
  const pageObject = (index: number) => firstPage + index * 2;
  const firstBookmark = firstPage + pages.length * 2;
  const font = (name: string) =>
    `<< /Type /Font /Subtype /Type1 /BaseFont /${name} /Encoding /WinAnsiEncoding >>`;
  const stamp = at.toISOString().replace(/\D/g, "").slice(0, 14);
  const objects = [
    `<< /Type /Catalog /Pages 2 0 R /Outlines 6 0 R /PageMode /UseOutlines /Lang (en) >>`,
    `<< /Type /Pages /Count ${pages.length} /Kids [${pages.map((_, index) => `${pageObject(index)} 0 R`).join(" ")}] >>`,
    font("Helvetica"),
    font("Helvetica-Bold"),
    `<< /Title ${quoted(title)} /Producer (Auro) /CreationDate (D:${stamp}Z) >>`,
    bookmarks.length > 0
      ? `<< /Type /Outlines /Count ${bookmarks.length} /First ${firstBookmark} 0 R /Last ${firstBookmark + bookmarks.length - 1} 0 R >>`
      : "<< /Type /Outlines /Count 0 >>",
    ...pages.flatMap((marks, index) => {
      const content = marks.map(drawn).join("\n");
      return [
        `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${pageSize.width} ${pageSize.height}] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents ${pageObject(index) + 1} 0 R >>`,
        // Every letter is one byte, so the length in letters is the length in bytes.
        `<< /Length ${content.length} >>\nstream\n${content}\nendstream`,
      ];
    }),
    ...bookmarks.map(({ title: name, page, y }, index) => {
      const near = [
        index > 0 ? `/Prev ${firstBookmark + index - 1} 0 R` : "",
        index < bookmarks.length - 1 ? `/Next ${firstBookmark + index + 1} 0 R` : "",
      ].join(" ");
      return `<< /Title ${quoted(name)} /Parent 6 0 R ${near} /Dest [${pageObject(page)} 0 R /XYZ 0 ${number(pageSize.height - y)} 0] >>`;
    }),
  ];

  const parts = [latinBytes("%PDF-1.4\n")];
  let offset = parts[0]?.length ?? 0;
  const offsets = objects.map((object, index) => {
    const part = latinBytes(`${index + 1} 0 obj\n${object}\nendobj\n`);
    const start = offset;
    parts.push(part);
    offset += part.length;
    return start;
  });
  const table = offsets.map((start) => `${String(start).padStart(10, "0")} 00000 n \n`).join("");
  parts.push(
    bytesOf(
      `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${table}trailer\n<< /Size ${objects.length + 1} /Root 1 0 R /Info 5 0 R >>\nstartxref\n${offset}\n%%EOF\n`,
    ),
  );
  return joinBytes(parts);
}
