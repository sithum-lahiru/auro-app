import type { DemoPack, TrailRecord } from "../../../shared/services/demo/trail-types";
import { type Mark, pdfOf } from "../../../shared/services/files/pdf";
import { xlsxOf, xlsxType } from "../../../shared/services/files/xlsx";
import { bytesOf, type FileEntry, sha256Of, zipOf } from "../../../shared/services/files/zip";
import { packText } from "../../../shared/utils/pack-label";
import { contentsOf, organization, policyNameOf, reportOf } from "../utils/report";
import { pagesOf } from "../utils/report-pages";
import { type EvidenceSheet, jsonOf, sheetsOf } from "../utils/sheets";

export type PackFile = FileEntry & { type: string; sha256: string };
export type PackFiles = {
  zipName: string;
  zip: Uint8Array<ArrayBuffer>;
  files: PackFile[];
  /** For the previews. */
  pages: Mark[][];
  sheets: EvidenceSheet[];
};

/** The pack's name as a file's, such as "evidence-2026-11-01-to-2026-11-30". */
export function slugOf(pack: DemoPack) {
  const policy = pack.policy
    ? `-${pack.policy.name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`
    : "";
  return `evidence-${pack.from}-to-${pack.to}${policy}`;
}

/** Makes a pack's real files, in the browser. Nothing is sent anywhere. */
export async function makePackFiles(pack: DemoPack, trail: TrailRecord[]): Promise<PackFiles> {
  const contents = contentsOf(pack, trail);
  const sheets = sheetsOf(contents);
  const { pages, bookmarks } = pagesOf(reportOf(contents));
  const at = new Date(pack.createdAt);
  const made: Omit<PackFile, "sha256">[] = [
    {
      name: "report.pdf",
      type: "application/pdf",
      bytes: pdfOf(pages, { title: `AI evidence pack, ${packText(pack)}`, bookmarks, at }),
    },
    { name: "evidence.xlsx", type: xlsxType, bytes: await xlsxOf(sheets, at) },
    { name: "evidence.json", type: "application/json", bytes: bytesOf(jsonOf(sheets)) },
  ];
  const files = await Promise.all(
    made.map(async (file) => ({ ...file, sha256: await sha256Of(file.bytes) })),
  );
  const manifest = bytesOf(
    `${JSON.stringify(
      {
        pack: slugOf(pack),
        organization,
        policy: policyNameOf(pack),
        from: pack.from,
        to: pack.to,
        created: pack.createdAt,
        times: "UTC",
        rows: Object.fromEntries(sheets.map(({ name, rows }) => [name, rows.length])),
        files: files.map(({ name, sha256 }) => ({ name, sha256 })),
      },
      null,
      2,
    )}\n`,
  );
  files.push({
    name: "manifest.json",
    type: "application/json",
    bytes: manifest,
    sha256: await sha256Of(manifest),
  });
  return { zipName: `${slugOf(pack)}.zip`, zip: await zipOf(files, at), files, pages, sheets };
}
