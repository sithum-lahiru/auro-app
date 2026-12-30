import {
  type Bookmark,
  type Mark,
  pageSize,
  textWidth,
  wrapText,
} from "../../../shared/services/files/pdf";
import { packText } from "../../../shared/utils/pack-label";
import { type Block, factsOf, organization, type Report } from "./report";

// Lays the report out on A4 pages.

const margin = 48;
const inner = pageSize.width - margin * 2;
const bottom = pageSize.height - 60;
const colors = {
  ink: "#14292d",
  muted: "#4c5959",
  line: "#e1e3dc",
  accent: "#165a60",
  paper: "#ffffff",
  blocked: "#c95c70",
  flagged: "#cd7d2e",
  pending: "#165a60",
};

type TextLook = { size?: number; isBold?: boolean; color?: string };

export function pagesOf(report: Report) {
  const { pack } = report;
  const pages: Mark[][] = [];
  const bookmarks: Bookmark[] = [];
  let marks: Mark[] = [];
  let y = 0;

  const addPage = () => {
    marks = [];
    pages.push(marks);
    y = margin + 12;
  };
  const makeRoom = (height: number) => {
    if (y + height > bottom) addPage();
  };
  const put = (text: string, x: number, at: number, look: TextLook = {}) => {
    const { size = 9.5, isBold = false, color = colors.ink } = look;
    if (text) marks.push({ kind: "text", x, y: at, size, isBold, color, text });
  };
  const box = (x: number, at: number, width: number, height: number, color: string) =>
    marks.push({ kind: "box", x, y: at, width, height, color });

  const paragraph = (text: string, look: TextLook = {}, indent = 0) => {
    const { size = 9.5, isBold = false } = look;
    const leading = size * 1.45;
    for (const line of wrapText(text, inner - indent, size, isBold)) {
      makeRoom(leading);
      put(line, margin + indent, y + size, look);
      y += leading;
    }
  };

  const table = ({ columns, rows, numbers = [] }: Extract<Block, { kind: "table" }>) => {
    const size = 8.5;
    const leading = 11.5;
    const gap = 10;
    // Each column gets its longest word, then what its text needs to stay on one line, as
    // far as there's room. What's left after that is shared evenly.
    const columnTexts = columns.map((_, index) => rows.map((row) => row[index] ?? ""));
    const widest = (texts: string[], split: RegExp) =>
      Math.max(0, ...texts.flatMap((one) => one.split(split)).map((one) => textWidth(one, size)));
    const least = columns.map((column, index) =>
      Math.min(
        150,
        // Rounded up, so taking the gap off again never leaves less than the word needs.
        gap +
          Math.ceil(
            Math.max(
              ...column.split(" ").map((word) => textWidth(word, size, true)),
              widest(columnTexts[index] ?? [], /\s/),
            ),
          ),
      ),
    );
    const extra = columns.map((column, index) =>
      Math.max(
        0,
        Math.min(
          230,
          gap +
            Math.ceil(
              Math.max(textWidth(column, size, true), widest(columnTexts[index] ?? [], /\n/)),
            ),
        ) - (least[index] ?? 0),
      ),
    );
    const sum = (values: number[]) => values.reduce((total, value) => total + value, 0);
    const spare = inner - sum(least);
    const share = sum(extra) > spare ? spare / sum(extra) : 1;
    const left = (spare - sum(extra) * share) / columns.length;
    const widths = least.map((width, index) => width + (extra[index] ?? 0) * share + left);
    const layOut = (row: string[], isHeading: boolean) => {
      const cells = row.map((cell, index) =>
        wrapText(cell, (widths[index] ?? 0) - gap, size, isHeading),
      );
      return { cells, height: Math.max(...cells.map((lines) => lines.length)) * leading + 9 };
    };
    const draw = (row: string[], isHeading: boolean) => {
      const { cells, height } = layOut(row, isHeading);
      if (y + height > bottom) {
        addPage();
        if (!isHeading) draw(columns, true);
      }
      let x = margin;
      for (const [index, lines] of cells.entries()) {
        const width = widths[index] ?? 0;
        for (const [number, line] of lines.entries()) {
          const right = numbers.includes(index)
            ? width - gap - textWidth(line, size, isHeading)
            : 0;
          put(line, x + right, y + 12 + number * leading, {
            size,
            isBold: isHeading,
            color: isHeading ? colors.muted : colors.ink,
          });
        }
        x += width;
      }
      y += height;
      box(margin, y - 1, inner, isHeading ? 1.2 : 0.6, colors.line);
    };
    // The headings go with the first row, never alone at the foot of a page.
    const [first] = rows;
    makeRoom(layOut(columns, true).height + (first ? layOut(first, false).height : 0));
    draw(columns, true);
    for (const row of rows) draw(row, false);
    y += 8;
  };

  const drawBlock = (block: Block) => {
    switch (block.kind) {
      case "text":
        paragraph(block.text, block.isNote ? { size: 8.5, color: colors.muted } : {});
        y += 6;
        break;
      case "heading":
        // Room for a chart of 4 months under it, so the two are never split.
        makeRoom(130);
        y += 6;
        paragraph(block.text, { size: 10.5, isBold: true });
        y += 2;
        break;
      case "stats": {
        makeRoom(56);
        const width = inner / block.items.length;
        for (const [index, { value, label }] of block.items.entries()) {
          put(value.toLocaleString("en"), margin + index * width, y + 24, {
            size: 22,
            isBold: true,
          });
          put(label, margin + index * width, y + 40, { size: 8.5, color: colors.muted });
        }
        y += 56;
        break;
      }
      case "table":
        table(block);
        break;
      case "bars": {
        const sums = block.months.map((month) => month.blocked + month.flagged + month.pending);
        const most = Math.max(1, ...sums);
        makeRoom(20);
        let keyX = margin;
        for (const [label, color] of [
          ["Blocked", colors.blocked],
          ["Flagged", colors.flagged],
          ["Sent for approval", colors.pending],
        ] as const) {
          box(keyX, y + 3, 7, 7, color);
          put(label, keyX + 11, y + 10, { size: 8.5, color: colors.muted });
          keyX += textWidth(label, 8.5) + 26;
        }
        y += 20;
        for (const [index, month] of block.months.entries()) {
          makeRoom(20);
          put(month.label, margin, y + 11, { size: 8.5 });
          let x = margin + 60;
          for (const part of ["blocked", "flagged", "pending"] as const) {
            const width = (month[part] / most) * (inner - 100);
            if (width > 0) box(x, y + 2, Math.max(1, width - 1), 12, colors[part]);
            x += width;
          }
          put(String(sums[index]), x + 6, y + 11, { size: 8.5 });
          y += 20;
        }
        y += 6;
        break;
      }
      case "gaps":
        for (const { title, detail } of block.gaps) {
          makeRoom(32);
          paragraph(title, { isBold: true });
          paragraph(detail, { color: colors.muted });
          y += 6;
        }
        break;
      case "steps":
        for (const [index, step] of block.steps.entries()) {
          makeRoom(28);
          put(`${index + 1}.`, margin, y + 9.5);
          paragraph(step, {}, 16);
          y += 5;
        }
        break;
    }
  };

  addPage();
  // The facts go on to another line when a policy has a long name, so the box is as tall
  // as they need.
  let factX = margin;
  let factY = 118;
  const facts = factsOf(pack).map(([label, value]) => {
    const width = Math.max(textWidth(label, 8), textWidth(value, 9.5, true));
    if (factX > margin && factX + width > margin + inner) {
      factX = margin;
      factY += 34;
    }
    const x = factX;
    factX += width + 24;
    return { label, value, x, y: factY };
  });
  box(0, 0, pageSize.width, factY + 40, colors.accent);
  put(organization, margin, 52, { size: 10, color: colors.paper });
  put("AI evidence pack", margin, 86, { size: 24, isBold: true, color: colors.paper });
  for (const { label, value, x, y: at } of facts) {
    put(label, x, at, { size: 8, color: colors.paper });
    put(value, x, at + 14, { size: 9.5, isBold: true, color: colors.paper });
  }
  y = factY + 64;
  for (const [index, { title, blocks }] of report.sections.entries()) {
    // A heading never sits alone at the foot of a page.
    makeRoom(90);
    bookmarks.push({ title: `${index + 1}. ${title}`, page: pages.length - 1, y: y - 6 });
    paragraph(`${index + 1}. ${title}`, { size: 14, isBold: true });
    y += 6;
    for (const block of blocks) drawBlock(block);
    y += 14;
  }
  const foot = `${organization}. AI evidence pack, ${packText(pack)}. Example data, all made up.`;
  for (const [index, page] of pages.entries()) {
    marks = page;
    const pageNumber = `${index + 1} of ${pages.length}`;
    put(foot, margin, pageSize.height - 30, { size: 7.5, color: colors.muted });
    put(pageNumber, pageSize.width - margin - textWidth(pageNumber, 7.5), pageSize.height - 30, {
      size: 7.5,
      color: colors.muted,
    });
  }
  return { pages, bookmarks };
}
