import type { MonthCounts } from "../utils/report";

const parts = [
  { key: "blocked", label: "Blocked", color: "var(--color-chart-3)" },
  { key: "flagged", label: "Flagged", color: "var(--color-chart-2)" },
  { key: "pending", label: "Sent for approval", color: "var(--color-asked-text)" },
] as const;

/** A bar for each month. Its numbers are in words too, for anyone who can't see the bars. */
export function MonthBars({ months }: { months: MonthCounts[] }) {
  const sumOf = (month: MonthCounts) => month.blocked + month.flagged + month.pending;
  const most = Math.max(1, ...months.map(sumOf));
  const width = 480;
  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-wrap gap-4 text-sm text-ink-muted">
        {parts.map(({ key, label, color }) => (
          <li key={key} className="flex items-center gap-1.5">
            <svg aria-hidden="true" className="size-2.5">
              <rect width="100%" height="100%" rx="2" fill={color} />
            </svg>
            {label}
          </li>
        ))}
      </ul>
      <ul className="flex flex-col gap-1.5">
        {months.map((month) => {
          let x = 0;
          return (
            <li key={month.label} className="flex items-center gap-3">
              <span className="w-18 shrink-0 text-sm text-ink-muted">{month.label}</span>
              <svg
                role="img"
                aria-label={parts.map(({ key, label }) => `${month[key]} ${label}`).join(", ")}
                viewBox={`0 0 ${width} 16`}
                preserveAspectRatio="none"
                className="h-4 max-w-120 min-w-0 flex-1"
              >
                {parts.map(({ key, color }) => {
                  const size = (month[key] / most) * width;
                  const at = x;
                  x += size;
                  return size > 0 ? (
                    <rect key={key} x={at} width={Math.max(1, size - 2)} height="16" fill={color} />
                  ) : null;
                })}
              </svg>
              <span className="text-sm text-ink">{sumOf(month)}</span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
