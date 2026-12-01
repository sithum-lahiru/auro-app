/**
 * Today's change on yesterday, as "+25%", "−10%" or "0%", rounded to a whole
 * percent. With nothing yesterday, there's no change to show, rather than an
 * infinite one.
 */
export function changeLabel(today: number, yesterday: number) {
  if (yesterday === 0) {
    return undefined;
  }
  const percent = Math.round(((today - yesterday) / yesterday) * 100);
  if (percent > 0) {
    return `+${percent}%`;
  }
  return percent < 0 ? `−${-percent}%` : "0%";
}
