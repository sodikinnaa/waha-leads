import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

/** 6282212345678 -> +62 822-1234-5678 */
export function formatPhone(p: string) {
  if (!p) return "";
  if (!p.startsWith("62")) return p;
  const rest = p.slice(2);
  const parts = [rest.slice(0, 3), rest.slice(3, 7), rest.slice(7)].filter(Boolean);
  return "+62 " + parts.join("-");
}

const rtf = new Intl.RelativeTimeFormat("id", { numeric: "auto" });

/** Unix detik -> "3 jam yang lalu". 0 -> "". */
export function relativeTime(unix: number, now = Date.now()) {
  if (!unix) return "";
  const diff = unix * 1000 - now;
  const abs = Math.abs(diff);
  const min = 60_000,
    hour = 60 * min,
    day = 24 * hour;
  if (abs < hour) return rtf.format(Math.round(diff / min), "minute");
  if (abs < day) return rtf.format(Math.round(diff / hour), "hour");
  if (abs < 30 * day) return rtf.format(Math.round(diff / day), "day");
  return new Date(unix * 1000).toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" });
}

export function formatDateTime(unix: number) {
  return new Date(unix * 1000).toLocaleString("id-ID", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** Tanggal hari ini di WIB, format YYYY-MM-DD. */
export function todayWIB() {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date());
}

export function addDays(ymd: string, n: number) {
  const d = new Date(ymd + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** Selisih hari: positif = sudah lewat. */
export function daysOverdue(ymd: string, today = todayWIB()) {
  const a = Date.parse(ymd + "T00:00:00Z");
  const b = Date.parse(today + "T00:00:00Z");
  return Math.round((b - a) / 86_400_000);
}

export function formatDate(ymd: string) {
  if (!ymd) return "";
  return new Date(ymd + "T00:00:00Z").toLocaleDateString("id-ID", { day: "numeric", month: "short", timeZone: "UTC" });
}
