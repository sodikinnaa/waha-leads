// Logika murni balasan cepat: kapan picker terbuka, saringan, dan isian.

import { renderTemplate, type Lead, type QuickReply } from "@/lib/api";

export type Fill = Pick<Lead, "name" | "category" | "address" | "phone">;

/** "/" di awal kotak ketik diikuti shortcut (belum ada spasi); null = bukan. */
export function quickQuery(text: string): string | null {
  const m = /^\/([a-z0-9-]*)$/i.exec(text);
  return m ? m[1].toLowerCase() : null;
}

/** Yang shortcut-nya diawali query dulu, lalu yang mengandungnya. */
export function matchQuick(list: QuickReply[], query: string) {
  const starts = list.filter((r) => r.shortcut.startsWith(query));
  return [...starts, ...list.filter((r) => !r.shortcut.startsWith(query) && r.shortcut.includes(query))];
}

export const fillQuick = (body: string, fill: Fill) => renderTemplate(body, fill);
