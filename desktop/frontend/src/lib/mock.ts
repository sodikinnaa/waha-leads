// Data contoh untuk mengerjakan tampilan di browser. Semua nama dan nomor fiktif.
import type { Account, Api, Lead, LeadPatch, Message, ServerInfo, Status } from "./api";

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
  ["sudah_dichat", 99, 0, 8], ["belum_dichat", 99, 0, 0], ["minat", -4, 150, 140], ["belum_dichat", 99, 0, 0],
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
    wa_session: inH || outH ? (i % 3 === 2 ? "nomor2" : "nomor1") : "",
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
  { server: "vps1", session: "nomor1", status: "WORKING", phone: "6281200000001", push_name: "Siap Digital", error: "", webhook: "on" },
  { server: "vps1", session: "nomor2", status: "WORKING", phone: "6281200000002", push_name: "Siap Digital CS", error: "", webhook: "off" },
  { server: "vps1", session: "nomor3", status: "SCAN_QR_CODE", phone: "", push_name: "", error: "", webhook: "outdated" },
];

let servers: ServerInfo[] = [
  { name: "vps1", url: "http://waha:3000", api_key_hint: "…9f2c", has_api_key: true, created_at: now - 86400 * 3, webhook: true },
];

const wait = <T,>(v: T, ms = 150) => new Promise<T>((r) => setTimeout(() => r(structuredClone(v)), ms));
let loggedIn = false;

export const mockApi: Api = {
  GetSettings: () => wait({ baseUrl: "https://leads.siapdigital.id", username: "admin" }),
  Login: async (_b, _u, p) => {
    if (p.length < 3) throw "username atau password salah";
    loggedIn = true;
    return wait({ expiresAt: new Date(Date.now() + 8 * 3600_000).toISOString() });
  },
  Logout: async () => {
    loggedIn = false;
  },
  Accounts: () => wait(accounts, 400),
  Leads: (status, q, server, session) =>
    wait(
      leads.filter(
        (l) =>
          byAccount(l, server, session) &&
          (!status || l.status === status) &&
          (!q || l.name.toLowerCase().includes(q.toLowerCase()) || l.phone.includes(q)),
      ),
    ),
  Counts: () => {
    const c: Record<string, number> = { belum_dichat: 0, sudah_dichat: 0, membalas: 0, minat: 0, tidak_minat: 0, deal: 0 };
    leads.forEach((l) => c[l.status]++);
    return wait(c);
  },
  Lead: (id) => {
    const lead = leads.find((l) => l.id === id);
    if (!lead) return Promise.reject("tidak ditemukan");
    return wait({ lead, messages: messages[id] ?? [] });
  },
  UpdateLead: (id, p: LeadPatch) => {
    leads = leads.map((l) => {
      if (l.id !== id) return l;
      const n = { ...l };
      if (p.status) n.status = p.status;
      if (p.next_followup !== undefined) n.next_followup = p.next_followup;
      if (p.name) n.name = p.name;
      if (p.wa_session !== undefined) [n.wa_server, n.wa_session] = [p.wa_server ?? "", p.wa_session];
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
  ImportCSVFile: () => wait({ inserted: 12, duplicates: 3, invalid: ["baris 7: nomor tidak valid: \"123\""], fileName: "leads-kemiling.csv" }, 600),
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
    const lead = leads.find((l) => l.phone === to);
    const s = session || lead?.wa_session;
    if (!s) throw "sebutkan session (nomor pengirim); lihat list_accounts. Leads ini belum dipegang nomor mana pun";
    const cold = !lead?.last_inbound_at;
    return {
      confirm_code: "contoh123", server: server || lead?.wa_server || "vps1", session: s, to: to + "@c.us", text, cold,
      expires_at: new Date(Date.now() + 600_000).toISOString(),
      note: cold ? "Kontak ini belum pernah membalas. Setelah terkirim, nomor ini harus menunggu 1h0m0s sebelum chat kontak baru lagi." : "Kontak ini sudah pernah membalas, jadi tidak kena jeda.",
    };
  },
  ConfirmMessage: async () => {
    await wait(null, 500);
    return { sent: true, server: "vps1", session: "nomor1", to: "" };
  },
  McpInfo: () =>
    wait({
      endpoints: [
        { kind: "daily" as const, url: "https://leads.contoh.id/mcp", token: "contoh-token-harian-0123456789abcdef" },
        { kind: "admin" as const, url: "https://leads.contoh.id/mcp/admin", token: "contoh-token-admin-fedcba9876543210" },
      ],
    }),
};

export const mockLoggedIn = () => loggedIn;
