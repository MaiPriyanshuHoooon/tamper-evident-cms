// Times are stored in UTC and shown in IST (NFR-INT-02).

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const IST_OFFSET_MS = (5 * 60 + 30) * 60 * 1000;
const two = (n: number) => String(n).padStart(2, "0");

/** Shifts a UTC instant so that its getUTC* fields read as IST. */
function istFields(iso: string): Date | null {
  const t = Date.parse(iso);
  return Number.isNaN(t) ? null : new Date(t + IST_OFFSET_MS);
}

/** `09 Dec 2026 11:47:12` in IST. Text that is not a time is shown as it is. */
export function formatDateTime(iso: string): string {
  const d = istFields(iso);
  if (!d) return iso;
  return `${two(d.getUTCDate())} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()} ${two(d.getUTCHours())}:${two(d.getUTCMinutes())}:${two(d.getUTCSeconds())}`;
}

/** The time in IST as a `datetime-local` field writes it: `2026-12-09T11:47:12`. */
export const istLocal = (d: Date) => new Date(d.getTime() + IST_OFFSET_MS).toISOString().slice(0, 19);

/** The last day, in IST, of a period that ends just before `until`: `08 Jan 2027`. */
export const lastDay = (until: string) => formatDateTime(new Date(Date.parse(until) - 1000).toISOString()).slice(0, 11);

/** A calendar date `2027-02-05` as `05 Feb 2027`. It has no time zone, so it is not shifted. */
export function formatDate(date: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  const month = m && MONTHS[Number(m[2]) - 1];
  return m && month ? `${m[3]} ${month} ${m[1]}` : date;
}

/** `Wednesday, 9 December 2026` in IST. */
export function formatToday(now: Date): string {
  return new Intl.DateTimeFormat("en-GB", {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "Asia/Kolkata",
  }).format(now);
}

/** `a3f9…02be`. */
export function shortHash(hash: string): string {
  return hash.length <= 9 ? hash : `${hash.slice(0, 4)}…${hash.slice(-4)}`;
}

export function initials(name: string): string {
  const parts = name.split(/[\s.]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? "") : "")).toUpperCase();
}

/** The other way round: `09 Dec 2026 11:47:12` as `2026-12-09T11:47:12`, a day alone as `2026-12-09`. Null for other text. */
export function shownTime(text: string): string | null {
  const m = /^(\d{2}) ([A-Z][a-z]{2}) (\d{4})(?: (\d{2}:\d{2}(?::\d{2})?))?/.exec(text);
  const month = m ? MONTHS.indexOf(m[2]!) + 1 : 0;
  return m && month ? `${m[3]}-${two(month)}-${m[1]}${m[4] ? `T${m[4]}` : ""}` : null;
}
