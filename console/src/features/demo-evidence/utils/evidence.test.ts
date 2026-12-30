// @vitest-environment node
import { beforeAll, describe, expect, it } from "vitest";
import { demoState } from "../../../shared/services/access/demo-data";
import { createDemoService } from "../../../shared/services/demo/demo-service";
import { trailOf } from "../../../shared/services/demo/trail";
import type { DemoPack, TrailRecord } from "../../../shared/services/demo/trail-types";
import { pageSize, textWidth } from "../../../shared/services/files/pdf";
import { sha256Of } from "../../../shared/services/files/zip";
import { makePackFiles } from "../services/pack-files";
import { addDays, daysProblem, daysToChoose, lastMonth, longestTo } from "./pack-dates";
import { contentsOf, reportOf } from "./report";
import { pagesOf } from "./report-pages";
import { validatePacksSearch } from "./search-params";
import { sheetsOf } from "./sheets";

describe("a pack's days", () => {
  it.each([
    ["2026-09-01", "2026-11-30"],
    ["2026-11-15", "2027-02-14"],
    ["2026-11-30", "2027-02-27"],
  ])("lets 3 months from %s end on %s", (from, to) => {
    expect(longestTo(from)).toBe(to);
  });

  it("starts on the last whole month, across a year too", () => {
    expect(lastMonth(new Date("2026-12-30T05:00:00Z"))).toEqual({
      from: "2026-11-01",
      to: "2026-11-30",
    });
    expect(lastMonth(new Date("2027-01-01T00:00:00Z"))).toEqual({
      from: "2026-12-01",
      to: "2026-12-31",
    });
  });

  it("covers whole days Auro has, up to yesterday", () => {
    expect(daysToChoose("2026-05-29T09:00:00Z", new Date("2026-12-30T05:00:00Z"))).toEqual({
      first: "2026-05-30",
      last: "2026-12-29",
    });
  });

  const limits = { first: "2026-05-30", last: "2026-12-29" };
  it.each([
    [{ from: "2026-11-01" }, "Choose both days."],
    [{ from: "2026-05-01", to: "2026-06-01" }, "Auro has no records before 30 May, 2026."],
    [{ from: "2026-12-01", to: "2026-12-30" }, "The last day can be yesterday at the latest."],
    [{ from: "2026-12-02", to: "2026-12-01" }, "The last day must come after the first."],
    [{ from: "2026-06-01", to: "2026-09-01" }, "Choose 3 months or less."],
    [{ from: "2026-06-01", to: "2026-08-31" }, undefined],
    [{ from: "2026-12-01", to: "2026-12-01" }, undefined],
  ])("checks %j", (days, problem) => {
    expect(daysProblem(days, limits)).toBe(problem);
  });

  it("counts days across a month's end", () => {
    expect(addDays("2026-02-28", 1)).toBe("2026-03-01");
  });
});

describe("the report and the files", () => {
  let packs: DemoPack[];
  let trail: TrailRecord[];
  beforeAll(async () => {
    const state = await createDemoService().load();
    trail = trailOf(state, demoState());
    packs = state.packs.filter((pack) => pack.status === "ready");
  });

  it("gives the same count in the report, the table and the spreadsheet", () => {
    for (const pack of packs) {
      const contents = contentsOf(pack, trail);
      const report = reportOf(contents);
      const blocks = report.sections.flatMap((section) => section.blocks);
      const stats = blocks.find((block) => block.kind === "stats");
      const table = blocks.find(
        (block) => block.kind === "table" && block.label.endsWith("source"),
      );
      const decisions = sheetsOf(contents).find((sheet) => sheet.name === "Decisions");
      const counted = decisions?.rows.filter((row) => row[12] === "Yes").length;
      expect(stats?.kind === "stats" && stats.items[0]?.value).toBe(counted);
      expect(table?.kind === "table" && table.rows.at(-1)?.at(-1)).toBe(
        counted?.toLocaleString("en"),
      );
      expect(report.sections).toHaveLength(8);
    }
  });

  it("never splits a word or runs off the page in the PDF", () => {
    for (const pack of packs) {
      const report = reportOf(contentsOf(pack, trail));
      const words = new Set(JSON.stringify(report).split(/[^A-Za-z]+/));
      const { pages } = pagesOf(report);
      expect(pages.length).toBeGreaterThan(1);
      for (const mark of pages.flat()) {
        if (mark.kind !== "text") continue;
        expect(mark.x + textWidth(mark.text, mark.size, mark.isBold)).toBeLessThan(pageSize.width);
        if (mark.isBold && mark.size === 8.5) {
          for (const word of mark.text.split(" ")) expect(words).toContain(word);
        }
      }
    }
  });

  it("keeps the PDF's chart on the page its title is on", () => {
    // A pack for one month has no chart.
    const reports = packs
      .map((pack) => reportOf(contentsOf(pack, trail)))
      .filter(({ sections }) =>
        sections.some(({ blocks }) => blocks.some((block) => block.kind === "bars")),
      );
    expect(reports.length).toBeGreaterThan(0);
    for (const report of reports) {
      const { pages } = pagesOf(report);
      const withKey = pages.filter((page) =>
        page.some((mark) => mark.kind === "text" && mark.text.endsWith(", by month")),
      );
      expect(withKey).toHaveLength(1);
      const bars = (marks: typeof pages) =>
        marks.flat().filter((mark) => mark.kind === "box" && mark.height === 12).length;
      expect(bars(withKey)).toBeGreaterThan(0);
      expect(bars(withKey)).toBe(bars(pages));
    }
  });

  it("never leaves a table's headings alone at the foot of a page in the PDF", () => {
    for (const pack of packs) {
      for (const page of pagesOf(reportOf(contentsOf(pack, trail))).pages) {
        // The last two marks are the page's foot. A line under headings is the thicker one.
        const last = page.at(-3);
        expect(last?.kind === "box" && last.height === 1.2).toBe(false);
      }
    }
  });

  it("gives every row a value for every column", () => {
    for (const pack of packs) {
      for (const { columns, rows } of sheetsOf(contentsOf(pack, trail))) {
        for (const row of rows) expect(row).toHaveLength(columns.length);
      }
    }
  });

  it("names each approval on both tabs, once", () => {
    const [pack] = packs;
    if (!pack) throw new Error("the demo has no pack");
    const sheets = sheetsOf(contentsOf(pack, trail));
    const ids = sheets.find((sheet) => sheet.name === "Approvals")?.rows.map((row) => row[0]) ?? [];
    const inDecisions = sheets
      .find((sheet) => sheet.name === "Decisions")
      ?.rows.map((row) => row[13]);
    expect(new Set(ids).size).toBe(ids.length);
    for (const id of ids) expect(inDecisions).toContain(id);
  });

  it("lists each file's fingerprint, and makes the same files again", async () => {
    const pack = packs.find((one) => one.policy);
    if (!pack) throw new Error("the demo has no pack for one policy");
    const first = await makePackFiles(pack, trail);
    const manifest = first.files.find((file) => file.name === "manifest.json");
    const listed = JSON.parse(new TextDecoder().decode(manifest?.bytes)).files;
    expect(listed).toHaveLength(3);
    for (const { name, sha256 } of listed) {
      const file = first.files.find((one) => one.name === name);
      expect(file && (await sha256Of(file.bytes))).toBe(sha256);
    }
    const again = await makePackFiles(pack, trail);
    expect(again.files.map((file) => file.sha256)).toEqual(first.files.map((file) => file.sha256));
    expect(first.zipName).toMatch(/^evidence-\d{4}-\d\d-\d\d-to-\d{4}-\d\d-\d\d-[a-z-]+\.zip$/);
  });
});

describe("validatePacksSearch", () => {
  it("keeps a pack and its tab, and drops anything else", () => {
    expect(validatePacksSearch({ pack: "pack-3", view: "files", create: true })).toEqual({
      pack: "pack-3",
      view: "files",
    });
    expect(validatePacksSearch({ pack: "../x", view: "files" })).toEqual({});
    expect(validatePacksSearch({ create: true })).toEqual({ create: true });
    expect(validatePacksSearch({ status: "failed" })).toEqual({ status: "failed" });
    expect(validatePacksSearch({ status: "all" })).toEqual({});
    expect(validatePacksSearch({ q: 2026 })).toEqual({ q: "2026" });
    expect(validatePacksSearch({ q: "" })).toEqual({});
    expect(validatePacksSearch({ status: "building" })).toEqual({});
  });
});
