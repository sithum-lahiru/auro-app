// @vitest-environment node
import { describe, expect, it } from "vitest";
import { type Mark, pdfOf, textWidth, wrapText } from "./pdf";
import { columnName, xlsxOf } from "./xlsx";
import { bytesOf, crc32, sha256Of, zipOf } from "./zip";

const at = new Date("2026-12-01T14:12:00Z");
const latin = (bytes: Uint8Array) => new TextDecoder("latin1").decode(bytes);

/** Opens a ZIP by its own index, as any other program does. */
async function unzip(zip: Uint8Array<ArrayBuffer>) {
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  const end = zip.byteLength - 22;
  expect(view.getUint32(end, true)).toBe(0x06054b50);
  const files = new Map<string, Uint8Array>();
  let entry = view.getUint32(end + 16, true);
  for (let count = view.getUint16(end + 10, true); count > 0; count -= 1) {
    expect(view.getUint32(entry, true)).toBe(0x02014b50);
    const nameLength = view.getUint16(entry + 28, true);
    const name = latin(zip.slice(entry + 46, entry + 46 + nameLength));
    const start = view.getUint32(entry + 42, true);
    const data = start + 30 + view.getUint16(start + 26, true) + view.getUint16(start + 28, true);
    const packed = zip.slice(data, data + view.getUint32(entry + 20, true));
    const isPacked = view.getUint16(entry + 10, true) === 8;
    const bytes = isPacked
      ? new Uint8Array(
          await new Response(
            new Response(packed).body?.pipeThrough(new DecompressionStream("deflate-raw")),
          ).arrayBuffer(),
        )
      : packed;
    expect(crc32(bytes)).toBe(view.getUint32(entry + 16, true));
    files.set(name, bytes);
    entry += 46 + nameLength + view.getUint16(entry + 30, true) + view.getUint16(entry + 32, true);
  }
  return files;
}

describe("zip", () => {
  it("checks and fingerprints bytes as other programs do", async () => {
    // The published test values for each.
    expect(crc32(bytesOf("123456789"))).toBe(0xcbf43926);
    expect(await sha256Of(bytesOf("abc"))).toBe(
      "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
    );
  });

  it("gives back what went in", async () => {
    const long = "the same line again\n".repeat(500);
    const files = await unzip(
      await zipOf(
        [
          { name: "a.txt", bytes: bytesOf("short") },
          { name: "b.txt", bytes: bytesOf(long) },
        ],
        at,
      ),
    );
    expect([...files.keys()]).toEqual(["a.txt", "b.txt"]);
    expect(latin(files.get("b.txt") ?? new Uint8Array())).toBe(long);
  });
});

describe("xlsx", () => {
  it("names columns past Z", () => {
    expect([0, 25, 26, 51, 52].map(columnName)).toEqual(["A", "Z", "AA", "AZ", "BA"]);
  });

  it("writes text as text, so a cell never runs as a formula, and numbers as numbers", async () => {
    const files = await unzip(
      await xlsxOf([{ name: "One", columns: ["Name"], rows: [['=1+1 <"&'], [7]] }], at),
    );
    const sheet = latin(files.get("xl/worksheets/sheet1.xml") ?? new Uint8Array());
    expect(sheet).toContain('t="inlineStr"');
    expect(sheet).toContain("=1+1 &lt;&quot;&amp;");
    expect(sheet).toContain("<v>7</v>");
    expect(sheet).not.toContain("<f>");
  });
});

describe("pdf", () => {
  const text = (value: string): Mark => ({
    kind: "text",
    x: 10,
    y: 20,
    size: 10,
    isBold: false,
    color: "#14292d",
    text: value,
  });

  it("points to each of its parts", () => {
    const pdf = latin(
      pdfOf([[text("One")], [text("Two")]], {
        title: "Pack",
        bookmarks: [{ title: "First", page: 1, y: 0 }],
        at,
      }),
    );
    const table = Number(/startxref\n(\d+)/.exec(pdf)?.[1]);
    expect(pdf.slice(table, table + 4)).toBe("xref");
    const starts = [...pdf.slice(table).matchAll(/^(\d{10}) 00000 n/gm)].map((one) =>
      Number(one[1]),
    );
    expect(starts).toHaveLength(11);
    for (const [index, start] of starts.entries()) {
      expect(pdf.slice(start)).toMatch(new RegExp(`^${index + 1} 0 obj`));
    }
  });

  it("keeps brackets in text from ending it, and marks letters the font lacks", () => {
    const pdf = latin(pdfOf([[text("a) (b\\ \u4e2d")]], { title: "T", bookmarks: [], at }));
    expect(pdf).toContain("(a\\) \\(b\\\\ ?) Tj");
  });

  it("wraps to the width, and cuts a word that is wider", () => {
    const lines = wrapText("some words then averyveryverylongword", 60, 10);
    expect(lines.join("").replaceAll(" ", "")).toBe("somewordsthenaveryveryverylongword");
    for (const line of lines) expect(textWidth(line, 10)).toBeLessThanOrEqual(60);
  });
});
