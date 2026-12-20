// Number, time and size formatting. Every function accepts null/undefined/NaN and answers "—" for them.

export const DASH = "—";
const UNITS = ["", "k", "M", "B", "T"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function bad(n: number | null | undefined): n is null | undefined {
  return n === null || n === undefined || !Number.isFinite(n);
}

function trimZeros(s: string): string {
  return s.includes(".") ? s.replace(/\.?0+$/, "") : s;
}

/** Compact count: 999 → "999", 12345 → "12.3k", 1234567 → "1.23M", 9007199254740991 → "9007.2T". */
export function compact(n: number | null | undefined): string {
  if (bad(n)) return DASH;
  const sign = n < 0 ? "-" : "";
  let v = Math.abs(n);
  if (v < 1000) return sign + trimZeros(v.toFixed(Number.isInteger(v) ? 0 : 1));
  let u = 0;
  while (v >= 1000 && u < UNITS.length - 1) {
    v /= 1000;
    u++;
  }
  const digits = v < 10 ? 2 : v < 100 ? 1 : v < 1000 ? 0 : 1;
  let text = v.toFixed(digits);
  if (Number(text) >= 1000 && u < UNITS.length - 1) {
    u++;
    text = (v / 1000).toFixed(2);
  }
  return sign + trimZeros(text) + UNITS[u];
}

/** Full integer with thousands separators: 1702 → "1,702". */
export function int(n: number | null | undefined): string {
  if (bad(n)) return DASH;
  return Math.round(n).toLocaleString("en-US");
}

/** A rate 0..1 as a percentage with one decimal: 0.1704 → "17.0%". */
export function pct(rate: number | null | undefined, digits = 1): string {
  if (bad(rate)) return DASH;
  return `${(rate * 100).toFixed(digits)}%`;
}

/** Fixed decimals, for χ² and means. */
export function fixed(n: number | null | undefined, digits = 1): string {
  if (bad(n)) return DASH;
  return n.toFixed(digits);
}

/** Duration in seconds: 59 → "59s", 600 → "10m", 90 → "1m 30s", 3725 → "1h 2m", 90000 → "1d 1h". */
export function duration(sec: number | null | undefined): string {
  if (bad(sec)) return DASH;
  const t = Math.max(0, Math.round(sec));
  if (t < 60) return `${t}s`;
  const d = Math.floor(t / 86400);
  const h = Math.floor((t % 86400) / 3600);
  const m = Math.floor((t % 3600) / 60);
  const rest = t % 60;
  if (d > 0) return h ? `${d}d ${h}h` : `${d}d`;
  if (h > 0) return m ? `${h}h ${m}m` : `${h}h`;
  return rest ? `${m}m ${rest}s` : `${m}m`;
}

/** Bytes in binary units: 18350080 → "17.5 MiB". */
export function bytes(n: number | null | undefined): string {
  if (bad(n)) return DASH;
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let v = n;
  let u = 0;
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024;
    u++;
  }
  return `${u === 0 ? v : v.toFixed(1)} ${units[u]}`;
}

/** Milliseconds with sensible precision: 0.4 → "0.4 ms", 212 → "212 ms". */
export function ms(n: number | null | undefined): string {
  if (bad(n)) return DASH;
  return `${n < 10 ? n.toFixed(1) : Math.round(n)} ms`;
}

function parse(iso: string | null | undefined): Date | null {
  if (!iso) return null;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

const pad = (n: number): string => String(n).padStart(2, "0");

/** "Dec 14" from a `YYYY-MM-DD` day (no time zone shift: days are already local to tz_offset). */
export function dayLabel(date: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) return date;
  return `${MONTHS[Number(m[2]) - 1] ?? "?"} ${Number(m[3])}`;
}

/** Local "Dec 20, 13:36". */
export function dateTime(iso: string | null | undefined): string {
  const d = parse(iso);
  if (!d) return DASH;
  return `${MONTHS[d.getMonth()]} ${d.getDate()}, ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** Local "Dec 20, 2026". */
export function date(iso: string | null | undefined): string {
  const d = parse(iso);
  if (!d) return DASH;
  return `${MONTHS[d.getMonth()]} ${d.getDate()}, ${d.getFullYear()}`;
}

/** Local "13:36". */
export function clock(d: Date): string {
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** "UTC+8", "UTC−5:30", "UTC" for an offset in minutes. */
export function utcLabel(offsetMinutes: number): string {
  if (offsetMinutes === 0) return "UTC";
  const sign = offsetMinutes > 0 ? "+" : "−";
  const a = Math.abs(offsetMinutes);
  const h = Math.floor(a / 60);
  const m = a % 60;
  return `UTC${sign}${h}${m ? `:${pad(m)}` : ""}`;
}

/** "just now", "42s ago", "3m ago", "5h ago", "2d ago"; future times read "in 3m". */
export function relative(iso: string | null | undefined, now: number = Date.now()): string {
  const d = parse(iso);
  if (!d) return DASH;
  const diff = Math.round((now - d.getTime()) / 1000);
  const a = Math.abs(diff);
  if (a < 5) return "just now";
  const text =
    a < 60
      ? `${a}s`
      : a < 3600
        ? `${Math.floor(a / 60)}m`
        : a < 86400
          ? `${Math.floor(a / 3600)}h`
          : `${Math.floor(a / 86400)}d`;
  return diff >= 0 ? `${text} ago` : `in ${text}`;
}

/** "mm:ss" or "h:mm:ss" countdown. */
export function countdown(sec: number): string {
  const t = Math.max(0, Math.floor(sec));
  const h = Math.floor(t / 3600);
  const m = Math.floor((t % 3600) / 60);
  return h ? `${h}:${pad(m)}:${pad(t % 60)}` : `${m}:${pad(t % 60)}`;
}

/** Local `YYYY-MM-DD` for a Date. */
export function isoDay(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** Signed delta text: +3, −2, 0. */
export function signed(n: number): string {
  if (n > 0) return `+${int(n)}`;
  if (n < 0) return `−${int(-n)}`;
  return "0";
}

/** Truncates to n code points with an ellipsis. */
export function truncate(text: string, n: number): string {
  const chars = Array.from(text);
  return chars.length > n ? `${chars.slice(0, n - 1).join("")}…` : text;
}
