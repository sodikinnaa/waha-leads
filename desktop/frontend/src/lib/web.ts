// Implementasi Api untuk dashboard web yang disajikan backend di /dashboard.
// Memanggil /api/... di origin yang sama (tanpa CORS). Token login disimpan di
// sessionStorage: hilang saat tab ditutup, tetap ada saat halaman di-refresh.

import type { Api, ImportResult } from "./api";

const TOKEN_KEY = "waha-leads.token";
const USER_KEY = "waha-leads.username";
// Sama dengan konstanta di api.ts; ditulis ulang supaya tidak ada impor melingkar.
const SESSION_EXPIRED = "SESSION_EXPIRED";
const UNREACHABLE = "UNREACHABLE:";

export const hasWebSession = () => !!sessionStorage.getItem(TOKEN_KEY);

async function request<T>(method: string, path: string, body?: unknown, auth = true): Promise<T> {
  const headers: Record<string, string> = {};
  // FormData: browser sendiri yang mengisi Content-Type beserta boundary-nya.
  const form = body instanceof FormData;
  if (body !== undefined && !form) headers["Content-Type"] = "application/json";
  if (auth) {
    const tok = sessionStorage.getItem(TOKEN_KEY);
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
    if (auth) sessionStorage.removeItem(TOKEN_KEY);
    throw SESSION_EXPIRED;
  }
  if (!resp.ok) {
    try {
      const e = JSON.parse(raw) as { error?: string; unreachable?: boolean };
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
      const tok = sessionStorage.getItem(TOKEN_KEY);
      if (!tok) throw SESSION_EXPIRED;
      const resp = await fetch(`/api/files/${enc(id)}`, { headers: { Authorization: `Bearer ${tok}` } });
      if (resp.status === 401) throw SESSION_EXPIRED;
      if (!resp.ok) throw resp.status === 404 ? "File sudah tidak ada di server." : `Server membalas ${resp.status}`;
      return URL.createObjectURL(await resp.blob());
    })();
    blobs.set(id, p);
    p.catch(() => blobs.delete(id));
  }
  return p;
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
      sessionStorage.setItem(TOKEN_KEY, out.token);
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
    sessionStorage.removeItem(TOKEN_KEY);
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
  SetWebhook: (server, session, on) => request("POST", `/api/sessions/${enc(server)}/${enc(session)}/webhook`, { on }),
  Servers: () => request("GET", "/api/servers"),
  AddServer: (input) => request("POST", "/api/servers", input),
  UpdateServer: (name, input) => request("PUT", `/api/servers/${enc(name)}`, input),
  DeleteServer: (name) => request("DELETE", `/api/servers/${enc(name)}`),
  McpInfo: () => request("GET", "/api/mcp"),
  Templates: () => request("GET", "/api/templates"),
  SaveTemplate: (t) => (t.id ? request("PUT", `/api/templates/${t.id}`, t) : request("POST", "/api/templates", t)),
  DeleteTemplate: (id) => request("DELETE", `/api/templates/${id}`),
  QuickReplies: () => request("GET", "/api/quick-replies"),
  SaveQuickReply: (q) => (q.id ? request("PUT", `/api/quick-replies/${q.id}`, q) : request("POST", "/api/quick-replies", q)),
  DeleteQuickReply: (id) => request("DELETE", `/api/quick-replies/${id}`),
  ApplyDrafts: (input) => request("POST", "/api/leads/drafts", input),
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
  InboxAccounts: () => request("GET", "/api/inbox/accounts"),
  InboxChats: (server, session) => request("GET", `/api/inbox/chats?server=${enc(server)}&session=${enc(session)}`),
  InboxMessages: (server, session, chat) =>
    request("GET", `/api/inbox/messages?server=${enc(server)}&session=${enc(session)}&chat=${enc(chat)}&limit=100`),
};
