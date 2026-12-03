// Date formatting that reads the same everywhere. `toLocaleString()` gave
// "9/3/2026, 7:04:00 PM" — ambiguous (3 Sep or 9 Mar?) and noisy.

const dateFmt = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  year: "numeric",
});

const dateTimeFmt = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

const dayMonthFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" });

const fullFmt = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

/** "3 Sep" (the shortest form, e.g. a card's corner) */
export const formatDayMonth = (iso: string) => dayMonthFmt.format(new Date(iso));

/** "Today", "Yesterday" (by this browser's calendar day), else "3 Sep". */
export const formatRelativeDay = (iso: string, now: Date = new Date()) => {
  const d = new Date(iso);
  const startOf = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  // Whole days between the two calendar days (rounded: a daylight-saving day is 23 or 25 hours).
  const days = Math.round((startOf(now) - startOf(d)) / 86_400_000);
  if (days === 0) return "Today";
  if (days === 1) return "Yesterday";
  return dayMonthFmt.format(d);
};

/** "3 Sep 2026, 19:04" */
export const formatFull = (iso: string) => fullFmt.format(new Date(iso));

/** "3 Sep 2026" */
export const formatDate = (iso: string) => dateFmt.format(new Date(iso));

/** "3 Sep, 19:04" */
export const formatDateTime = (iso: string) => dateTimeFmt.format(new Date(iso));

/** Dollars to at most 4 decimals, so $0.0398 is not shown as $0.04 and $0.42
 *  is not "0.4200". Used for prices shown before spending. */
export const formatUsd = (n: number) => `$${Number(n.toFixed(4))}`;

/** Dollars to cents, for totals on the dashboard (an exact price before spending uses formatUsd). */
export const formatUsdCents = (n: number) => `$${n.toFixed(2)}`;

