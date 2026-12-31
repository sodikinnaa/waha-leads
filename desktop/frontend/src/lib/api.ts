// Jembatan ke fungsi Go (desktop/app.go) yang di-bind oleh Wails.
// Kalau dibuka di browser biasa (npm run dev), pakai data contoh supaya
// tampilan bisa dikerjakan tanpa backend.

import { mockApi } from "./mock";
import { webApi } from "./web";

export type Status = "belum_dichat" | "sudah_dichat" | "membalas" | "minat" | "tidak_minat" | "deal";

export const STATUSES: { value: Status; label: string }[] = [
  { value: "belum_dichat", label: "Belum dichat" },
  { value: "sudah_dichat", label: "Sudah dichat" },
  { value: "membalas", label: "Membalas" },
  { value: "minat", label: "Minat" },
  { value: "tidak_minat", label: "Tidak minat" },
  { value: "deal", label: "Closing" },
];

export const statusLabel = (s: string) => STATUSES.find((x) => x.value === s)?.label ?? s;

export interface Settings {
  baseUrl: string;
  username: string;
}

export interface Account {
  server: string;
  session: string;
  status: string;
  phone: string;
  push_name: string;
  error: string;
  /** Webhook sistem ini di sesi: on, off, outdated (URL/rahasia lama), unknown. */
  webhook?: "on" | "off" | "outdated" | "unknown";
  /** Penyimpanan chat (store NOWEB); no_full_sync = aktif tanpa riwayat penuh, kosong = config tidak terbaca. */
  chat_store?: "on" | "no_full_sync" | "off" | "";
}

export interface Lead {
  id: number;
  phone: string;
  name: string;
  category: string;
  address: string;
  source: string;
  status: Status;
  notes: string;
  next_followup: string;
  last_inbound_at: number;
  last_outbound_at: number;
  /** Nomor WA (server + sesi WAHA) yang memegang leads; "" = belum ada. */
  wa_server: string;
  wa_session: string;
  /** Pesan auto kirim (hanya calon leads yang belum pernah dikirimi). */
  draft?: string;
  /** Alasan auto kirim melewati leads ini. */
  auto_error?: string;
  /** Cek nomor WhatsApp: "" belum, "ok" terdaftar, "invalid" tidak terdaftar. */
  wa_check?: "" | "ok" | "invalid";
  wa_checked_at?: number;
}

/** Filter hapus massal; sama dengan filter halaman Leads. */
export interface LeadDeleteFilter {
  status: string;
  wa_check: string;
  label: string;
  q: string;
  server: string;
  session: string;
  has_draft?: boolean;
}

export interface LeadDeleteResult {
  dihapus: boolean;
  jumlah: number;
  lead_ids: number[];
  /** Cocok dengan filter tapi tidak pernah ikut dihapus: alasan → jumlah. */
  dilindungi?: Record<string, number>;
  sisa?: number;
  dilewati?: number[];
  confirm_code?: string;
}

/** Calon leads yang boleh diberi pesan auto kirim. */
export const queueable = (l: Lead) => l.status === "belum_dichat" && !l.last_outbound_at && !l.last_inbound_at;

export interface Template {
  id: number;
  name: string;
  body: string;
}

/** Balasan cepat: dipanggil dengan "/shortcut" di kolom chat. */
export interface QuickReply {
  id: number;
  shortcut: string;
  body: string;
}

/** Pilihan filter pesan auto kirim di tabel leads. */
export const DRAFT_FILTERS = [
  { value: "", label: "Semua pesan" },
  { value: "true", label: "Sudah ada pesan" },
  { value: "false", label: "Belum ada pesan" },
];

export const WA_CHECKS = [
  { value: "", label: "Semua status WA" },
  { value: "ok", label: "WA valid" },
  { value: "invalid", label: "WA tidak valid" },
  { value: "none", label: "WA belum dicek" },
];

export const TEMPLATE_VARS = ["{nama}", "{kategori}", "{alamat}", "{nomor}"];

/** Sama dengan RenderTemplate di Go: isian kosong dihapus beserta spasinya. */
export function renderTemplate(body: string, l: Pick<Lead, "name" | "category" | "address" | "phone">): string {
  return body
    .replaceAll("{nama}", l.name || "")
    .replaceAll("{kategori}", l.category || "")
    .replaceAll("{alamat}", l.address || "")
    .replaceAll("{nomor}", l.phone || "")
    .split("\n")
    .map((ln) => ln.replace(/[ \t]{2,}/g, " ").replace(/ +([,.!?])/g, "$1").trimEnd())
    .join("\n")
    .trim();
}

export interface DraftInput {
  template_id?: number;
  text?: string;
  lead_ids?: number[];
  server?: string;
  session?: string;
  only_empty?: boolean;
  label?: string;
  /** "" semua, "ok" terdaftar, "invalid" tidak terdaftar, "none" belum dicek. */
  wa_check?: string;
}

/** Filter calon leads (selalu hanya yang berstatus belum dichat). */
export interface CandidateFilter {
  server?: string;
  session?: string;
  only_empty?: boolean;
  label?: string;
  wa_check?: string;
}

/** Satu nomor pengirim. Field yang kosong mengikuti pengaturan umum. */
export interface AutoSendNumber {
  Server: string;
  Session: string;
  interval_minutes?: number;
  interval_max_minutes?: number;
  start_hour?: number | null;
  end_hour?: number | null;
}

/** Pengaturan efektif sebuah nomor setelah digabung dengan pengaturan umum. */
export interface NumberPlan {
  Server: string;
  Session: string;
  interval_minutes: number;
  interval_max_minutes: number;
  start_hour: number;
  end_hour: number;
  /** Nomor ini mengatur sendiri, tidak sekadar ikut pengaturan umum. */
  custom: boolean;
}

export interface AutoSendConfig {
  enabled: boolean;
  numbers: AutoSendNumber[];
  /** Pengaturan umum, dipakai nomor yang tidak mengatur sendiri. */
  interval_max_minutes: number;
  interval_minutes: number;
  start_hour: number;
  end_hour: number;
}

export interface AutoEvent {
  at: string;
  server: string;
  session: string;
  lead_id?: number;
  name?: string;
  phone?: string;
  ok: boolean;
  message: string;
}

export interface AutoSendStatus {
  config: AutoSendConfig;
  active: boolean;
  queued: number;
  now: string;
  numbers: { server: string; session: string; plan: NumberPlan; in_hours: boolean; last_sent?: string; next_at: string }[];
  events: AutoEvent[];
}

/** Rekap leads tiap jam ke grup WhatsApp internal. */
export interface RecapConfig {
  enabled: boolean;
  server: string;
  session: string;
  /** Dicoba berurutan kalau nomor utama mati. */
  backups: { Server: string; Session: string }[];
  /** Grup tujuan; tiap grup mendapat rekap yang sama. */
  chat_ids: string[];
  start_hour: number;
  end_hour: number;
}

export interface RecapLog {
  id: number;
  at: string;
  server?: string;
  session?: string;
  chat_id: string;
  ok: boolean;
  error?: string;
}

export interface RecapGroup {
  id: string;
  name: string;
  /** Nomor kita yang menjadi anggota grup. */
  sessions: { Server: string; Session: string }[];
}

export interface RecapStatus {
  config: RecapConfig;
  history: RecapLog[];
}

export interface NumberCheck {
  input: string;
  phone?: string;
  lead_id?: number;
  name?: string;
  status: "ok" | "invalid" | "format" | "error";
  error?: string;
}

export interface CheckReport {
  server: string;
  session: string;
  results: NumberCheck[];
  ok: number;
  invalid: number;
  failed: number;
  remaining_unchecked: number;
}

export interface CheckInput {
  phones?: string[];
  lead_ids?: number[];
  status?: string;
  limit?: number;
}

/** Filter nomor WA: session "-" = belum dipegang nomor mana pun, "" = semua. */
export interface AccountFilter {
  server: string;
  session: string;
}

/** File yang kita kirim lewat sistem ini. */
export interface Attachment {
  id: string;
  name: string;
  mimetype: string;
  size: number;
}

/** File siap kirim yang disimpan di server. */
export interface SavedFile extends Attachment {
  label: string;
}

export const MAX_FILE_SIZE = 16 << 20;
export const FILE_TYPES = ["image/jpeg", "image/png", "application/pdf"];

export interface Message {
  file?: Attachment;
  server: string;
  session: string;
  chat_id: string;
  from_me: boolean;
  body: string;
  ts: number;
}

/** Satu chat di halaman Chat (dari WAHA), ditandai kalau kontaknya leads. */
export interface InboxChat {
  server: string;
  session: string;
  chat_id: string;
  name: string;
  /** Nomor kontak; "" kalau tersembunyi (@lid yang tidak bisa dibaca). */
  phone: string;
  last_body: string;
  last_from_me: boolean;
  last_at: number;
  last_media: boolean;
  lead_id?: number;
  lead_name?: string;
  lead_status?: Status;
  lead_label?: string;
}

export interface InboxMessage {
  id: string;
  from_me: boolean;
  body: string;
  ts: number;
  has_media: boolean;
  /** Mis. "image/jpeg"; kosong kalau WAHA tidak memberitahunya. */
  media_type?: string;
  media_name?: string;
  /** Chat asal pesan, kalau berbeda dari chat yang dibuka. */
  chat_id?: string;
  file?: Attachment;
  /** Pengirim, hanya untuk pesan masuk di grup. Nama dan nomor bisa kosong. */
  sender_id?: string;
  sender_name?: string;
  sender_phone?: string;
  /** Pesan yang dikutip. from kosong = penulisnya tidak diketahui. */
  quote?: { body: string; media?: boolean; from?: "me" | "contact" };
}

export interface InboxChats {
  chats: InboxChat[];
  /** Nomor yang gagal dibaca (sesi mati, WAHA lambat). */
  warnings: string[];
  /** Nomor yang penyimpanan chatnya (store NOWEB) belum aktif. */
  need_store?: Account[];
}

export interface InboxRoom {
  messages: InboxMessage[];
  lead: Lead | null;
}

export interface LeadDetail {
  lead: Lead;
  messages: Message[];
  /** Alasan riwayat dari WAHA gagal ditarik; kosong = berhasil. */
  sync_error?: string;
  /** Permintaan berhenti dari kontak ini; null = tidak ada. */
  opt_out?: OptOut | null;
}

/** Kontak yang tidak dikirimi pesan otomatis apa pun. */
export interface OptOut {
  phone: string;
  lead_id?: number;
  name: string;
  at: number;
  /** Pesannya; "" = tidak tercatat atau chatnya sudah dihapus. */
  body: string;
  /** Belum pasti minta berhenti; menunggu diputuskan. */
  review: boolean;
}

export interface LeadPatch {
  status?: Status;
  next_followup?: string;
  note?: string;
  name?: string;
  /** Keduanya "" = kosongkan pemegang. */
  wa_server?: string;
  wa_session?: string;
  /** "" = keluarkan dari antrian auto kirim. */
  draft?: string;
  /** Label leads (kategori, mis. orang tua atau siswa); "" = hapus. */
  label?: string;
}

export interface LabelCount {
  label: string;
  total: number;
}

export interface ImportResult {
  inserted: number;
  duplicates: number;
  /** Nomor lama yang diisi label/pesan yang tadinya kosong. */
  updated?: number;
  invalid: string[];
  fileName: string;
}

export interface QR {
  mimetype: string;
  data: string;
}

export interface ServerInfo {
  name: string;
  url: string;
  api_key_hint: string;
  has_api_key: boolean;
  created_at: number;
  webhook: boolean;
}

export interface ServerInput {
  name?: string;
  url: string;
  /** null/undefined saat ubah = API key lama tetap dipakai */
  api_key?: string | null;
  force?: boolean;
}

export interface ServerSaved {
  server: ServerInfo;
  sessions: number;
}

/** Pratinjau pesan: belum terkirim sampai ConfirmMessage dipanggil dengan kodenya. */
export interface SendPreview {
  confirm_code: string;
  server: string;
  session: string;
  to: string;
  text: string;
  /** true = kontak belum pernah membalas (kena jeda per nomor). */
  cold: boolean;
  expires_at: string;
  note: string;
  /** Terisi kalau yang akan dikirim file; text = caption. */
  file?: Omit<Attachment, "id">;
}

export interface SendResult {
  sent: boolean;
  server: string;
  session: string;
  to: string;
  warning?: string;
  file?: Attachment;
}

export interface McpEndpoint {
  kind: "daily" | "admin";
  url: string;
  token: string;
  /** URL dengan token di dalamnya, untuk connector claude.ai. */
  connector_url?: string;
}

/** Sambungan ChatGPT yang masih aktif. last_used_at 0 = belum pernah dipakai. */
export interface ChatGPTConnection {
  id: string;
  name: string;
  created_at: number;
  last_used_at: number;
}

export interface ChatGPTInfo {
  /** unavailable = dinyalakan, tapi pengaturan servernya salah. */
  status: "ready" | "disabled" | "unavailable";
  url: string;
  connections: ChatGPTConnection[];
}

export interface McpInfo {
  endpoints: McpEndpoint[];
}

/** Angka satu hari WIB. */
export interface TodayStats {
  sent_auto: number;
  failed_auto: number;
  sent_manual: number;
  /** replies = jumlah pesan balasan; repliers = jumlah leads yang membalas. */
  replies: number;
  repliers: number;
  new_leads: number;
  minat: number;
  deal: number;
  tidak_minat: number;
}

export interface NumberDay {
  server: string;
  session: string;
  sent: number;
  failed: number;
  replies: number;
  repliers: number;
  last_sent?: string;
  last_error?: string;
}

export interface DayPoint {
  day: string;
  sent: number;
  failed: number;
  replies: number;
  repliers: number;
}

/** Jumlah sepanjang rentang tren. repliers dihitung unik sepanjang rentang,
 *  jadi sengaja bukan hasil penjumlahan angka harian. */
export interface RangeTotals {
  sent: number;
  failed: number;
  replies: number;
  repliers: number;
}

/** Corong kumulatif: tiap tahap menghitung leads yang pernah sampai ke sana. */
export interface Funnel {
  total: number;
  dichat: number;
  membalas: number;
  minat: number;
  deal: number;
  tidak_minat: number;
  status: Record<string, number>;
}

export interface FailureEvent {
  at: string;
  source?: string;
  ok: boolean;
  lead_id?: number;
  name?: string;
  phone?: string;
  server?: string;
  session?: string;
  detail?: string;
}

export interface Stats {
  day: string;
  now: string;
  days: number;
  server?: string;
  session?: string;
  today: TodayStats;
  totals: RangeTotals;
  numbers: NumberDay[];
  series: DayPoint[];
  funnel: Funnel;
  failures: FailureEvent[];
  queued: number;
  autosend_active: boolean;
  autosend_enabled: boolean;
  /** Kapasitas kiriman per hari dengan pengaturan sekarang. */
  capacity_per_day: number;
}

/** Penyedia AI yang alamatnya sudah diketahui sistem; "custom" = isi sendiri. */
export interface AIPreset {
  kind: string;
  label: string;
  base_url: string;
}

export interface AIProvider {
  id: number;
  name: string;
  kind: string;
  kind_label: string;
  base_url: string;
  api_key_hint: string;
  model: string;
  /** Yang dipakai menulis draft auto follow up. */
  main: boolean;
  status: "ok" | "error" | "unknown";
  error?: string;
  latency_ms: number;
  checked_at: number;
  /** USD per 1 juta token; null = belum diisi. */
  price_in: number | null;
  price_out: number | null;
}

export interface Reason {
  label: string;
  points: number;
}

export interface Fact {
  kind: string;
  text: string;
}

export interface Insight {
  intent: string;
  confidence: number;
  /** Kutipan pesan kontak yang menjadi dasar intent. */
  evidence: string;
  stage: string;
  summary: string;
  facts: Fact[];
  next_action: string;
  handover_reason?: string;
  source: string;
  model?: string;
  updated_at: number;
}

export interface LeadInsight {
  lead_id: number;
  name: string;
  phone: string;
  label: string;
  status: Status;
  session: string;
  score: number;
  /** Jumlah poinnya selalu sama dengan score. */
  reasons: Reason[];
  opt_out: boolean;
  needs_human: boolean;
  /** null = belum dianalisis. */
  insight: Insight | null;
  history?: { msg_ts: number; intent: string; confidence: number; evidence: string; source: string }[];
}

export interface InsightConfig {
  enabled: boolean;
  include_inbound: boolean;
  daily_limit: number;
}

export interface InsightStatus {
  config: InsightConfig;
  leads: LeadInsight[];
  total: number;
  analyzed_today: number;
  error?: string;
}

export interface AIUsageRow {
  purpose: string;
  provider: string;
  model: string;
  calls: number;
  errors: number;
  tokens_in: number;
  tokens_out: number;
  cost_usd: number;
  /** Permintaan yang biayanya tidak diketahui (harga token belum diisi). */
  unpriced: number;
  latency_ms: number;
}

export interface AuditEntry {
  id: number;
  ts: number;
  actor: string;
  action: string;
  target?: string;
  ok: boolean;
  detail?: string;
}

export interface AIInput {
  id?: number;
  name: string;
  kind: string;
  base_url: string;
  /** null = pakai API key yang tersimpan. */
  api_key: string | null;
  model: string;
  price_in: number | null;
  price_out: number | null;
  force?: boolean;
}

export interface Persona {
  id: number;
  name: string;
  instructions: string;
  facts: string;
}

export type FollowScope = "semua" | "belum_balas" | "minat";

export interface FollowUpConfig {
  enabled: boolean;
  /** true = kirim tanpa ditinjau, kecuali draft yang perlu dicek. */
  auto: boolean;
  persona_id: number;
  scope: FollowScope;
  /** Ikutkan kontak yang mengirim pesan duluan; bawaannya tidak, karena bisa chat pribadi. */
  include_inbound: boolean;
  days: number[];
  start_hour: number;
  end_hour: number;
  daily_limit: number;
}

export interface FollowUpDraft {
  id: number;
  lead_id: number;
  step: number;
  body: string;
  status: "review" | "approved" | "sending" | "sent" | "discarded" | "uncertain";
  reason?: string;
  provider: string;
  model: string;
  persona: string;
  created_at: number;
  updated_at: number;
  name: string;
  phone: string;
  label: string;
  server: string;
  session: string;
}

export interface FollowUpStatus {
  config: FollowUpConfig;
  active: boolean;
  drafts: FollowUpDraft[];
  recent: FollowUpDraft[];
  draft_today: number;
  error?: string;
}

export type ReplyAudience = "leads" | "semua";

/** Auto balas: pengaturan umum. */
export interface ReplyConfig {
  enabled: boolean;
  human_pause_minutes: number;
  max_per_hour: number;
  max_per_day: number;
  ai_per_day: number;
  /** Hanya test_phones yang dibalas, juga kalau bukan leads. */
  test_mode: boolean;
  test_phones: string[];
}

export interface ReplyNumber {
  server: string;
  session: string;
  phone: string;
  enabled: boolean;
  /** true = kirim tanpa ditinjau. */
  auto: boolean;
  persona_id: number;
  persona: string;
  audience: ReplyAudience;
  delay_seconds: number;
  max_wait_seconds: number;
  start_hour: number;
  end_hour: number;
  active: boolean;
  problem?: string;
  sent_today: number;
}

/** Yang tidak diisi tidak diubah. */
export type ReplyChange = Partial<ReplyConfig> & {
  number?: Pick<ReplyNumber, "server" | "session"> & Partial<ReplyNumber>;
};

export interface AutoReply {
  id: number;
  server: string;
  session: string;
  phone: string;
  lead_id?: number;
  name: string;
  /** Jumlah pesan pelanggan yang dijawab sekaligus. */
  messages: number;
  incoming: string;
  body: string;
  status: "waiting" | "writing" | "ready" | "review" | "approved" | "sending" | "sent" | "handover" | "discarded" | "uncertain";
  reason?: string;
  manual: boolean;
  handled: boolean;
  persona: string;
  model: string;
  tokens_in: number;
  tokens_out: number;
  /** null = harga token belum diisi. */
  cost_usd: number | null;
  latency_ms: number;
  error?: string;
  last_ts: number;
  sent_at?: number;
  created_at: number;
}

export interface ReplyPause {
  server: string;
  session: string;
  /** Kosong = seluruh nomor. */
  contact: string;
  lead_id?: number;
  name?: string;
  /** -1 = sampai dilanjutkan. */
  until: number;
  reason: string;
}

export interface ReplyStatus {
  config: ReplyConfig;
  numbers: ReplyNumber[];
  open: AutoReply[];
  needs_human: AutoReply[];
  paused: ReplyPause[];
  ai_today: number;
}

/** lead_id dan phone kosong = seluruh nomor. */
export interface ReplyPauseInput {
  server: string;
  session: string;
  lead_id?: number;
  phone?: string;
  /** 0 = sampai dilanjutkan. */
  minutes?: number;
  resume?: boolean;
}

export interface ReplyTest {
  result: "kirim" | "draft" | "serahkan_ke_cs" | "tidak_dibalas";
  reply: string;
  reason?: string;
  error?: string;
  persona: string;
  blockers: string[];
  tokens_in: number;
  tokens_out: number;
  latency_ms: number;
}

export interface RetryPreview {
  reply_id: number;
  queued: boolean;
  reply?: string;
  /** Pesan pelanggan yang dijawab. */
  incoming?: string;
  /** "siap", atau alasan AI tetap tidak bisa menjawab. */
  result: string;
  error?: string;
  confirm_code?: string;
  /** Jenis pesannya menurut AI, mis. "automated_menu". */
  classification?: string;
  classification_reason?: string;
  can_generate_draft?: boolean;
  can_auto_send?: boolean;
  requires_human_review?: boolean;
  /** Orang boleh mengirimnya, lewat tombol Kirim atau kotak ketik. */
  can_manual_send?: boolean;
  /** Kenapa tidak dikirim otomatis, dan sumbernya. */
  blocker_reason?: string;
  blocker_source?: "persona" | "system_prompt" | "classifier" | "output_validation" | "backend";
  /** Jenis lampiran di pesan yang dijawab; AI tidak membukanya. */
  attachments?: string[];
  /** Hal di draft yang harus dicek sebelum dikirim. */
  warning?: string;
}

/** Jenis pesan selain tulisan orang, untuk keterangan di draft. */
export const MESSAGE_CLASSES: Record<string, string> = {
  automated_greeting: "Sapaan otomatis",
  automated_registration_form: "Formulir pendaftaran otomatis",
  automated_menu: "Menu chatbot",
  automated_away_message: "Pesan di luar jam kerja",
  business_redirect: "Pengalihan ke kontak lain",
  mixed_conversation: "Pesan otomatis, lalu pesan orang",
  opt_out: "Minta berhenti dihubungi",
  unknown: "Jenis pesan tidak pasti",
};

export interface ChatReplyState {
  /** Nomor ini memakai auto balas dan kontaknya termasuk yang dibalas. */
  available: boolean;
  paused: boolean;
  until: number;
  reason?: string;
}

/** Satu leads di satu nomor; server dan session kosong = nomor pemegangnya. */
export interface HandlerRef {
  server: string;
  session: string;
  lead_id: number;
}

/** Siapa yang memegang percakapan sekarang. */
export interface Handler extends HandlerRef {
  handler: "ai" | "cs";
  /** false = auto balas tidak berlaku untuk kontak ini; lihat reason. */
  can_assign: boolean;
  reason?: string;
  /** Kapan kembali ke AI; -1 = sampai diserahkan, 0 = tidak diketahui. */
  until: number;
  /** false = tulisan AI ditinjau dulu. */
  auto: boolean;
  needs_human: boolean;
}

export interface Api {
  GetSettings(): Promise<Settings>;
  Login(baseUrl: string, username: string, password: string): Promise<{ expiresAt: string }>;
  Logout(): Promise<void>;
  Accounts(): Promise<Account[]>;
  /** waCheck: "" semua, "ok" valid, "invalid" tidak valid, "none" belum dicek. */
  /** label: "" semua, "-" belum berlabel. */
  /** hasDraft: "" semua, "true" sudah ada pesan, "false" belum ada pesan. */
  Leads(status: string, q: string, server: string, session: string, waCheck: string, label: string, hasDraft: string): Promise<Lead[]>;
  Labels(): Promise<LabelCount[]>;
  Counts(): Promise<Record<string, number>>;
  Lead(id: number): Promise<LeadDetail>;
  UpdateLead(id: number, p: LeadPatch): Promise<Lead>;
  Followups(server: string, session: string): Promise<Lead[]>;
  ImportCSVFile(source: string): Promise<ImportResult | null>;
  CreateSession(server: string, session: string): Promise<void>;
  QR(server: string, session: string): Promise<QR>;
  SessionAction(server: string, session: string, action: string): Promise<void>;
  EnableChatStore(server: string, session: string): Promise<void>;
  SetWebhook(server: string, session: string, on: boolean): Promise<{ webhook: string }>;
  Servers(): Promise<ServerInfo[]>;
  AddServer(input: ServerInput): Promise<ServerSaved>;
  UpdateServer(name: string, input: ServerInput): Promise<ServerSaved>;
  DeleteServer(name: string): Promise<void>;
  McpInfo(): Promise<McpInfo>;
  ChatGPTInfo(): Promise<ChatGPTInfo>;
  DisconnectChatGPT(id: string): Promise<void>;
  /** session kosong = nomor yang memegang leads tujuan. */
  PrepareMessage(to: string, text: string, server: string, session: string): Promise<SendPreview>;
  ConfirmMessage(code: string): Promise<SendResult>;
  /** Pratinjau file (unggahan baru atau file tersimpan); belum terkirim sampai ConfirmMessage. */
  PrepareFile(to: string, caption: string, server: string, session: string, file: File | SavedFile): Promise<SendPreview>;
  SavedFiles(): Promise<SavedFile[]>;
  AddSavedFile(label: string, file: File): Promise<SavedFile>;
  DeleteSavedFile(id: string): Promise<void>;
  CancelMessage(code: string): Promise<void>;
  /** URL gambar untuk ditampilkan (blob: atau data:). */
  FileURL(id: string): Promise<string>;
  /** Unduh / simpan file yang pernah dikirim. */
  SaveFile(id: string, name: string): Promise<void>;
  Templates(): Promise<Template[]>;
  SaveTemplate(t: Template): Promise<Template>;
  DeleteTemplate(id: number): Promise<void>;
  QuickReplies(): Promise<QuickReply[]>;
  SaveQuickReply(q: QuickReply): Promise<QuickReply>;
  DeleteQuickReply(id: number): Promise<void>;
  AIProviders(): Promise<{ providers: AIProvider[]; presets: AIPreset[] }>;
  /** Dites dulu; gagal tes = error berawalan UNREACHABLE, bisa diulang dengan force. */
  SaveAI(input: AIInput): Promise<AIProvider>;
  DeleteAI(id: number): Promise<void>;
  TestAI(id: number): Promise<AIProvider>;
  SetMainAI(id: number): Promise<AIProvider>;
  /** Memeriksa API key sekaligus mengambil daftar modelnya. */
  AIModels(input: AIInput): Promise<{ models: string[] }>;
  Personas(): Promise<Persona[]>;
  SavePersona(p: Persona): Promise<Persona>;
  DeletePersona(id: number): Promise<void>;
  /** Contoh pesan dari AI; tidak menyimpan dan tidak mengirim. lead_id 0 = obrolan contoh. */
  TryPersona(input: Persona & { lead_id: number }): Promise<{ text: string; warning: string }>;
  InsightStatus(): Promise<InsightStatus>;
  SetInsightConfig(cfg: InsightConfig): Promise<InsightStatus>;
  LeadInsight(id: number): Promise<LeadInsight>;
  /** Analisis sekarang; isi chat dikirim ke penyedia AI utama. */
  AnalyzeLead(id: number): Promise<LeadInsight>;
  SaveMemory(id: number, summary: string, facts: Fact[]): Promise<void>;
  ResolveHandover(id: number): Promise<void>;
  OptOuts(): Promise<{ entries: OptOut[] }>;
  /** Boleh dihubungi lagi; STOP yang baru tetap berlaku. */
  AllowContact(phone: string): Promise<void>;
  /** Pastikan kontak yang menunggu diputuskan memang minta berhenti. */
  ConfirmOptOut(phone: string): Promise<void>;
  AIUsage(days: number): Promise<{ days: number; rows: AIUsageRow[] }>;
  /** before 0 = terbaru; selain itu id terakhir dari halaman sebelumnya. */
  AuditLog(before: number): Promise<{ entries: AuditEntry[] }>;
  FollowUpStatus(): Promise<FollowUpStatus>;
  SetFollowUp(cfg: FollowUpConfig): Promise<FollowUpStatus>;
  /** body "" = kirim isi apa adanya. */
  ApproveFollowUp(id: number, body: string): Promise<void>;
  DiscardFollowUp(id: number): Promise<void>;
  AutoReplyStatus(): Promise<ReplyStatus>;
  /** Mengaktifkan pengiriman otomatis tanpa confirm = error berawalan CONFIRM_AUTO, satu akibat per baris. */
  SetAutoReply(change: ReplyChange, confirm: boolean): Promise<ReplyStatus>;
  PauseAutoReply(input: ReplyPauseInput): Promise<void>;
  /** body "" = kirim isi apa adanya. */
  ApproveReply(id: number, body: string): Promise<void>;
  /** Buang draft, atau tandai yang perlu dijawab CS sudah selesai. */
  DiscardReply(id: number): Promise<void>;
  /** before 0 = terbaru; selain itu id terakhir dari halaman sebelumnya. */
  /** Tanpa kode: AI menulis ulang, belum dikirim. Dengan kode: teks itu dikirim. */
  /** text: isi yang diubah CS; kosong = teks AI. */
  RetryAutoReply(id: number, code: string, text?: string): Promise<RetryPreview>;
  /** AI menjawab semua pesan leads yang belum dijawab; langkahnya sama dengan RetryAutoReply. */
  AnswerWithAI(target: HandlerRef, code: string, text?: string): Promise<RetryPreview>;
  AutoReplyHistory(before: number): Promise<{ entries: AutoReply[] }>;
  /** Simulasi; tidak mengirim dan tidak menyimpan. */
  TestAutoReply(input: { message: string; server: string; session: string; persona_id: number }): Promise<ReplyTest>;
  Handlers(items: HandlerRef[]): Promise<{ handlers: Handler[] }>;
  /** Yang auto balasnya tidak berlaku dilewati (skipped). */
  AssignHandler(items: HandlerRef[], to: "ai" | "cs"): Promise<{ updated: number; skipped: number }>;
  ChatReplyState(server: string, session: string, leadId: number): Promise<ChatReplyState>;
  ApplyDrafts(input: DraftInput): Promise<{ updated: number }>;
  /** Calon leads yang cocok dengan filter, untuk ditinjau sebelum diisi pesan. */
  Candidates(filter: CandidateFilter): Promise<Lead[]>;
  DeleteLeads(ids: number[]): Promise<{ deleted: number }>;
  /** code "" = pratinjau, belum menghapus apa pun. */
  DeleteLeadsByFilter(filter: LeadDeleteFilter, code: string): Promise<LeadDeleteResult>;
  /** Pindahkan banyak leads ke satu nomor WA; server & session kosong melepaskan. */
  AssignLeads(input: { lead_ids: number[]; server: string; session: string }): Promise<{ updated: number }>;
  /** day "" = hari ini WIB; days = panjang tren (default 14);
   *  session "" = semua nomor WA. */
  Stats(day: string, days: number, server: string, session: string): Promise<Stats>;
  AutoSendStatus(): Promise<AutoSendStatus>;
  SetAutoSend(cfg: AutoSendConfig): Promise<AutoSendStatus>;
  CheckNumbers(input: CheckInput): Promise<CheckReport>;
  RecapStatus(): Promise<RecapStatus>;
  SetRecap(cfg: RecapConfig): Promise<RecapStatus>;
  /** Grup WhatsApp yang bisa dipilih sebagai tujuan rekap. */
  RecapGroups(): Promise<{ groups: RecapGroup[]; warnings: string[] }>;
  /** Teks rekap saat ini; tidak mengirim apa pun. */
  RecapPreview(): Promise<{ text: string }>;
  /** Nomor yang tampil di halaman Chat: webhook sistem ini terpasang. */
  InboxAccounts(): Promise<Account[]>;
  /** session "" = semua nomor Chat. */
  InboxChats(server: string, session: string): Promise<InboxChats>;
  /** Grup yang diikuti nomor-nomor itu; hanya bisa dibaca. */
  InboxGroups(server: string, session: string): Promise<InboxChats>;
  /** Hapus dari dashboard saja; WhatsApp di HP tidak berubah. */
  DeleteChat(server: string, session: string, chat: string): Promise<void>;
  InboxMessages(server: string, session: string, chat: string): Promise<InboxRoom>;
  /** URL isi media satu pesan (blob: atau data:); lepaskan dengan URL.revokeObjectURL. */
  InboxMedia(server: string, session: string, chat: string, id: string): Promise<{ url: string; type: string }>;
  /** Formulir dan branding; dipakai lewat lib/forms.ts dan lib/brand.tsx, yang memberi tipe. */
  Call(method: string, path: string, body?: unknown): Promise<unknown>;
  Upload(path: string, fields: Record<string, string>, file: File): Promise<unknown>;
  /** Unduh lalu simpan ke komputer. */
  Download(path: string, name: string): Promise<void>;
  /** Buka alamat di browser. */
  Open(url: string): Promise<void>;
}

declare global {
  interface Window {
    go?: { main?: { App?: Api } };
  }
}

/** Dashboard web di /dashboard (build dengan `npm run build:web`). */
export const isWeb = !window.go?.main?.App && import.meta.env.MODE === "web";
export const isMock = !window.go?.main?.App && !isWeb;
const desktop = window.go?.main?.App;
export const api: Api = desktop ? desktopApi(desktop) : isWeb ? webApi : mockApi;

/** Objek File dan blob tidak bisa lewat jembatan Wails: diubah ke base64. */
function desktopApi(app: Api): Api {
  const go = app as unknown as {
    PrepareFile(to: string, caption: string, server: string, session: string, name: string, data: string): Promise<SendPreview>;
    PrepareSavedFile(to: string, caption: string, server: string, session: string, id: string): Promise<SendPreview>;
    AddSavedFile(label: string, name: string, data: string): Promise<SavedFile>;
    FileData(id: string): Promise<{ mimetype: string; data: string }>;
    MediaData(server: string, session: string, chat: string, id: string): Promise<{ mimetype: string; data: string }>;
    CallAPI(method: string, path: string, body: string): Promise<string>;
    UploadAPI(path: string, fields: Record<string, string>, name: string, data: string): Promise<string>;
    DownloadAPI(path: string, name: string): Promise<void>;
    OpenURL(url: string): Promise<void>;
  };
  const base64 = async (file: File) => {
    const url = await new Promise<string>((resolve, reject) => {
      const r = new FileReader();
      r.onload = () => resolve(r.result as string);
      r.onerror = () => reject("File tidak bisa dibaca.");
      r.readAsDataURL(file);
    });
    return url.slice(url.indexOf(",") + 1);
  };
  return {
    ...app,
    async PrepareFile(to, caption, server, session, file) {
      if (!(file instanceof File)) return go.PrepareSavedFile(to, caption, server, session, file.id);
      return go.PrepareFile(to, caption, server, session, file.name, await base64(file));
    },
    async AddSavedFile(label, file) {
      return go.AddSavedFile(label, file.name, await base64(file));
    },
    async FileURL(id) {
      const f = await go.FileData(id);
      return `data:${f.mimetype};base64,${f.data}`;
    },
    async InboxMedia(server, session, chat, id) {
      const f = await go.MediaData(server, session, chat, id);
      return { url: `data:${f.mimetype};base64,${f.data}`, type: f.mimetype };
    },
    async Call(method, path, body) {
      const raw = await go.CallAPI(method, path, body === undefined ? "" : JSON.stringify(body));
      return raw ? JSON.parse(raw) : undefined;
    },
    async Upload(path, fields, file) {
      return JSON.parse(await go.UploadAPI(path, fields, file.name, await base64(file)));
    },
    Download: (path, name) => go.DownloadAPI(path, name),
    Open: (url) => go.OpenURL(url),
  };
}

export const SESSION_EXPIRED = "SESSION_EXPIRED";
export const UNREACHABLE = "UNREACHABLE:";
export const CONFIRM_AUTO = "CONFIRM_AUTO:";

/** Wails mengirim error Go sebagai string. */
export function errorText(e: unknown): string {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return "Terjadi kesalahan";
}
