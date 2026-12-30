// Isi ruang chat sebagai Markdown, untuk ditempel ke AI (ChatGPT, Claude, dll.).
// Nomor HP kontak tidak disertakan; ID leads cukup untuk mengenalinya.

import { statusLabel, type InboxChat, type InboxMessage, type Lead } from "@/lib/api";
import { isGroup } from "./identity";
import { clock, dayOf } from "./time";

const fullDay = (unix: number) =>
  new Date(unix * 1000).toLocaleDateString("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long", year: "numeric" });

const oneLine = (s: string) => s.replace(/\s+/g, " ").trim();
const quoted = (s: string) => s.split(/\r?\n/).map((l) => `> ${l}`.trimEnd()).join("\n");

function media(m: InboxMessage) {
  const t = m.media_type ?? "";
  const kind = t.includes("webp") ? "stiker" : t.startsWith("image/") ? "gambar" : t.startsWith("video/") ? "video" : t.startsWith("audio/") ? "suara" : t === "application/pdf" ? "PDF" : "lampiran";
  return `[${kind}${m.media_name ? `: ${oneLine(m.media_name)}` : ""}]`;
}

export function chatMarkdown(chat: InboxChat, lead: Lead | null, messages: InboxMessage[]) {
  const group = isGroup(chat);
  const name = oneLine(lead?.name || chat.lead_name || chat.name || "") || (group ? "Grup tanpa nama" : "Kontak tanpa nama");
  const out = [`# Chat WhatsApp: ${name}`, ""];
  if (lead) {
    out.push(`- ID leads: ${lead.id}`, `- Status: ${statusLabel(lead.status)}`);
    if (lead.category) out.push(`- Label: ${oneLine(lead.category)}`);
    if (lead.next_followup) out.push(`- Jadwal follow up: ${lead.next_followup}`);
  }
  out.push(`- Isi: ${messages.length} pesan terakhir, waktu WIB`);
  out.push(group ? "- **Kami** = nomor kita; lainnya anggota grup" : `- **Kami** = pihak kita (CS, AI, atau pesan otomatis); **Kontak** = ${name}`);
  if (lead?.notes.trim()) out.push("", "## Catatan internal", "", quoted(lead.notes.trim()));

  let day = "";
  for (const m of messages) {
    if (dayOf(m.ts) !== day) {
      day = dayOf(m.ts);
      out.push("", `## ${fullDay(m.ts)}`);
    }
    const who = m.from_me ? "Kami" : group ? oneLine(m.sender_name ?? "") || "Anggota grup" : "Kontak";
    out.push("", `**${who}** (${clock(m.ts)})`, "");
    if (m.quote) {
      const from = m.quote.from === "me" ? " Kami" : m.quote.from === "contact" ? (group ? " anggota grup" : " Kontak") : "";
      out.push(`_Membalas pesan${from}: "${oneLine(m.quote.body) || "[media]"}"_`, "");
    }
    // Dikutip per baris supaya isi pesan tidak terbaca sebagai judul atau daftar.
    const body = [m.has_media ? media(m) : "", m.body.trim()].filter(Boolean).join("\n");
    out.push(quoted(body || "[pesan kosong atau tidak didukung]"));
  }
  return out.join("\n") + "\n";
}
