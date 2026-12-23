// Format waktu chat, selalu WIB.

const WIB = "Asia/Jakarta";
export const dayOf = (unix: number) => new Intl.DateTimeFormat("en-CA", { timeZone: WIB }).format(new Date(unix * 1000));
export const clock = (unix: number) =>
  new Date(unix * 1000).toLocaleTimeString("id-ID", {
    timeZone: WIB,
    hour: "2-digit",
    minute: "2-digit",
  });

function daysAgo(unix: number) {
  const a = new Date(dayOf(unix) + "T00:00:00Z").getTime();
  const b = new Date(dayOf(Date.now() / 1000) + "T00:00:00Z").getTime();
  return Math.round((b - a) / 86_400_000);
}

/** Waktu di daftar chat: jam (hari ini), "Kemarin", nama hari, atau tanggal. */
export function listTime(unix: number) {
  if (!unix) return "";
  const d = daysAgo(unix);
  if (d <= 0) return clock(unix);
  if (d === 1) return "Kemarin";
  if (d < 7)
    return new Date(unix * 1000).toLocaleDateString("id-ID", {
      timeZone: WIB,
      weekday: "long",
    });
  return new Date(unix * 1000).toLocaleDateString("id-ID", {
    timeZone: WIB,
    day: "2-digit",
    month: "2-digit",
    year: "2-digit",
  });
}

/** Pemisah tanggal di ruang chat. */
export function dayLabel(unix: number) {
  const d = daysAgo(unix);
  if (d <= 0) return "Hari ini";
  if (d === 1) return "Kemarin";
  return new Date(unix * 1000).toLocaleDateString("id-ID", {
    timeZone: WIB,
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}
