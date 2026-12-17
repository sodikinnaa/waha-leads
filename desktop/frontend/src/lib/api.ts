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
}

/** Filter nomor WA: session "-" = belum dipegang nomor mana pun, "" = semua. */
export interface AccountFilter {
  server: string;
  session: string;
}

export interface Message {
  server: string;
  session: string;
  chat_id: string;
  from_me: boolean;
  body: string;
  ts: number;
}

export interface LeadDetail {
  lead: Lead;
  messages: Message[];
}

export interface LeadPatch {
  status?: Status;
  next_followup?: string;
  note?: string;
  name?: string;
  /** Keduanya "" = kosongkan pemegang. */
  wa_server?: string;
  wa_session?: string;
}

export interface ImportResult {
  inserted: number;
  duplicates: number;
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
}

export interface SendResult {
  sent: boolean;
  server: string;
  session: string;
  to: string;
  warning?: string;
}

export interface McpEndpoint {
  kind: "daily" | "admin";
  url: string;
  token: string;
}

export interface McpInfo {
  endpoints: McpEndpoint[];
}

export interface Api {
  GetSettings(): Promise<Settings>;
  Login(baseUrl: string, username: string, password: string): Promise<{ expiresAt: string }>;
  Logout(): Promise<void>;
  Accounts(): Promise<Account[]>;
  Leads(status: string, q: string, server: string, session: string): Promise<Lead[]>;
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
}

declare global {
  interface Window {
    go?: { main?: { App?: Api } };
  }
}

/** Dashboard web di /dashboard (build dengan `npm run build:web`). */
export const isWeb = !window.go?.main?.App && import.meta.env.MODE === "web";
export const isMock = !window.go?.main?.App && !isWeb;
export const api: Api = window.go?.main?.App ?? (isWeb ? webApi : mockApi);

export const SESSION_EXPIRED = "SESSION_EXPIRED";
export const UNREACHABLE = "UNREACHABLE:";

/** Wails mengirim error Go sebagai string. */
export function errorText(e: unknown): string {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return "Terjadi kesalahan";
}
