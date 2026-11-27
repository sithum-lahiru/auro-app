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

/** How long an approval has waited at `clock`, as "21 min", "3 h" or "2 d". */
export function waitingAge(requestedAt: string, clock: Date) {
  const minutes = Math.floor((clock.getTime() - Date.parse(requestedAt)) / 60_000);
  if (minutes < 1) {
    return "under a minute";
  }
  if (minutes < 60) {
    return `${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours} h` : `${Math.floor(hours / 24)} d`;
}
