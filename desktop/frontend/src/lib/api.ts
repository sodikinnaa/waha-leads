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
  { value: "deal", label: "Deal" },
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
  file?: Attachment;
}

export interface InboxChats {
  chats: InboxChat[];
  /** Nomor yang gagal dibaca (sesi mati, WAHA lambat). */
  warnings: string[];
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
  /** Label leads (kategori usaha); "" = hapus. */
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
  SetWebhook(server: string, session: string, on: boolean): Promise<{ webhook: string }>;
  Servers(): Promise<ServerInfo[]>;
  AddServer(input: ServerInput): Promise<ServerSaved>;
  UpdateServer(name: string, input: ServerInput): Promise<ServerSaved>;
  DeleteServer(name: string): Promise<void>;
  McpInfo(): Promise<McpInfo>;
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
  ApplyDrafts(input: DraftInput): Promise<{ updated: number }>;
  /** Calon leads yang cocok dengan filter, untuk ditinjau sebelum diisi pesan. */
  Candidates(filter: CandidateFilter): Promise<Lead[]>;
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
  InboxMessages(server: string, session: string, chat: string): Promise<InboxRoom>;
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
  };
}

export const SESSION_EXPIRED = "SESSION_EXPIRED";
export const UNREACHABLE = "UNREACHABLE:";

/** Wails mengirim error Go sebagai string. */
export function errorText(e: unknown): string {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return "Terjadi kesalahan";
}
