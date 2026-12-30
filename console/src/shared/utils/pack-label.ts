import { formatDate } from "./format";

/** The days a pack covers, such as "1 Nov, 2026 to 30 Nov, 2026". */
export function periodText({ from, to }: { from: string; to: string }) {
  return from === to ? formatDate(from) : `${formatDate(from)} to ${formatDate(to)}`;
}

/** A pack in a sentence: its policy when it has one, and its days. */
export function packText(pack: { from: string; to: string; policy?: { name: string } }) {
  return pack.policy ? `${pack.policy.name}, ${periodText(pack)}` : periodText(pack);
}
