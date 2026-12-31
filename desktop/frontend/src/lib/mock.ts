// Data contoh untuk mengerjakan tampilan di browser. Semua nama dan nomor fiktif.
import {
  type QuickReply, SavedFile, STATUSES, queueable, renderTemplate } from "./api";
import type { OptOut, Handler, HandlerRef, AutoReply, ReplyConfig, ReplyNumber, ReplyPause, ReplyStatus, InsightConfig, InsightStatus, LeadInsight, AIPreset, AIProvider, FollowUpConfig, FollowUpDraft, FollowUpStatus, Persona, Account, Api, InboxChat, InboxMessage, AutoEvent, AutoSendConfig, AutoSendNumber, AutoSendStatus, Lead, LeadPatch, Message, NumberCheck, NumberPlan, RecapConfig, ServerInfo, Status, Template } from "./api";

import { mockForms } from "./mock-forms";

const now = Math.floor(Date.now() / 1000);
const H = 3600;
const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date());
const day = (n: number) => {
  const d = new Date(today + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};

const names = [
  "Bimbel Cahaya Ilmu", "Kursus Bahasa Lentera", "Les Privat Pelangi", "Bimbel Juara Kedaton",
  "Rumah Belajar Nusa", "Kursus Komputer Delta", "Bimbel Prima Rajabasa", "English Corner Way Halim",
  "Lembaga Kursus Sinar", "Bimbel Garuda Cendekia", "Kursus Menjahit Melati", "Les Matematika Pintar",
  "Bimbel Bintang Sukarame", "Kursus Mengemudi Lancar", "Akademi Musik Nada", "Bimbel Tunas Bangsa",
  "Kursus Desain Kreasi", "Les Calistung Ceria", "Bimbel Mitra Prestasi", "Kursus Bahasa Arab Hikmah",
  "Bimbel Puncak Ilmu", "Sanggar Tari Lestari", "Kursus Akuntansi Teliti", "Bimbel Gemilang Kemiling",
];
const catOf = (n: string) =>
  n.startsWith("Bimbel") ? "Bimbel" : n.startsWith("Les") ? "Les privat" : n.includes("Bahasa") || n.includes("English") ? "Kursus bahasa" : n.includes("Komputer") || n.includes("Desain") ? "Kursus komputer" : "Kursus";
const plan: [Status, number, number, number][] = [
  // status, follow up (hari dari sekarang, 99 = kosong), jam sejak masuk, jam sejak keluar
  ["minat", 0, 20, 22], ["membalas", -2, 50, 52], ["minat", -1, 30, 26], ["sudah_dichat", 0, 0, 72],
  ["belum_dichat", 99, 0, 0], ["membalas", 0, 4, 5], ["deal", 99, 120, 118], ["tidak_minat", 99, 200, 210],
  ["sudah_dichat", 2, 0, 30], ["belum_dichat", 99, 0, 0], ["minat", 3, 70, 69], ["belum_dichat", 99, 0, 0],
  ["sudah_dichat", -3, 0, 100], ["belum_dichat", 99, 0, 0], ["membalas", 1, 10, 12], ["belum_dichat", 99, 0, 0],
  ["sudah_dichat", 99, 0, 8], ["belum_dichat", 99, 0, 0], ["minat", -4, 140, 150], ["belum_dichat", 99, 0, 0],
  ["sudah_dichat", 5, 0, 48], ["belum_dichat", 99, 0, 0], ["membalas", 99, 2, 3], ["belum_dichat", 99, 0, 0],
];

let leads: Lead[] = names.map((name, i) => {
  const [status, fu, inH, outH] = plan[i];
  return {
    id: i + 1,
    phone: "628" + String(1271000000 + ((i * 48271) % 899999999)),
    name,
    category: catOf(name),
    address: ["Rajabasa", "Kedaton", "Way Halim", "Sukarame", "Kemiling"][i % 5] + ", Bandar Lampung",
    source: i === 22 ? "whatsapp_masuk" : "google_maps",
    status,
    notes: status === "minat" ? `${day(-2)}: tanya harga paket absensi + tagihan SPP` : "",
    next_followup: fu === 99 ? "" : day(fu),
    last_inbound_at: inH ? now - inH * H : 0,
    last_outbound_at: outH ? now - outH * H : 0,
    wa_server: inH || outH ? "vps1" : "",
    wa_session: inH || outH ? (i % 3 === 2 && i !== 14 ? "nomor2" : "nomor1") : "",
    wa_check: inH || outH ? "ok" : i % 7 === 3 ? "invalid" : i % 2 ? "ok" : "",
    // Sebagian calon leads sudah dipasangi pesan, sebagian belum, supaya
    // filter "Belum ada pesan" ada bedanya di mode contoh.
    draft:
      !inH && !outH && status === "belum_dichat" && i % 3 === 0
        ? `Halo Kak ${name}, perkenalkan saya dari Contoh Usaha. Kami bantu ${catOf(name)} punya sistem absensi & pembayaran online. Boleh saya kirim info singkatnya?`
        : "",
  };
});

const byAccount = (l: Lead, server: string, session: string) =>
  !session || (session === "-" ? !l.wa_session : l.wa_session === session && (!server || l.wa_server === server));

const messages: Record<number, Message[]> = {
  1: [
    { server: "vps1", session: "nomor1", chat_id: "", from_me: true, ts: now - 22 * H,
      body: "Selamat siang Kak, saya lihat Bimbel Cahaya Ilmu di Google Maps. Boleh tanya, urusan admin mana yang paling makan waktu: absensi, hitung honor tutor, atau tagihan SPP?" },
    { server: "vps1", session: "nomor1", chat_id: "", from_me: false, ts: now - 20 * H,
      body: "Tagihan SPP kak, sering telat dan nyatetnya manual di buku" },
    { server: "vps1", session: "nomor1", chat_id: "", from_me: true, ts: now - 20 * H + 600,
      body: "Kami ada sistem yang kirim pengingat SPP otomatis ke orang tua lewat WhatsApp. Boleh saya tunjukkan 10 menit?" },
    { server: "vps1", session: "nomor1", chat_id: "", from_me: false, ts: now - 19 * H,
      body: "Boleh, kisaran harganya berapa ya?" },
  ],
};

let accounts: Account[] = [
  { server: "vps1", session: "nomor1", status: "WORKING", phone: "6281200000001", push_name: "Contoh Usaha", error: "", webhook: "on", chat_store: "on" },
  { server: "vps1", session: "nomor2", status: "WORKING", phone: "6281200000002", push_name: "Contoh Usaha CS", error: "", webhook: "on", chat_store: "off" },
  { server: "vps1", session: "nomor3", status: "SCAN_QR_CODE", phone: "", push_name: "", error: "", webhook: "outdated", chat_store: "no_full_sync" },
];

let servers: ServerInfo[] = [
  { name: "vps1", url: "http://waha:3000", api_key_hint: "…9f2c", has_api_key: true, created_at: now - 86400 * 3, webhook: true },
];

let templates: Template[] = [
  { id: 1, name: "Sapaan pertama", body: "Halo Kak {nama}, perkenalkan saya dari Contoh Usaha. Kami bantu {kategori} punya sistem absensi & pembayaran online. Boleh saya kirim info singkatnya?" },
  { id: 2, name: "Tawaran demo", body: "Selamat siang Kak {nama}, boleh minta waktu 10 menit untuk demo sistemnya?" },
];
let quickReplies: QuickReply[] = [
  { id: 1, shortcut: "salam", body: "Halo Kak {nama}, terima kasih sudah membalas. Ada yang bisa saya bantu?" },
  { id: 2, shortcut: "demo", body: "Boleh Kak, kapan ada waktu 10 menit untuk demo sistemnya?" },
  { id: 3, shortcut: "konfirmasi", body: "Saya konfirmasi datanya ya Kak: {nama}, {alamat}, nomor {nomor}." },
];
const aiPresets: AIPreset[] = [
  { kind: "gemini", label: "Google Gemini", base_url: "https://generativelanguage.googleapis.com/v1beta/openai" },
  { kind: "openai", label: "OpenAI", base_url: "https://api.openai.com/v1" },
  { kind: "anthropic", label: "Anthropic Claude", base_url: "https://api.anthropic.com/v1" },
  { kind: "openrouter", label: "OpenRouter", base_url: "https://openrouter.ai/api/v1" },
  { kind: "deepseek", label: "DeepSeek", base_url: "https://api.deepseek.com" },
  { kind: "custom", label: "Custom", base_url: "" },
];
let aiProviders: AIProvider[] = [
  { id: 1, name: "Gemini kantor", kind: "gemini", kind_label: "Google Gemini", base_url: aiPresets[0].base_url, api_key_hint: "…a1b2", model: "model-contoh-a", main: true, status: "ok", latency_ms: 820, checked_at: now - 600, price_in: 0.3, price_out: 2.5 },
  { id: 2, name: "OpenRouter cadangan", kind: "openrouter", kind_label: "OpenRouter", base_url: aiPresets[3].base_url, api_key_hint: "…c3d4", model: "model-contoh-b", main: false, status: "error", error: "saldo atau kuota penyedia habis (402)", latency_ms: 310, checked_at: now - 7200, price_in: null, price_out: null },
];
let personas: Persona[] = [
  { id: 1, name: "Konsultan ramah", instructions: "Kamu konsultan yang hangat dan sabar. Sapa dengan nama, lanjutkan topik terakhir, lalu ajukan satu pertanyaan ringan. Maksimal 3 kalimat.", facts: "Program: [isi nama program]\nBiaya: [isi biaya]" },
];
let insightCfg: InsightConfig = { enabled: false, include_inbound: false, daily_limit: 200 };
let optOuts: OptOut[] = [
  { phone: "6281200000901", name: "Ibu Wulan", at: now - 3600, body: "Gak usah kirim brosur lagi kak, saya mau daftar", review: true },
  { phone: "6281200000902", name: "Pak Joko", at: now - 86400, body: "STOP", review: false },
];
let insights: LeadInsight[] = [
  {
    lead_id: 1, name: "Ibu Rina", phone: "6281234567890", label: "Orang tua", status: "membalas", session: "nomor1", score: 78, opt_out: false, needs_human: true,
    reasons: [{ label: "Pernah membalas", points: 10 }, { label: "Siap membeli (keyakinan AI 95%)", points: 38 }, { label: "Ditandai Minat", points: 15 }, { label: "Aktif mengobrol, 9 pesan", points: 15 }],
    insight: { intent: "siap_beli", confidence: 0.95, evidence: "saya mau daftar untuk anak saya", stage: "siap_beli", summary: "Ibu Rina mencari bimbel untuk anak kelas 6 dan sudah setuju dengan jadwal Sabtu.", facts: [{ kind: "kebutuhan", text: "Anak kelas 6" }, { kind: "jadwal", text: "Bisa hari Sabtu pagi" }], next_action: "Kirim cara pendaftaran dan pembayaran", handover_reason: "Siap membeli.", source: "ai", model: "model-contoh-a", updated_at: now - 600 },
    history: [{ msg_ts: now - 700, intent: "siap_beli", confidence: 0.95, evidence: "saya mau daftar untuk anak saya", source: "ai" }, { msg_ts: now - 90000, intent: "tanya_harga", confidence: 0.9, evidence: "berapa biayanya?", source: "ai" }],
  },
  {
    lead_id: 2, name: "Dimas", phone: "6281234567891", label: "Siswa", status: "membalas", session: "nomor1", score: 41, opt_out: false, needs_human: false,
    reasons: [{ label: "Pernah membalas", points: 10 }, { label: "Menanyakan harga (keyakinan AI 100%)", points: 25 }, { label: "Membalas dalam 7 hari terakhir", points: 6 }],
    insight: { intent: "tanya_harga", confidence: 1, evidence: "sebulan berapa kak?", stage: "penjajakan", summary: "Dimas menanyakan biaya per bulan.", facts: [], next_action: "Jawab biaya, lalu tawarkan kelas percobaan", source: "ai", model: "model-contoh-a", updated_at: now - 90000 },
  },
];
const insightStatus = (): InsightStatus => ({ config: { ...insightCfg }, leads: insights, total: insights.length, analyzed_today: 2 });
let followCfg: FollowUpConfig = { enabled: false, auto: false, persona_id: 1, scope: "semua", include_inbound: false, days: [2, 4, 7], start_hour: 8, end_hour: 20, daily_limit: 100 };
const mockDraft = (id: number, step: number, name: string, label: string, body: string, extra: Partial<FollowUpDraft> = {}): FollowUpDraft => ({
  id, lead_id: id, step, body, name, label, status: "review", provider: "Gemini kantor", model: "model-contoh-a", persona: "Konsultan ramah",
  created_at: now - 1800, updated_at: now - 1800, phone: `628123456789${id}`, server: "vps1", session: "nomor1", ...extra,
});
let followDrafts: FollowUpDraft[] = [
  mockDraft(1, 1, "Ibu Rina", "Orang tua", "Halo Bu Rina, bagaimana hasil diskusinya dengan Bapak? Kalau ada yang ingin ditanyakan, saya bantu jelaskan ya."),
  mockDraft(2, 2, "Dimas", "Siswa", "Hai Dimas, kemarin kamu bilang masih bingung di materi fungsi. Mau mulai dari bagian itu dulu?"),
  mockDraft(3, 3, "Bapak Anton", "Orang tua", "Selamat siang Pak Anton, minggu ini ada potongan 10%.", { reason: "Ada angka yang tidak ada di daftar fakta: 10." }),
  mockDraft(4, 1, "Ibu Sari", "Orang tua", "Terima kasih Bu, kami tunggu kabarnya.", { status: "sent", updated_at: now - 86400 }),
];
const followStatus = (): FollowUpStatus => ({
  config: structuredClone(followCfg),
  active: followCfg.enabled,
  drafts: followDrafts.filter((d) => ["review", "approved", "sending"].includes(d.status)),
  recent: followDrafts.filter((d) => ["sent", "discarded", "uncertain"].includes(d.status)),
  draft_today: 3,
});
let replyCfg: ReplyConfig = { enabled: false, human_pause_minutes: 720, max_per_hour: 10, max_per_day: 30, ai_per_day: 300, test_mode: false, test_phones: [] };
const mockReplyNumber = (session: string, phone: string, extra: Partial<ReplyNumber> = {}): ReplyNumber => ({
  server: "vps1", session, phone, enabled: false, auto: false, persona_id: 0, persona: "", audience: "leads", delay_seconds: 20, max_wait_seconds: 90, start_hour: 0, end_hour: 24, active: false, sent_today: 0, ...extra,
});
let replyNumbers: ReplyNumber[] = [mockReplyNumber("nomor1", "6281200000001", { persona_id: 1, enabled: true, sent_today: 4 }), mockReplyNumber("nomor2", "6281200000002")];
const mockReply = (id: number, lead: number, name: string, incoming: string, body: string, extra: Partial<AutoReply> = {}): AutoReply => ({
  id, lead_id: lead, name, incoming, body, status: "review", server: "vps1", session: "nomor1", phone: `628123456789${lead}`, messages: incoming.split("\n").length, manual: false, handled: false, persona: "Konsultan ramah", model: "model-contoh-a",
  tokens_in: 1240, tokens_out: 96, cost_usd: 0.0006, latency_ms: 1800, last_ts: now - 900, created_at: now - 900, ...extra,
});
let replies: AutoReply[] = [
  mockReply(5, 1, "Ibu Rina", "halo kak\nmau tanya\nada kelas hari Sabtu?", "Halo Bu Rina, ada ya. Untuk anaknya kelas berapa, Bu?"),
  mockReply(4, 2, "Dimas", "bisa kurang ga harganya?", "Coba saya tanyakan ke tim dulu ya, Dimas.", { status: "handover", reason: "Menawar harga." }),
  mockReply(3, 3, "Bapak Anton", "gurunya siapa saja?", "", { status: "handover", reason: "AI tidak tahu jawabannya.", last_ts: now - 5400 }),
  mockReply(2, 4, "Ibu Sari", "makasih infonya", "Sama-sama Bu Sari, kabari kami kalau ada yang ingin ditanyakan ya.", { status: "sent", last_ts: now - 7200, sent_at: now - 7175 }),
  mockReply(1, 5, "Ibu Wati", "alamatnya di mana?", "", { status: "handover", handled: true, reason: "AI gagal menjawab.", error: "Gemini kantor: batas pemakaian atau kuota tercapai (429)", tokens_in: 0, tokens_out: 0, cost_usd: null, latency_ms: 400, last_ts: now - 90000 }),
];
let replyPauses: ReplyPause[] = [{ server: "vps1", session: "nomor1", contact: "6281234567894", lead_id: 4, name: "Ibu Sari", until: now + 5 * H, reason: "CS membalas sendiri." }];
const replyStatus = (): ReplyStatus => ({
  config: { ...replyCfg },
  numbers: replyNumbers.map((n) => ({ ...n, persona: personas.find((p) => p.id === n.persona_id)?.name ?? "", active: replyCfg.enabled && n.enabled, problem: n.enabled && !replyCfg.enabled ? "Auto balas dimatikan." : undefined })),
  open: replies.filter((r) => ["waiting", "writing", "ready", "review", "approved", "sending"].includes(r.status)),
  needs_human: replies.filter((r) => ["handover", "uncertain"].includes(r.status) && !r.handled),
  paused: replyPauses,
  ai_today: 6,
});
let autosend: AutoSendConfig = { enabled: false, numbers: [{ Server: "vps1", Session: "nomor1" }, { Server: "vps1", Session: "nomor2", interval_minutes: 120, interval_max_minutes: 180, start_hour: 10, end_hour: 22 }], interval_minutes: 60, interval_max_minutes: 90, start_hour: 8, end_hour: 20 };
let recap: RecapConfig = { enabled: false, server: "vps1", session: "nomor1", backups: [{ Server: "vps1", Session: "nomor2" }], chat_ids: ["120363000000000000@g.us"], start_hour: 5, end_hour: 21 };
const recapStatus = () => ({
  config: structuredClone(recap),
  history: [{ id: 1, at: new Date(Date.now() - 40 * 60_000).toISOString(), server: "vps1", session: "nomor1", chat_id: recap.chat_ids[0], ok: true }],
});
const autoEvents: AutoEvent[] = [
  { at: new Date(Date.now() - 50 * 60_000).toISOString(), server: "vps1", session: "nomor1", lead_id: 3, name: "Bimbel Cahaya", phone: "6281234567892", ok: true, message: "terkirim" },
  { at: new Date(Date.now() - 110 * 60_000).toISOString(), server: "vps1", session: "nomor1", lead_id: 9, phone: "6281234567899", ok: false, message: "dilewati: nomor 6281234567899 tidak terdaftar di WhatsApp" },
];
const mockQueued = () => leads.filter((l) => queueable(l) && l.draft && !l.auto_error && l.wa_check !== "invalid").length;

/** Gabungan pengaturan nomor dengan pengaturan umum, seperti Plan() di Go. */
const mockPlan = (n: AutoSendNumber): NumberPlan => {
  const lo = n.interval_minutes || autosend.interval_minutes;
  let hi = n.interval_max_minutes || (n.interval_minutes ? 0 : autosend.interval_max_minutes);
  if (hi && hi < lo) hi = 0;
  return {
    Server: n.Server,
    Session: n.Session,
    interval_minutes: lo,
    interval_max_minutes: hi,
    start_hour: n.start_hour ?? autosend.start_hour,
    end_hour: n.end_hour ?? autosend.end_hour,
    custom: !!(n.interval_minutes || n.interval_max_minutes || n.start_hour != null || n.end_hour != null),
  };
};

const mockStatus = (): AutoSendStatus => {
  const h = new Date().getHours();
  const plans = autosend.numbers.map(mockPlan);
  return {
    config: structuredClone(autosend),
    // Tiap nomor punya jam sendiri, jadi "berjalan" kalau ada satu yang aktif.
    active: autosend.enabled && plans.some((p) => h >= p.start_hour && h < p.end_hour),
    queued: mockQueued(),
    now: new Date().toISOString(),
    numbers: plans.map((p) => ({
      server: p.Server,
      session: p.Session,
      plan: p,
      in_hours: h >= p.start_hour && h < p.end_hour,
      last_sent: autoEvents[0].at,
      next_at: new Date(Date.now() + p.interval_minutes * 60_000).toISOString(),
    })),
    events: autoEvents,
  };
};

// Ringkasan contoh: corong diambil dari data leads di atas supaya cocok dengan
// halaman Leads; tren dibuat dari rumus tetap (bukan acak) agar tampilan stabil.
const mockStats = (dayStr: string, days: number, session: string) => {
  const count = (st: Status) => leads.filter((l) => l.status === st).length;
  const deal = count("deal");
  const minat = count("minat") + deal;
  const membalas = count("membalas") + count("tidak_minat") + minat;
  // Acak semu tapi tetap: tampilan tidak berubah-ubah tiap render.
  const seed = (n: number) => {
    const x = Math.sin(n * 12.9898) * 43758.5453;
    return x - Math.floor(x);
  };
  // Disaring ke satu nomor: angkanya kira-kira sebagian dari keseluruhan.
  const share = session ? 1 / Math.max(autosend.numbers.length, 1) : 1;
  const series = Array.from({ length: days }, (_, i) => {
    const d = new Date(dayStr + "T00:00:00Z");
    d.setUTCDate(d.getUTCDate() - (days - 1 - i));
    const iso = d.toISOString().slice(0, 10);
    const weekend = d.getUTCDay() === 0 || d.getUTCDay() === 6;
    const sent = Math.round((weekend ? 2 + Math.floor(seed(i) * 4) : 6 + Math.floor(seed(i) * 8)) * share);
    const replies = Math.round(sent * (0.1 + seed(i + 100) * 0.25));
    return {
      day: iso,
      sent,
      failed: seed(i + 7) > 0.72 ? Math.round((1 + Math.floor(seed(i + 13) * 2)) * share) : 0,
      replies,
      // Satu leads bisa mengirim beberapa pesan, jadi selalu <= replies.
      repliers: replies > 1 ? Math.max(1, Math.round(replies * 0.7)) : replies,
    };
  });
  const capacity =
    Math.round(((autosend.end_hour - autosend.start_hour) * 60) / Math.max(autosend.interval_minutes, 1)) *
    (session ? 1 : autosend.numbers.length);
  const last = series[series.length - 1];
  if (capacity > 0) last.sent = Math.min(last.sent, capacity);
  const sum = (pick: (d: (typeof series)[number]) => number) => series.reduce((a, d) => a + pick(d), 0);
  const allNumbers = autosend.numbers.map((n, i) => ({
    server: n.Server,
    session: n.Session,
    sent: Math.max(0, Math.round(last.sent / Math.max(autosend.numbers.length, 1)) - i),
    failed: i === 0 ? last.failed : 0,
    replies: Math.max(0, last.replies - i),
    repliers: Math.max(0, Math.round((last.replies - i) * 0.7)),
    last_sent: autoEvents[0].at,
    last_error: i === 0 && last.failed ? "dilewati: nomor 6281234567899 tidak terdaftar di WhatsApp" : "",
  }));
  return {
    day: dayStr,
    now: new Date().toISOString(),
    days,
    session,
    today: {
      sent_auto: last.sent,
      failed_auto: last.failed,
      sent_manual: session ? 1 : 2,
      replies: last.replies,
      repliers: last.repliers,
      new_leads: 0,
      minat: 1,
      deal: 0,
      tidak_minat: 1,
    },
    totals: {
      sent: sum((d) => d.sent),
      failed: sum((d) => d.failed),
      replies: sum((d) => d.replies),
      // Unik sepanjang rentang, jadi lebih kecil dari jumlah angka harian.
      repliers: Math.max(1, Math.round(sum((d) => d.repliers) * 0.8)),
    },
    // Tabel per nomor memang tidak ikut disaring: dipakai membandingkan nomor.
    numbers: allNumbers,
    series,
    funnel: {
      total: leads.length,
      dichat: count("sudah_dichat") + membalas,
      membalas,
      minat,
      deal,
      tidak_minat: count("tidak_minat"),
      status: Object.fromEntries(STATUSES.map((st) => [st.value, count(st.value)])),
    },
    failures: autoEvents
      .filter((e) => !e.ok)
      .map((e) => ({
        at: e.at,
        source: "auto",
        ok: false,
        lead_id: e.lead_id,
        name: e.name,
        phone: e.phone,
        server: e.server,
        session: e.session,
        detail: e.message,
      })),
    queued: mockQueued(),
    autosend_active: mockStatus().active,
    autosend_enabled: autosend.enabled,
    capacity_per_day: capacity,
  };
};

/** Sasaran isi pesan: selalu calon leads, plus filter nomor, label, status WA. */
const matchCandidate = (
  l: Lead,
  f: { server?: string; session?: string; only_empty?: boolean; label?: string; wa_check?: string },
) => {
  if (!queueable(l) || (f.only_empty && l.draft)) return false;
  if (f.session === "-" ? l.wa_session : f.session && l.wa_session !== f.session) return false;
  if (f.label && (f.label === "-" ? l.category : l.category.toLowerCase() !== f.label.toLowerCase())) return false;
  if (f.wa_check && (f.wa_check === "none" ? l.wa_check : l.wa_check !== f.wa_check)) return false;
  return true;
};

// ---- Halaman Chat (contoh) ----
const inboxMsgs: Record<string, InboxMessage[]> = {};
let pendingText = "";
let pendingFile: { name: string; mimetype: string; size: number; url: string } | null = null;
let savedFiles: SavedFile[] = [];
const mockFiles = new Map<string, string>();
const roomKey = (session: string, chat: string) => session + "|" + chat;
const strangers: { session: string; chat_id: string; name: string; body: string; ago: number; me: boolean }[] = [
  { session: "nomor1", chat_id: "6281399990001@c.us", name: "Pak Hendra", body: "Mas, jadi ketemu besok jam 10?", ago: 1, me: false },
  { session: "nomor2", chat_id: "212233445566@lid", name: "", body: "Terima kasih infonya kak 🙏", ago: 30, me: false },
  { session: "nomor2", chat_id: "6281399990002@c.us", name: "Bu Rina (orang tua)", body: "Oke kak, nanti saya kabari", ago: 54, me: true },
];
function mockRoom(session: string, chat: string): InboxMessage[] {
  const k = roomKey(session, chat);
  if (inboxMsgs[k]) return inboxMsgs[k];
  const lead = leads.find((l) => l.phone + "@c.us" === chat);
  let list: InboxMessage[] = [];
  if (lead && messages[lead.id]) {
    list = messages[lead.id].map((m, i) => ({ id: `m${lead.id}-${i}`, from_me: m.from_me, body: m.body, ts: m.ts, has_media: false }));
  } else if (lead) {
    if (lead.last_outbound_at)
      list.push({ id: `o${lead.id}`, from_me: true, ts: lead.last_outbound_at, has_media: false,
        body: `Halo kak, mohon maaf mengganggu waktunya. Tadi saya lihat ${lead.name} di Google Maps. Boleh tanya sedikit kak?` });
    if (lead.last_inbound_at)
      list.push({ id: `i${lead.id}`, from_me: false, ts: lead.last_inbound_at, has_media: false, body: "Iya kak, boleh. Ada apa ya?" });
    list.sort((a, b) => a.ts - b.ts);
    const [ours, theirs] = [list.find((m) => m.from_me), list.find((m) => !m.from_me)];
    // Contoh pesan mesin dan pesan berlampiran untuk "Balas dengan AI".
    if (theirs && lead.name === "Bimbel Mitra Prestasi")
      theirs.body = "Terima kasih sudah menghubungi kami. Untuk pendaftaran silakan isi:\nNama:\nKelas:\nAsal sekolah:\nNo. HP orang tua:";
    if (theirs && lead.name === "Akademi Musik Nada") Object.assign(theirs, { body: "udah pake system barcode", has_media: true, media_type: "image/svg+xml" });
    if (ours && theirs && lead.name === "Kursus Akuntansi Teliti") {
      theirs.quote = { body: ours.body, from: "me" };
      list.push({ id: `a${lead.id}`, from_me: true, ts: theirs.ts + 25, has_media: false, body: "Terima kasih, Kak. Untuk jenjang apa ya?", quote: { body: theirs.body, from: "contact" } });
      list.sort((a, b) => a.ts - b.ts);
    }
  } else {
    const st = strangers.find((x) => x.chat_id === chat);
    if (st) {
      list = [
        { id: `s1-${chat}`, from_me: !st.me, ts: now - (st.ago + 2) * H, has_media: false, body: "Siang, ini dengan siapa ya?" },
        { id: `s2-${chat}`, from_me: false, ts: now - (st.ago + 1) * H, has_media: true, media_type: "image/svg+xml", body: "" },
        { id: `s3-${chat}`, from_me: st.me, ts: now - st.ago * H, has_media: false, body: st.body },
      ];
    }
  }
  inboxMsgs[k] = list;
  return list;
}

// Grup contoh: pengirim dengan nama, hanya nomor, dan yang tersembunyi.
const groupMsg = (id: string, minutes: number, body: string, from: Partial<InboxMessage>): InboxMessage => ({
  id, from_me: false, body, ts: now - minutes * 60, has_media: false, ...from,
});
const sari = { sender_id: "6281399990011@c.us", sender_name: "Bu Sari", sender_phone: "6281399990011" };
const noName = { sender_id: "6281399990012@c.us", sender_phone: "6281399990012" };
const hidden = { sender_id: "551122334455@lid" };
const groups: { session: string; chat_id: string; name: string; messages: InboxMessage[] }[] = [
  { session: "nomor1", chat_id: "120363000000000001@g.us", name: "Orang Tua Kelas 6", messages: [
    groupMsg("g1", 50, "Selamat pagi Bapak/Ibu, jadwal tryout sudah keluar ya.", { from_me: true }),
    groupMsg("g2", 42, "Terima kasih kak infonya 🙏", sari),
    groupMsg("g3", 41, "Tryout-nya mulai jam berapa ya?", sari),
    groupMsg("g4", 35, "Jam 8 pagi bu, di ruang aula.", { from_me: true }),
    groupMsg("g5", 20, "", { ...noName, has_media: true }),
    groupMsg("g6", 19, "Ini denah ruangannya, semoga membantu.", noName),
    groupMsg("g7", 8, "Siap, anak saya ikut.", hidden),
    groupMsg("g8", 5, "Baik, sampai ketemu hari Sabtu.", sari),
  ] },
  { session: "nomor2", chat_id: "120363000000000002@g.us", name: "", messages: [
    groupMsg("h1", 3000, "Rapat pindah ke hari Kamis.", noName),
  ] },
];

const deletedChats = new Set<string>();

function mockChats(server: string, session: string): InboxChat[] {
  const inboxSessions = accounts.filter((a) => a.webhook === "on" && (!session || a.session === session)).map((a) => a.session);
  const out: InboxChat[] = [];
  for (const l of leads) {
    if (!inboxSessions.includes(l.wa_session) || (!l.last_inbound_at && !l.last_outbound_at)) continue;
    const chat_id = l.phone + "@c.us";
    const room = mockRoom(l.wa_session, chat_id);
    const last = room[room.length - 1];
    if (!last) continue;
    out.push({ server: l.wa_server || server || "vps1", session: l.wa_session, chat_id, name: l.name, phone: l.phone,
      last_body: last.body, last_from_me: last.from_me, last_at: last.ts, last_media: last.has_media,
      lead_id: l.id, lead_name: l.name, lead_status: l.status, lead_label: l.category });
  }
  for (const st of strangers) {
    if (!inboxSessions.includes(st.session)) continue;
    const room = mockRoom(st.session, st.chat_id);
    const last = room[room.length - 1];
    out.push({ server: "vps1", session: st.session, chat_id: st.chat_id, name: st.name,
      phone: st.chat_id.endsWith("@c.us") ? st.chat_id.replace("@c.us", "") : "",
      last_body: last.body, last_from_me: last.from_me, last_at: last.ts, last_media: last.has_media });
  }
  return out.sort((a, b) => b.last_at - a.last_at);
}

const wait = <T,>(v: T, ms = 150) => new Promise<T>((r) => setTimeout(() => r(structuredClone(v)), ms));
let loggedIn = false;

let chatgptConnections = [
  { id: "g1", name: "ChatGPT", created_at: Math.floor(Date.now() / 1000) - 2 * 86400, last_used_at: Math.floor(Date.now() / 1000) - 600 },
];

const answerTried = new Set<number>();
const mockHandler = (r: HandlerRef): Handler => {
  const l = leads.find((x) => x.id === r.lead_id);
  const session = r.session || l?.wa_session || "";
  const n = replyNumbers.find((x) => x.session === session);
  const p = replyPauses.find((x) => x.session === session && x.contact === l?.phone);
  const off = !session ? "Belum dipegang nomor WhatsApp mana pun." : !replyCfg.enabled ? "Auto balas dimatikan." : !n?.enabled ? "Auto balas di nomor ini mati." : "";
  const needs = replies.some((x) => x.lead_id === r.lead_id && x.session === session && ["handover", "uncertain"].includes(x.status) && !x.handled);
  return { ...r, handler: off || p ? "cs" : "ai", can_assign: !off, reason: off || p?.reason, until: p?.until ?? 0, auto: !!n?.auto, needs_human: needs };
};

export const mockApi: Api = {
  GetSettings: () => wait({ baseUrl: "https://leads.example.com", username: "admin" }),
  Login: async (_b, _u, p) => {
    if (p.length < 3) throw "username atau password salah";
    loggedIn = true;
    return wait({ expiresAt: new Date(Date.now() + 8 * 3600_000).toISOString() });
  },
  Logout: async () => {
    loggedIn = false;
  },
  Accounts: () => wait(accounts, 400),
  Leads: (status, q, server, session, waCheck, label, hasDraft) =>
    wait(
      leads.filter(
        (l) =>
          byAccount(l, server, session) &&
          (!status || l.status === status) &&
          (!waCheck || (waCheck === "none" ? !l.wa_check : l.wa_check === waCheck)) &&
          (!label || (label === "-" ? !l.category : l.category.toLowerCase() === label.toLowerCase())) &&
          (!hasDraft || (hasDraft === "true" ? !!l.draft : !l.draft)) &&
          (!q || l.name.toLowerCase().includes(q.toLowerCase()) || l.phone.includes(q)),
      ),
    ),
  Labels: () => {
    const m = new Map<string, number>();
    leads.forEach((l) => m.set(l.category, (m.get(l.category) ?? 0) + 1));
    return wait([...m].map(([label, total]) => ({ label, total })).sort((a, b) => b.total - a.total));
  },
  Counts: () => {
    const c: Record<string, number> = { belum_dichat: 0, sudah_dichat: 0, membalas: 0, minat: 0, tidak_minat: 0, deal: 0 };
    leads.forEach((l) => c[l.status]++);
    return wait(c);
  },
  Lead: (id) => {
    const lead = leads.find((l) => l.id === id);
    if (!lead) return Promise.reject("tidak ditemukan");
    return wait({ lead, messages: messages[id] ?? [], opt_out: optOuts.find((o) => o.phone === lead.phone) ?? null });
  },
  UpdateLead: (id, p: LeadPatch) => {
    leads = leads.map((l) => {
      if (l.id !== id) return l;
      const n = { ...l };
      if (p.status) n.status = p.status;
      if (p.next_followup !== undefined) n.next_followup = p.next_followup;
      if (p.name) n.name = p.name;
      if (p.label !== undefined) n.category = p.label.trim();
      if (p.wa_session !== undefined) [n.wa_server, n.wa_session] = [p.wa_server ?? "", p.wa_session];
      if (p.draft !== undefined) {
        if (p.draft && !queueable(n)) throw "pesan auto kirim hanya untuk calon leads (status belum_dichat) yang belum pernah dikirimi";
        n.draft = p.draft;
        n.auto_error = "";
      }
      if (p.note) n.notes = (n.notes ? n.notes + "\n" : "") + `${today}: ${p.note}`;
      return n;
    });
    return wait(leads.find((l) => l.id === id)!);
  },
  Followups: (server, session) =>
    wait(
      leads
        .filter((l) => byAccount(l, server, session))
        .filter((l) => l.next_followup && l.next_followup <= today && l.status !== "deal" && l.status !== "tidak_minat")
        .sort((a, b) => a.next_followup.localeCompare(b.next_followup)),
    ),
  ImportCSVFile: () => wait({ inserted: 12, duplicates: 3, updated: 2, invalid: ["baris 7: nomor tidak valid: \"123\""], fileName: "leads-kemiling.csv" }, 600),
  CreateSession: async (server, session) => {
    accounts = [...accounts, { server, session, status: "SCAN_QR_CODE", phone: "", push_name: "", error: "" }];
  },
  QR: () =>
    wait({
      mimetype: "image/svg+xml",
      data: btoa(
        `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21" shape-rendering="crispEdges">${Array.from({ length: 441 }, (_, i) =>
          ((Math.imul(i + 1, 2654435761) >>> 0) % 7) < 3 ? `<rect x="${i % 21}" y="${Math.floor(i / 21)}" width="1" height="1"/>` : "",
        ).join("")}</svg>`,
      ),
    }),
  EnableChatStore: (server, session) => {
    accounts = accounts.map((a) => (a.server === server && a.session === session ? { ...a, chat_store: "on" } : a));
    return wait(undefined, 500);
  },
  SetWebhook: async (server, session, on) => {
    accounts = accounts.map((a) => (a.server === server && a.session === session ? { ...a, webhook: on ? "on" : "off" } : a));
    return wait({ webhook: on ? "on" : "off" }, 500);
  },
  Servers: () => wait(servers),
  AddServer: async (inp) => {
    await wait(null, 700);
    if (servers.some((s) => s.name === inp.name)) throw `server bernama "${inp.name}" sudah ada`;
    if (!/^[a-z0-9-]{1,30}$/.test(inp.name ?? "")) throw "nama server hanya huruf kecil, angka, dan tanda -, maksimal 30 karakter";
    if (inp.url.includes("salah") && !inp.force) throw "UNREACHABLE:server WAHA tidak bisa dihubungi: dial tcp: connection refused";
    const key = inp.api_key ?? "";
    const s: ServerInfo = { name: inp.name!, url: inp.url.replace(/\/$/, ""), api_key_hint: key.length >= 8 ? "…" + key.slice(-4) : key ? "…" : "", has_api_key: !!key, created_at: now, webhook: true };
    servers = [...servers, s];
    return { server: s, sessions: inp.force ? 0 : 1 };
  },
  UpdateServer: async (name, inp) => {
    await wait(null, 700);
    if (inp.url.includes("salah") && !inp.force) throw "UNREACHABLE:server WAHA tidak bisa dihubungi: dial tcp: connection refused";
    servers = servers.map((s) =>
      s.name !== name ? s : { ...s, url: inp.url, ...(inp.api_key != null ? { api_key_hint: "…" + inp.api_key.slice(-4), has_api_key: !!inp.api_key } : {}) },
    );
    return { server: servers.find((s) => s.name === name)!, sessions: 2 };
  },
  DeleteServer: async (name) => {
    servers = servers.filter((s) => s.name !== name);
    accounts = accounts.filter((a) => a.server !== name);
  },
  SessionAction: async (server, session, action) => {
    accounts = accounts.map((a) =>
      a.server === server && a.session === session
        ? { ...a, status: action === "restart" || action === "start" ? "WORKING" : "STOPPED" }
        : a,
    );
  },
  PrepareMessage: async (to, text, server, session) => {
    await wait(null, 400);
    if (!text.trim()) throw "isi pesan kosong";
    const lead = leads.find((l) => l.phone === to.replace(/@.*/, ""));
    const s = session || lead?.wa_session;
    if (!s) throw "sebutkan session (nomor pengirim); lihat list_accounts. Leads ini belum dipegang nomor mana pun";
    const cold = !lead?.last_inbound_at;
    pendingText = roomKey(s, to.includes("@") ? to : to + "@c.us") + "\n" + text;
    return {
      confirm_code: "contoh123", server: server || lead?.wa_server || "vps1", session: s, to: to.includes("@") ? to : to + "@c.us", text, cold,
      expires_at: new Date(Date.now() + 600_000).toISOString(),
      note: cold ? "Kontak ini belum pernah membalas. Setelah terkirim, nomor ini harus menunggu 1h0m0s sebelum chat kontak baru lagi." : "Kontak ini sudah pernah membalas, jadi tidak kena jeda.",
    };
  },
  PrepareFile: async (to, caption, server, session, file) => {
    const p = await mockApi.PrepareMessage(to, caption || " .", server, session);
    const info =
      file instanceof File
        ? { name: file.name, mimetype: file.type, size: file.size }
        : { name: file.name, mimetype: file.mimetype, size: file.size };
    pendingFile = { ...info, url: file instanceof File ? URL.createObjectURL(file) : (mockFiles.get(file.id) ?? "") };
    pendingText = pendingText.slice(0, pendingText.indexOf("\n") + 1) + caption;
    return { ...p, text: caption, file: info };
  },
  SavedFiles: () => wait([...savedFiles]),
  AddSavedFile: async (label, file) => {
    await wait(null, 300);
    if (savedFiles.some((f) => f.label.toLowerCase() === label.trim().toLowerCase())) throw `sudah ada file bernama "${label}"`;
    const f = { id: "s" + Date.now(), label: label.trim(), name: file.name, mimetype: file.type, size: file.size };
    mockFiles.set(f.id, URL.createObjectURL(file));
    savedFiles = [...savedFiles, f];
    return f;
  },
  DeleteSavedFile: async (id) => {
    savedFiles = savedFiles.filter((f) => f.id !== id);
    await wait(null);
  },
  CancelMessage: async () => {
    pendingText = "";
    pendingFile = null;
  },
  FileURL: async (id) => mockFiles.get(id) ?? "",
  SaveFile: async (id, name) => {
    const a = document.createElement("a");
    a.href = mockFiles.get(id) ?? "";
    a.download = name;
    a.click();
  },
  ConfirmMessage: async () => {
    await wait(null, 500);
    if (pendingFile) {
      const { url, ...info } = pendingFile;
      const f = { id: "f" + Date.now(), ...info };
      mockFiles.set(f.id, url);
      const i = pendingText.indexOf("\n");
      const k = pendingText.slice(0, i);
      inboxMsgs[k] = [...(inboxMsgs[k] ?? []), { id: "kirim-" + f.id, from_me: true, body: pendingText.slice(i + 1), ts: Math.floor(Date.now() / 1000), has_media: true, file: f }];
      pendingText = "";
      pendingFile = null;
      return { sent: true, server: "vps1", session: "nomor1", to: "", file: f };
    }
    if (pendingText) {
      const i = pendingText.indexOf("\n");
      const k = pendingText.slice(0, i);
      inboxMsgs[k] = [...(inboxMsgs[k] ?? []), { id: "kirim-" + Date.now(), from_me: true, body: pendingText.slice(i + 1), ts: Math.floor(Date.now() / 1000), has_media: false }];
      pendingText = "";
    }
    return { sent: true, server: "vps1", session: "nomor1", to: "" };
  },
  Templates: () => wait(templates),
  SaveTemplate: async (t) => {
    if (!t.name.trim() || !t.body.trim()) throw "nama dan isi template wajib diisi";
    if (templates.some((x) => x.name === t.name.trim() && x.id !== t.id)) throw "nama template sudah dipakai";
    const saved = { ...t, id: t.id || Math.max(0, ...templates.map((x) => x.id)) + 1 };
    templates = t.id ? templates.map((x) => (x.id === t.id ? saved : x)) : [...templates, saved];
    return wait(saved, 300);
  },
  DeleteTemplate: async (id) => {
    templates = templates.filter((x) => x.id !== id);
    await wait(null);
  },
  QuickReplies: () => wait([...quickReplies].sort((a, b) => a.shortcut.localeCompare(b.shortcut))),
  SaveQuickReply: async (q) => {
    const shortcut = q.shortcut.trim();
    const body = q.body.trim();
    if (!/^[a-z0-9-]{1,32}$/.test(shortcut)) throw "shortcut hanya boleh huruf kecil, angka, dan tanda - (tanpa spasi, maks 32 karakter)";
    if (!body) throw "isi balasan cepat wajib diisi";
    if (quickReplies.some((x) => x.shortcut === shortcut && x.id !== q.id)) throw "shortcut sudah dipakai";
    const saved = { id: q.id || Math.max(0, ...quickReplies.map((x) => x.id)) + 1, shortcut, body };
    quickReplies = q.id ? quickReplies.map((x) => (x.id === q.id ? saved : x)) : [...quickReplies, saved];
    return wait(saved, 300);
  },
  DeleteQuickReply: async (id) => {
    quickReplies = quickReplies.filter((x) => x.id !== id);
    await wait(null);
  },
  AIProviders: () => wait({ providers: [...aiProviders].sort((a, b) => Number(b.main) - Number(a.main)), presets: aiPresets }),
  AIModels: async (i) => {
    await wait(null, 300);
    if (i.api_key?.includes("salah")) throw "API key ditolak (401)";
    return { models: ["model-contoh-a", "model-contoh-b", "model-contoh-c"] };
  },
  SaveAI: async (i) => {
    await wait(null, 300);
    if (aiProviders.some((p) => p.name.toLowerCase() === i.name.toLowerCase() && p.id !== i.id)) throw "nama penyedia sudah dipakai";
    if (i.model.includes("salah") && !i.force) throw "UNREACHABLE:tes penyedia AI gagal: model atau alamat tidak ditemukan (404)";
    const old = aiProviders.find((p) => p.id === i.id);
    const preset = aiPresets.find((p) => p.kind === i.kind)!;
    const saved: AIProvider = {
      id: old?.id ?? Math.max(0, ...aiProviders.map((p) => p.id)) + 1,
      name: i.name, kind: i.kind, kind_label: preset.label, base_url: i.base_url || preset.base_url, model: i.model,
      api_key_hint: i.api_key ? "…" + i.api_key.slice(-4) : (old?.api_key_hint ?? ""),
      main: old?.main ?? !aiProviders.length, status: i.force ? "error" : "ok", error: i.force ? "model atau alamat tidak ditemukan (404)" : undefined, latency_ms: 640, checked_at: now, price_in: i.price_in, price_out: i.price_out,
    };
    aiProviders = old ? aiProviders.map((p) => (p.id === old.id ? saved : p)) : [...aiProviders, saved];
    return saved;
  },
  DeleteAI: async (id) => {
    if (aiProviders.find((p) => p.id === id)?.main && aiProviders.length > 1) throw "ini penyedia utama; jadikan penyedia lain utama dulu";
    aiProviders = aiProviders.filter((p) => p.id !== id);
    await wait(null);
  },
  TestAI: async (id) => {
    await wait(null, 300);
    return aiProviders.find((p) => p.id === id)!;
  },
  SetMainAI: async (id) => {
    await wait(null, 300);
    const p = aiProviders.find((x) => x.id === id)!;
    if (p.status === "error") throw `UNREACHABLE:tes penyedia AI gagal: ${p.error}`;
    aiProviders = aiProviders.map((x) => ({ ...x, main: x.id === id }));
    return { ...p, main: true };
  },
  Personas: () => wait([...personas]),
  SavePersona: async (p) => {
    const saved = { ...p, id: p.id || Math.max(0, ...personas.map((x) => x.id)) + 1 };
    personas = p.id ? personas.map((x) => (x.id === p.id ? saved : x)) : [...personas, saved];
    return wait(saved, 200);
  },
  DeletePersona: async (id) => {
    if (followCfg.enabled && followCfg.persona_id === id) throw "persona ini dipakai auto follow up; pilih persona lain dulu";
    personas = personas.filter((x) => x.id !== id);
    await wait(null);
  },
  TryPersona: () => wait({ text: "Halo Bu Rina, bagaimana hasil diskusinya dengan Bapak? Kalau ada yang ingin ditanyakan, saya bantu jelaskan ya.", warning: "" }, 400),
  InsightStatus: () => wait(insightStatus()),
  SetInsightConfig: async (cfg) => {
    insightCfg = { ...cfg };
    return wait(insightStatus(), 200);
  },
  LeadInsight: (id) => wait(insights.find((i) => i.lead_id === id) ?? insights[1]),
  AnalyzeLead: (id) => wait(insights.find((i) => i.lead_id === id) ?? insights[1], 400),
  SaveMemory: async (id, summary, facts) => {
    insights = insights.map((i) => (i.lead_id === id && i.insight ? { ...i, insight: { ...i.insight, summary, facts } } : i));
    await wait(null);
  },
  ResolveHandover: async (id) => {
    insights = insights.map((i) => (i.lead_id === id ? { ...i, needs_human: false } : i));
    await wait(null);
  },
  OptOuts: () => wait({ entries: [...optOuts] }),
  AllowContact: async (phone) => {
    optOuts = optOuts.filter((o) => o.phone !== phone);
    await wait(null);
  },
  ConfirmOptOut: async (phone) => {
    optOuts = optOuts.map((o) => (o.phone === phone ? { ...o, review: false } : o));
    await wait(null);
  },
  AIUsage: (days) =>
    wait({
      days,
      rows: [
        { purpose: "analisis", provider: "Gemini kantor", model: "model-contoh-a", calls: 120, errors: 2, tokens_in: 184000, tokens_out: 21000, cost_usd: 0.1077, unpriced: 0, latency_ms: 1400 },
        { purpose: "draft", provider: "OpenRouter cadangan", model: "model-contoh-b", calls: 14, errors: 0, tokens_in: 21000, tokens_out: 1500, cost_usd: 0, unpriced: 14, latency_ms: 2100 },
      ],
    }),
  AuditLog: (before) =>
    wait({
      entries: before
        ? []
        : [
            { id: 3, ts: now - 60, actor: "dashboard", action: "PUT /api/followup", ok: true, detail: "200" },
            { id: 2, ts: now - 900, actor: "chatgpt", action: "send_message", target: "lead_id=1", ok: true, detail: "dikonfirmasi" },
            { id: 1, ts: now - 4000, actor: "dashboard", action: "login", ok: false, detail: "username atau password salah" },
          ],
    }),
  FollowUpStatus: () => wait(followStatus()),
  SetFollowUp: async (cfg) => {
    if (cfg.enabled && !cfg.persona_id) throw "pilih persona sebelum menyalakan auto follow up";
    followCfg = structuredClone(cfg);
    return wait(followStatus(), 200);
  },
  ApproveFollowUp: async (id, body) => {
    followDrafts = followDrafts.map((d) => (d.id === id ? { ...d, status: "approved", reason: "", body: body || d.body } : d));
    await wait(null);
  },
  DiscardFollowUp: async (id) => {
    followDrafts = followDrafts.map((d) => (d.id === id ? { ...d, status: "discarded", reason: "Dibuang admin.", updated_at: now } : d));
    await wait(null);
  },
  AutoReplyStatus: () => wait(replyStatus()),
  SetAutoReply: async (change, confirm) => {
    await wait(null);
    const { number, ...general } = change;
    const cfg = { ...replyCfg, ...general };
    const next = replyNumbers.map((n) => (number && n.session === number.session ? { ...n, ...number } : n));
    if (next.some((n) => n.enabled && !n.persona_id)) throw "pilih persona untuk nomor ini sebelum menyalakannya";
    const armed = next.filter((n) => n.enabled && n.auto);
    const more = armed.some((n) => {
      const old = replyNumbers.find((o) => o.session === n.session)!;
      return !(old.enabled && old.auto) || (old.audience === "leads" && n.audience === "semua");
    });
    const tests = cfg.test_mode ? cfg.test_phones.filter((p) => !(replyCfg.test_mode && replyCfg.test_phones.includes(p))) : [];
    if (!confirm && (more || (armed.length > 0 && cfg.enabled && ((replyCfg.test_mode && !cfg.test_mode) || tests.length > 0)) || (armed.length > 0 && cfg.enabled && !replyCfg.enabled))) {
      throw "CONFIRM_AUTO:" + armed.map((n) => `Nomor ${n.session} membalas ${n.audience === "semua" ? "SEMUA orang yang chat, termasuk chat pribadi" : "leads saja"} secara otomatis TANPA ditinjau.`).join("\n");
    }
    replyCfg = cfg;
    replyNumbers = next;
    return replyStatus();
  },
  PauseAutoReply: async (i) => {
    const contact = i.phone ?? (i.lead_id ? (leads.find((l) => l.id === i.lead_id)?.phone ?? String(i.lead_id)) : "");
    const same = (p: ReplyPause) => p.session === i.session && (p.contact === contact || (!!i.lead_id && p.lead_id === i.lead_id));
    replyPauses = replyPauses.filter((p) => !same(p));
    if (!i.resume) {
      replyPauses = [{ server: i.server, session: i.session, contact, lead_id: i.lead_id, name: leads.find((l) => l.id === i.lead_id)?.name, until: i.minutes ? now + i.minutes * 60 : -1, reason: "Dijeda manual." }, ...replyPauses];
    }
    await wait(null);
  },
  ApproveReply: async (id, body) => {
    replies = replies.map((r) => (r.id === id ? { ...r, status: "sent", manual: true, reason: "", body: body || r.body, sent_at: now } : r));
    await wait(null);
  },
  DiscardReply: async (id) => {
    replies = replies.map((r) => (r.id === id ? { ...r, handled: true, status: r.status === "review" ? "discarded" : r.status, reason: r.status === "review" ? "Dibuang admin." : r.reason } : r));
    await wait(null);
  },
  RetryAutoReply: async (id, code) => {
    await wait(null);
    if (!code) return { reply_id: id, queued: false, reply: "Halo, alamat kami di Jl. Contoh 1. Mau dibantu daftar?", result: "siap", confirm_code: "contoh" };
    replies = replies.map((r) => (r.id === id ? { ...r, status: "sent", manual: true, handled: false, reason: "", error: undefined, body: "Halo, alamat kami di Jl. Contoh 1. Mau dibantu daftar?", sent_at: now } : r));
    return { reply_id: id, queued: true, result: "disetujui" };
  },
  AnswerWithAI: async (target, code, text) => {
    const l = leads.find((x) => x.id === target.lead_id)!;
    const session = target.session || l.wa_session;
    const h = mockHandler({ ...target, session });
    await wait(null, 300);
    if (h.handler !== "ai" && !h.can_assign) throw h.reason!;
    const room = mockRoom(session, l.phone + "@c.us");
    const last = room[room.length - 1];
    if (last.from_me) throw "tidak ada pesan pelanggan yang belum dijawab";
    if (h.handler !== "ai")
      return {
        reply_id: 0, queued: false, incoming: last.body, reply: "Terima kasih, Kak. Kami bantu cek dulu ya.", result: "siap",
        can_generate_draft: true, can_auto_send: false, requires_human_review: true, can_manual_send: true,
        blocker_reason: "Chat ini sedang dipegang CS. Pakai draftnya di kotak ketik, atau pilih AI dulu.", blocker_source: "backend",
      };
    // Contoh AI yang tidak tahu jawabannya: selalu untuk harga, sekali untuk English Corner.
    if (last.body.includes("harga") || (l.name.startsWith("English Corner") && !answerTried.has(l.id) && answerTried.add(l.id))) return { reply_id: 0, queued: false, incoming: last.body, reply: "", result: "AI tidak tahu jawabannya." };
    const photo = l.name === "Akademi Musik Nada";
    const reply = text || (photo ? "Wah, sudah pakai sistem barcode ya, Kak. Selama ini dipakai untuk absensi siswa saja, atau sekalian rekap honor tutor?" : "") || "Terima kasih sudah membalas, Kak. Boleh tahu, saat ini paling butuh bantuan di bagian apa?";
    // Contoh pesan mesin: draft tetap dibuat, dengan keterangannya.
    const form = l.name === "Bimbel Mitra Prestasi";
    if (!code)
      return {
        reply_id: 0, queued: false, incoming: last.body, reply, result: "siap", confirm_code: "contoh",
        can_generate_draft: true, can_auto_send: false, requires_human_review: true, can_manual_send: true, blocker_reason: "Mode nomor ini Tinjau dulu.", blocker_source: "backend",
        ...(form && { classification: "automated_registration_form", classification_reason: "Meminta data pendaftaran diisi, tidak menanggapi pesan kami.", blocker_reason: "Terdeteksi formulir pendaftaran otomatis; tidak dibalas otomatis supaya tidak saling membalas dengan bot.", blocker_source: "classifier" as const }),
        ...(photo && { incoming: last.body + "\n(lampiran: gambar)", attachments: ["gambar"], blocker_reason: "Isi lampiran (gambar) perlu dilihat CS.", blocker_source: "system_prompt" as const }),
      };
    room.push({ id: `ai${l.id}-${room.length}`, from_me: true, body: reply, ts: Math.floor(Date.now() / 1000), has_media: false, quote: { body: last.body, from: "contact" } });
    replies = replies.map((r) => (r.lead_id === l.id ? { ...r, handled: true } : r));
    return { reply_id: 99, queued: true, result: "disetujui" };
  },
  AutoReplyHistory: (before) => wait({ entries: before ? [] : replies.filter((r) => ["sent", "handover", "discarded", "uncertain"].includes(r.status)) }),
  TestAutoReply: (i) =>
    wait(
      {
        result: i.message.includes("diskon") ? ("serahkan_ke_cs" as const) : ("draft" as const),
        reply: i.message.includes("diskon") ? "" : "Halo, terima kasih sudah bertanya. Untuk anaknya kelas berapa ya?",
        reason: i.message.includes("diskon") ? "AI tidak tahu jawabannya." : undefined,
        persona: "Konsultan ramah", blockers: replyCfg.enabled ? [] : ["Auto balas dimatikan."], tokens_in: 910, tokens_out: 60, latency_ms: 1500,
      },
      400,
    ),
  Handlers: (items) => wait({ handlers: items.map(mockHandler) }),
  AssignHandler: async (items, to) => {
    let updated = 0;
    for (const h of items.map(mockHandler)) {
      if (!h.can_assign) continue;
      await mockApi.PauseAutoReply({ server: h.server || "vps1", session: h.session || leads.find((l) => l.id === h.lead_id)!.wa_session, lead_id: h.lead_id, resume: to === "ai" });
      updated++;
    }
    return { updated, skipped: items.length - updated };
  },
  ChatReplyState: (_server, session, leadId) => {
    const phone = leads.find((l) => l.id === leadId)?.phone;
    const p = replyPauses.find((x) => x.session === session && x.contact === phone);
    return wait({ available: !!replyNumbers.find((n) => n.session === session)?.enabled && replyCfg.enabled, paused: !!p, until: p?.until ?? 0, reason: p?.reason });
  },
  ApplyDrafts: async (input) => {
    const body = input.template_id ? templates.find((t) => t.id === input.template_id)?.body : input.text;
    if (!body?.trim()) throw "pilih template atau isi teks pesan";
    let updated = 0;
    leads = leads.map((l) => {
      if (!matchCandidate(l, input) || (input.lead_ids?.length && !input.lead_ids.includes(l.id))) return l;
      updated++;
      return { ...l, draft: renderTemplate(body, l), auto_error: "" };
    });
    return wait({ updated }, 400);
  },
  Candidates: async (f) => wait(leads.filter((l) => matchCandidate(l, f)), 250),
  DeleteLeadsByFilter: async (f, code) => {
    const hit = (await mockApi.Leads(f.status, f.q, f.server, f.session, f.wa_check, f.label, f.has_draft === undefined ? "" : String(f.has_draft))) ?? [];
    const kept: Record<string, number> = {};
    const ids = hit
      .filter((l) => {
        const why =
          l.wa_check === "ok" ? "nomor_valid" : l.last_inbound_at || l.last_outbound_at ? "ada_percakapan" : l.wa_check !== "invalid" && f.wa_check !== "none" ? "nomor_belum_dicek" : "";
        if (why) kept[why] = (kept[why] ?? 0) + 1;
        return !why;
      })
      .map((l) => l.id)
      .sort((a, b) => a - b);
    if (code) leads = leads.filter((l) => !ids.includes(l.id));
    return { dihapus: !!code, jumlah: ids.length, lead_ids: ids, dilindungi: kept, confirm_code: code || !ids.length ? undefined : "contoh" };
  },
  DeleteLeads: (ids) => {
    const before = leads.length;
    leads = leads.filter((l) => !ids.includes(l.id));
    return wait({ deleted: before - leads.length });
  },
  AssignLeads: async (input) => {
    if (!input.server !== !input.session) throw "server dan sesi nomor WA harus diisi bersamaan (atau dikosongkan bersamaan)";
    let updated = 0;
    leads = leads.map((l) => {
      // Leads yang sudah ada percakapannya tidak dipindah: nomor pemegangnya
      // catatan siapa yang benar-benar mengirim.
      if (!input.lead_ids.includes(l.id) || l.last_inbound_at || l.last_outbound_at) return l;
      updated++;
      return { ...l, wa_server: input.server, wa_session: input.session };
    });
    return wait({ updated }, 350);
  },
  Stats: (day, days, _server, session) => wait(mockStats(day || today, days > 0 ? days : 14, session)),
  AutoSendStatus: () => wait(mockStatus()),
  RecapStatus: async () => recapStatus(),
  SetRecap: async (cfg) => {
    recap = structuredClone(cfg);
    return recapStatus();
  },
  RecapGroups: async () => ({
    groups: [
      { id: "120363000000000000@g.us", name: "Tim internal", sessions: [{ Server: "vps1", Session: "nomor1" }, { Server: "vps1", Session: "nomor2" }] },
      { id: "120363000000000001@g.us", name: "Sales", sessions: [{ Server: "vps1", Session: "nomor2" }] },
    ],
    warnings: [],
  }),
  RecapPreview: async () => ({ text: "*Rekap Leads — contoh*\n\n*Per nomor (hari ini)*\n• nomor1 (6281111111111): terkirim 3, gagal 0, balasan 1, STOP 0" }),
  SetAutoSend: async (cfg) => {
    if (cfg.interval_minutes < 60) throw "jeda per nomor minimal 60 menit";
    if (cfg.interval_max_minutes && cfg.interval_max_minutes < cfg.interval_minutes) throw "jeda maksimal tidak boleh lebih kecil dari jeda minimal";
    if (cfg.interval_max_minutes > 1440) throw "jeda maksimal paling lama 1440 menit (24 jam)";
    if (cfg.start_hour >= cfg.end_hour) throw "jam aktif tidak valid (mulai harus lebih kecil dari selesai, 0-24)";
    if (cfg.enabled && !cfg.numbers.length) throw "pilih minimal satu nomor pengirim sebelum menyalakan auto kirim";
    autosend = structuredClone(cfg);
    return wait(mockStatus(), 300);
  },
  CheckNumbers: async (input) => {
    const targets = input.phones?.length
      ? input.phones.map((p) => ({ input: p, lead: leads.find((l) => l.phone === p.replace(/\D/g, "").replace(/^0/, "62")) }))
      : leads
          .filter((l) => (input.lead_ids?.length ? input.lead_ids.includes(l.id) : !l.wa_check && (!input.status || l.status === input.status)))
          .slice(0, input.limit || 30)
          .map((l) => ({ input: l.phone, lead: l }));
    const results: NumberCheck[] = targets.map(({ input, lead }) => {
      const phone = input.replace(/\D/g, "").replace(/^0/, "62");
      if (phone.length < 9) return { input, status: "format", error: `nomor tidak valid: "${input}"` };
      const status = phone.endsWith("9") ? "invalid" : "ok";
      if (lead) lead.wa_check = status;
      return { input, phone, lead_id: lead?.id, name: lead?.name, status };
    });
    await wait(null, 200 * results.length);
    return {
      server: "vps1", session: "nomor1", results,
      ok: results.filter((r) => r.status === "ok").length,
      invalid: results.filter((r) => r.status === "invalid" || r.status === "format").length,
      failed: 0,
      remaining_unchecked: leads.filter((l) => !l.wa_check).length,
    };
  },
  ChatGPTInfo: () => wait({ status: "ready" as const, url: "https://leads.contoh.id/mcp/chatgpt", connections: chatgptConnections }),
  DisconnectChatGPT: async (id) => {
    await wait(null);
    chatgptConnections = chatgptConnections.filter((c) => c.id !== id);
  },
  McpInfo: () =>
    wait({
      endpoints: [
        { kind: "daily" as const, url: "https://leads.contoh.id/mcp", token: "contoh-token-harian-0123456789abcdef", connector_url: "https://leads.contoh.id/mcp/k/contoh-token-harian-0123456789abcdef" },
        { kind: "admin" as const, url: "https://leads.contoh.id/mcp/admin", token: "contoh-token-admin-fedcba9876543210", connector_url: "https://leads.contoh.id/mcp/admin/k/contoh-token-admin-fedcba9876543210" },
      ],
    }),
  Call: async (method, path, body) => wait(await mockForms(method, path, body)),
  Upload: () => Promise.reject("Mode contoh: unggahan tidak tersedia."),
  Download: () => Promise.reject("Mode contoh: unduhan tidak tersedia."),
  Open: async (url) => void window.open(url, "_blank", "noopener"),
  InboxAccounts: () => wait(accounts.filter((a) => a.webhook === "on" && !a.error)),
  InboxChats: (server, session) => {
    if (session && !accounts.some((a) => a.session === session && a.webhook === "on"))
      return Promise.reject("nomor ini tidak tampil di Chat: webhook sistem ini belum dipasang di nomor tersebut");
    return wait({ chats: mockChats(server, session).filter((c) => !deletedChats.has(c.session + "/" + c.chat_id)), warnings: [] }, 300);
  },
  InboxGroups: (_server, session) => {
    const on = accounts.filter((a) => a.webhook === "on" && (!session || a.session === session)).map((a) => a.session);
    const chats = groups.filter((g) => on.includes(g.session)).map((g): InboxChat => {
      const last = g.messages[g.messages.length - 1];
      return { server: "vps1", session: g.session, chat_id: g.chat_id, name: g.name, phone: "",
        last_body: last.body, last_from_me: last.from_me, last_at: last.ts, last_media: last.has_media };
    });
    return wait({ chats, warnings: [] }, 300);
  },
  DeleteChat: (_server, session, chat) => {
    deletedChats.add(session + "/" + chat);
    return wait(undefined);
  },
  InboxMedia: async (_server, _session, _chat, id) => {
    await wait(null, 200);
    if (id === "g5") throw "media tidak bisa diambil dari WhatsApp, mungkin sudah kedaluwarsa; coba buka di HP";
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="200"><rect width="320" height="200" fill="#c9ded7"/><text x="160" y="106" text-anchor="middle" font-family="sans-serif" font-size="18" fill="#0f5c4c">Gambar contoh</text></svg>`;
    return { url: "data:image/svg+xml," + encodeURIComponent(svg), type: "image/svg+xml" };
  },
  InboxMessages: (_server, session, chat) => {
    const group = groups.find((g) => g.session === session && g.chat_id === chat);
    if (group) return wait({ messages: group.messages, lead: null }, 200);
    const lead = leads.find((l) => l.phone + "@c.us" === chat) ?? null;
    return wait({ messages: mockRoom(session, chat), lead }, 200);
  },
};

export const mockLoggedIn = () => loggedIn;
