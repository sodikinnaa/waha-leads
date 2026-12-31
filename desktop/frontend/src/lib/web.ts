// Implementasi Api untuk dashboard web yang disajikan backend di /dashboard.
// Memanggil /api/... di origin yang sama (tanpa CORS). Token login disimpan di
// localStorage supaya berlaku di semua tab: link percakapan (#chat/<id>) yang
// dibuka di tab baru tidak meminta login lagi. Masa berlakunya diatur server.

import type { Api, ImportResult } from "./api";

const TOKEN_KEY = "waha-leads.token";
const USER_KEY = "waha-leads.username";
// Sama dengan konstanta di api.ts; ditulis ulang supaya tidak ada impor melingkar.
const SESSION_EXPIRED = "SESSION_EXPIRED";
const UNREACHABLE = "UNREACHABLE:";
const CONFIRM_AUTO = "CONFIRM_AUTO:";

// Rilis lama menyimpan token per tab: pindahkan supaya yang sedang masuk tidak
// perlu login ulang.
const perTab = sessionStorage.getItem(TOKEN_KEY);
if (perTab) {
  if (!localStorage.getItem(TOKEN_KEY)) localStorage.setItem(TOKEN_KEY, perTab);
  sessionStorage.removeItem(TOKEN_KEY);
}

export const hasWebSession = () => !!localStorage.getItem(TOKEN_KEY);

/** Panggil fn saat tab lain masuk atau keluar. Mengembalikan fungsi untuk berhenti. */
export function onWebSession(fn: (authed: boolean) => void): () => void {
  const onStorage = (e: StorageEvent) => {
    if (e.key === TOKEN_KEY || e.key === null) fn(hasWebSession());
  };
  window.addEventListener("storage", onStorage);
  return () => window.removeEventListener("storage", onStorage);
}

/** Buang token yang ditolak server, kecuali tab lain sudah login ulang. */
function dropToken(tok: string) {
  if (localStorage.getItem(TOKEN_KEY) === tok) localStorage.removeItem(TOKEN_KEY);
}

async function request<T>(method: string, path: string, body?: unknown, auth = true): Promise<T> {
  const headers: Record<string, string> = {};
  // FormData: browser sendiri yang mengisi Content-Type beserta boundary-nya.
  const form = body instanceof FormData;
  if (body !== undefined && !form) headers["Content-Type"] = "application/json";
  const tok = auth ? localStorage.getItem(TOKEN_KEY) : null;
  if (auth) {
    if (!tok) throw SESSION_EXPIRED;
    headers.Authorization = `Bearer ${tok}`;
  }
  let resp: Response;
  try {
    resp = await fetch(path, { method, headers, body: body === undefined ? undefined : form ? body : JSON.stringify(body) });
  } catch {
    throw "Server tidak bisa dihubungi. Cek koneksi internet.";
  }
  const raw = await resp.text();
  if (resp.status === 401) {
    if (tok) dropToken(tok);
    throw SESSION_EXPIRED;
  }
  if (!resp.ok) {
    try {
      const e = JSON.parse(raw) as { error?: string; unreachable?: boolean; confirm_required?: boolean; effects?: string[] };
      if (e.confirm_required) throw CONFIRM_AUTO + (e.effects ?? []).join("\n");
      if (e.error) throw e.unreachable ? UNREACHABLE + e.error : e.error;
    } catch (thrown) {
      if (typeof thrown === "string") throw thrown;
    }
    throw `Server membalas ${resp.status}`;
  }
  return (raw ? JSON.parse(raw) : undefined) as T;
}

const enc = encodeURIComponent;

/** Buka dialog pilih file CSV. null kalau dibatalkan. */
function pickCSV(): Promise<File | null> {
  return new Promise((resolve) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = ".csv,text/csv";
    input.onchange = () => resolve(input.files?.[0] ?? null);
    input.addEventListener("cancel", () => resolve(null));
    input.click();
  });
}

// File butuh header Authorization, jadi tidak bisa langsung jadi src/href.
const blobs = new Map<string, Promise<string>>();
function fileURL(id: string): Promise<string> {
  let p = blobs.get(id);
  if (!p) {
    p = (async () => {
      const tok = localStorage.getItem(TOKEN_KEY);
      if (!tok) throw SESSION_EXPIRED;
      const resp = await fetch(`/api/files/${enc(id)}`, { headers: { Authorization: `Bearer ${tok}` } });
      if (resp.status === 401) {
        dropToken(tok);
        throw SESSION_EXPIRED;
      }
      if (!resp.ok) throw resp.status === 404 ? "File sudah tidak ada di server." : `Server membalas ${resp.status}`;
      return URL.createObjectURL(await resp.blob());
    })();
    blobs.set(id, p);
    p.catch(() => blobs.delete(id));
  }
  return p;
}

/** Isi media satu pesan. Tidak disimpan di sini; browser menyimpannya di cache HTTP. */
async function mediaURL(path: string): Promise<{ url: string; type: string }> {
  const tok = localStorage.getItem(TOKEN_KEY);
  if (!tok) throw SESSION_EXPIRED;
  let resp: Response;
  try {
    resp = await fetch(path, { headers: { Authorization: `Bearer ${tok}` } });
  } catch {
    throw "Server tidak bisa dihubungi. Cek koneksi internet.";
  }
  if (resp.status === 401) {
    dropToken(tok);
    throw SESSION_EXPIRED;
  }
  if (!resp.ok) {
    const e = (await resp.json().catch(() => ({}))) as { error?: string };
    throw e.error || `Server membalas ${resp.status}`;
  }
  const blob = await resp.blob();
  return { url: URL.createObjectURL(blob), type: blob.type };
}

export const webApi: Api = {
  async GetSettings() {
    return { baseUrl: location.origin, username: localStorage.getItem(USER_KEY) || "admin" };
  },
  async Login(_baseUrl, username, password) {
    try {
      const out = await request<{ token: string; expires_at: string }>(
        "POST",
        "/api/admin/login",
        { username, password },
        false,
      );
      localStorage.setItem(TOKEN_KEY, out.token);
      localStorage.setItem(USER_KEY, username);
      return { expiresAt: out.expires_at };
    } catch (e) {
      if (e === SESSION_EXPIRED) throw "username atau password salah";
      throw e;
    }
  },
  async Logout() {
    try {
      await request("POST", "/api/admin/logout");
    } catch {
      /* sesi mungkin sudah habis; tetap keluar */
    }
    localStorage.removeItem(TOKEN_KEY);
  },
  Accounts: () => request("GET", "/api/accounts"),
  Leads(status, q, server, session, waCheck, label, hasDraft) {
    const v = new URLSearchParams();
    if (status) v.set("status", status);
    if (q) v.set("q", q);
    if (server) v.set("server", server);
    if (session) v.set("session", session);
    if (waCheck) v.set("wa_check", waCheck);
    if (label) v.set("label", label);
    if (hasDraft) v.set("has_draft", hasDraft);
    return request("GET", "/api/leads?" + v.toString());
  },
  Counts: () => request("GET", "/api/leads/counts"),
  Labels: () => request("GET", "/api/leads/labels"),
  Lead: (id) => request("GET", `/api/leads/${id}`),
  UpdateLead: (id, p) => request("PATCH", `/api/leads/${id}`, p),
  async Followups(server, session) {
    const v = new URLSearchParams();
    if (server) v.set("server", server);
    if (session) v.set("session", session);
    const out = await request<{ leads: Awaited<ReturnType<Api["Followups"]>> }>("GET", "/api/followups?" + v.toString());
    return out?.leads ?? [];
  },
  async ImportCSVFile(source) {
    const file = await pickCSV();
    if (!file) return null;
    if (file.size > 9 << 20) throw "File terlalu besar (maksimal 9 MB).";
    const csv = await file.text();
    const out = await request<ImportResult>("POST", "/api/leads/import", { csv, source });
    return { ...out, fileName: file.name };
  },
  CreateSession: (server, session) => request("POST", "/api/sessions", { server, session }),
  QR: (server, session) => request("GET", `/api/sessions/${enc(server)}/${enc(session)}/qr`),
  SessionAction: (server, session, action) =>
    request("POST", `/api/sessions/${enc(server)}/${enc(session)}/${enc(action)}`),
  EnableChatStore: (server, session) => request("POST", `/api/sessions/${enc(server)}/${enc(session)}/store`),
  SetWebhook: (server, session, on) => request("POST", `/api/sessions/${enc(server)}/${enc(session)}/webhook`, { on }),
  Servers: () => request("GET", "/api/servers"),
  AddServer: (input) => request("POST", "/api/servers", input),
  UpdateServer: (name, input) => request("PUT", `/api/servers/${enc(name)}`, input),
  DeleteServer: (name) => request("DELETE", `/api/servers/${enc(name)}`),
  McpInfo: () => request("GET", "/api/mcp"),
  ChatGPTInfo: () => request("GET", "/api/chatgpt"),
  DisconnectChatGPT: (id) => request("DELETE", `/api/chatgpt/connections/${enc(id)}`),
  Templates: () => request("GET", "/api/templates"),
  SaveTemplate: (t) => (t.id ? request("PUT", `/api/templates/${t.id}`, t) : request("POST", "/api/templates", t)),
  DeleteTemplate: (id) => request("DELETE", `/api/templates/${id}`),
  QuickReplies: () => request("GET", "/api/quick-replies"),
  SaveQuickReply: (q) => (q.id ? request("PUT", `/api/quick-replies/${q.id}`, q) : request("POST", "/api/quick-replies", q)),
  DeleteQuickReply: (id) => request("DELETE", `/api/quick-replies/${id}`),
  AIProviders: () => request("GET", "/api/ai/providers"),
  SaveAI: (i) => (i.id ? request("PUT", `/api/ai/providers/${i.id}`, i) : request("POST", "/api/ai/providers", i)),
  DeleteAI: (id) => request("DELETE", `/api/ai/providers/${id}`),
  TestAI: (id) => request("POST", `/api/ai/providers/${id}/test`),
  SetMainAI: (id) => request("POST", `/api/ai/providers/${id}/main`),
  AIModels: (i) => request("POST", "/api/ai/models", i),
  Personas: () => request("GET", "/api/personas"),
  SavePersona: (p) => (p.id ? request("PUT", `/api/personas/${p.id}`, p) : request("POST", "/api/personas", p)),
  DeletePersona: (id) => request("DELETE", `/api/personas/${id}`),
  TryPersona: (p) => request("POST", "/api/persona-preview", p),
  InsightStatus: () => request("GET", "/api/insights"),
  SetInsightConfig: (cfg) => request("PUT", "/api/insights/config", cfg),
  LeadInsight: (id) => request("GET", `/api/leads/${id}/insight`),
  AnalyzeLead: (id) => request("POST", `/api/leads/${id}/insight`),
  SaveMemory: (id, summary, facts) => request("PUT", `/api/leads/${id}/memory`, { summary, facts }),
  OptOuts: () => request("GET", "/api/opt-outs"),
  AllowContact: (phone) => request("POST", `/api/opt-outs/${enc(phone)}/allow`),
  ConfirmOptOut: (phone) => request("POST", `/api/opt-outs/${enc(phone)}/confirm`),
  ResolveHandover: (id) => request("POST", `/api/leads/${id}/handover/done`),
  AIUsage: (days) => request("GET", `/api/ai/usage?days=${days}`),
  AuditLog: (before) => request("GET", `/api/audit?before=${before}`),
  FollowUpStatus: () => request("GET", "/api/followup"),
  SetFollowUp: (cfg) => request("PUT", "/api/followup", cfg),
  ApproveFollowUp: (id, body) => request("POST", `/api/followup/drafts/${id}/approve`, { body }),
  DiscardFollowUp: (id) => request("POST", `/api/followup/drafts/${id}/discard`),
  AutoReplyStatus: () => request("GET", "/api/autoreply"),
  SetAutoReply: (change, confirm) => request("PUT", "/api/autoreply", { ...change, confirm_auto: confirm }),
  PauseAutoReply: (input) => request("POST", "/api/autoreply/pause", input),
  ApproveReply: (id, body) => request("POST", `/api/autoreply/drafts/${id}/approve`, { body }),
  DiscardReply: (id) => request("POST", `/api/autoreply/drafts/${id}/discard`),
  RetryAutoReply: (id, code, text = "") => request("POST", `/api/autoreply/${id}/retry`, { confirm_code: code, text }),
  AnswerWithAI: (target, code, text = "") => request("POST", "/api/autoreply/answer", { ...target, confirm_code: code, text }),
  AutoReplyHistory: (before) => request("GET", `/api/autoreply/history?before=${before}`),
  TestAutoReply: (input) => request("POST", "/api/autoreply/test", input),
  Handlers: (items) => request("POST", "/api/handlers", { items }),
  AssignHandler: (items, to) => request("POST", "/api/handlers/assign", { items, to }),
  ChatReplyState: (server, session, leadId) =>
    request("GET", `/api/autoreply/chat?server=${enc(server)}&session=${enc(session)}&lead_id=${leadId}`),
  ApplyDrafts: (input) => request("POST", "/api/leads/drafts", input),
  DeleteLeads: (ids) => request("POST", "/api/leads/delete", { lead_ids: ids }),
  DeleteLeadsByFilter: (filter, code) => request("POST", "/api/leads/delete-filter", { ...filter, confirm_code: code }),
  AssignLeads: (input) => request("POST", "/api/leads/assign", input),
  Candidates: (f) =>
    request(
      "GET",
      `/api/leads/candidates?server=${enc(f.server ?? "")}&session=${enc(f.session ?? "")}` +
        `&label=${enc(f.label ?? "")}&wa_check=${enc(f.wa_check ?? "")}&only_empty=${f.only_empty ? "true" : "false"}`,
    ),
  Stats: (day, days, server, session) =>
    request("GET", `/api/stats?day=${enc(day)}&days=${days}&server=${enc(server)}&session=${enc(session)}`),
  AutoSendStatus: () => request("GET", "/api/autosend"),
  SetAutoSend: (cfg) => request("PUT", "/api/autosend", cfg),
  RecapStatus: () => request("GET", "/api/recap"),
  SetRecap: (cfg) => request("PUT", "/api/recap", cfg),
  RecapGroups: () => request("GET", "/api/recap/groups"),
  RecapPreview: () => request("GET", "/api/recap/preview"),
  CheckNumbers: (input) => request("POST", "/api/numbers/check", input),
  PrepareMessage: (to, text, server, session) => request("POST", "/api/messages/prepare", { to, text, server, session }),
  ConfirmMessage: (code) => request("POST", "/api/messages/confirm", { confirm_code: code }),
  PrepareFile(to, caption, server, session, file) {
    const form = new FormData();
    form.set("to", to);
    form.set("caption", caption);
    form.set("server", server);
    form.set("session", session);
    if (file instanceof File) form.set("file", file, file.name);
    else form.set("library_id", file.id);
    return request("POST", "/api/files/prepare", form);
  },
  SavedFiles: () => request("GET", "/api/library"),
  AddSavedFile(label, file) {
    const form = new FormData();
    form.set("label", label);
    form.set("file", file, file.name);
    return request("POST", "/api/library", form);
  },
  DeleteSavedFile: (id) => request("DELETE", `/api/library/${enc(id)}`),
  CancelMessage: (code) => request("POST", "/api/messages/cancel", { confirm_code: code }),
  FileURL: fileURL,
  async SaveFile(id, name) {
    const a = document.createElement("a");
    a.href = await fileURL(id);
    a.download = name;
    a.click();
  },
  Call: (method, path, body) => request(method, path, body),
  Upload(path, fields, file) {
    const form = new FormData();
    for (const [k, v] of Object.entries(fields)) form.set(k, v);
    form.set("file", file, file.name);
    return request("POST", path, form);
  },
  async Download(path, name) {
    const { url } = await mediaURL(path);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  },
  async Open(url) {
    window.open(url, "_blank", "noopener");
  },
  InboxAccounts: () => request("GET", "/api/inbox/accounts"),
  InboxChats: (server, session) => request("GET", `/api/inbox/chats?server=${enc(server)}&session=${enc(session)}`),
  DeleteChat: (server, session, chat) =>
    request("DELETE", `/api/inbox/chats?server=${enc(server)}&session=${enc(session)}&chat=${enc(chat)}`),
  InboxGroups: (server, session) => request("GET", `/api/inbox/groups?server=${enc(server)}&session=${enc(session)}`),
  InboxMedia: (server, session, chat, id) =>
    mediaURL(`/api/inbox/media?server=${enc(server)}&session=${enc(session)}&chat=${enc(chat)}&id=${enc(id)}`),
  InboxMessages: (server, session, chat) =>
    request("GET", `/api/inbox/messages?server=${enc(server)}&session=${enc(session)}&chat=${enc(chat)}&limit=100`),
};
