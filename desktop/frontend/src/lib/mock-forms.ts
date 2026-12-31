// Formulir dan branding tiruan untuk mode contoh. Cukup untuk mengerjakan
// tampilan: tersimpan di memori, tanpa pemeriksaan server.
import type { Analytics, Answer, Definition, Form, FormLink, FormResponse, FormVersion, Meta } from "./forms";

const now = Math.floor(Date.now() / 1000);
const TYPES = "Dasar:short_text=Teks singkat,long_text=Teks panjang,number=Angka,email=Email,phone=Nomor telepon,whatsapp=Nomor WhatsApp,url=Alamat web;Pilihan:multiple_choice=Pilihan ganda,checkbox=Kotak centang,dropdown=Dropdown,multi_select=Pilih beberapa,choice_grid=Kisi pilihan ganda,checkbox_grid=Kisi kotak centang;Waktu:date=Tanggal,time=Jam,datetime=Tanggal dan jam;Lanjutan:file=Unggah file,scale=Skala,rating=Bintang,consent=Persetujuan,hidden=Tersembunyi;Tata letak:heading=Judul,description=Deskripsi,divider=Garis pemisah,image=Gambar,info=Teks informasi";
const ACTIONS = "link_lead=Hubungkan ke leads yang sudah ada,create_lead=Buat leads kalau belum ada,update_lead=Isi data leads dari jawaban,add_tag=Tambah tag,remove_tag=Hapus tag,set_lead_status=Ubah status leads,assign_cs=Serahkan percakapan ke CS,notify=Tandai perlu perhatian,request_handover=Minta ditangani orang,pause_auto_reply=Jeda auto balas untuk leads ini,ai_analysis=Analisis dengan AI,webhook=Panggil webhook";
const pairs = (s: string) => s.split(",").map((x) => x.split("=") as [string, string]);

const feedback: Definition = {
  title: "Masukan pelanggan",
  description: "Bantu kami jadi lebih baik.",
  sections: [
    {
      id: "s_utama",
      title: "",
      fields: [
        { id: "f_nama", type: "short_text", label: "Nama", map: "name", prefill: true },
        { id: "f_wa", type: "whatsapp", label: "Nomor WhatsApp", map: "phone", prefill: true },
        { id: "f_puas", type: "rating", label: "Seberapa puas Anda?", max: 5, required: true },
        { id: "f_dari", type: "multiple_choice", label: "Tahu kami dari mana?", options: [{ id: "o_teman", label: "Teman" }, { id: "o_ig", label: "Instagram" }, { id: "o_google", label: "Google" }] },
        { id: "f_saran", type: "long_text", label: "Saran untuk kami" },
      ],
    },
  ],
};
const blank: Definition = { title: "Formulir tanpa judul", sections: [{ id: "s_utama", title: "", fields: [{ id: "f_satu", type: "short_text", label: "Pertanyaan" }] }] };
const meta: Meta = {
  types: TYPES.split(";").flatMap((g) => {
    const [Group, list] = g.split(":");
    return pairs(list).map(([ID, Label]) => ({ ID, Group, Label }));
  }),
  actions: pairs(ACTIONS).map(([ID, Label]) => ({ ID, Label })),
  templates: [
    { id: "blank", name: "Kosong", description: "Mulai dari nol.", category: "", definition: blank },
    { id: "customer_feedback", name: "Masukan pelanggan", description: "Kepuasan dan saran.", category: "Masukan", definition: feedback },
  ],
};
const make = (id: number, definition: Definition, over: Partial<Form> = {}): Form => ({
  id,
  slug: "formulir-" + id,
  url: `https://leads.contoh.id/f/formulir-${id}`,
  title: definition.title,
  status: "draft",
  rev: 1,
  definition: structuredClone(definition),
  settings: { category: "", product: "", campaign: "", accept_responses: true, start_at: 0, end_at: 0, max_responses: 0, allow_multiple: true, allow_edit: false, contact: "optional", redirect_url: "", spam_protection: true, notify: true, retention_days: 0, ai: { enabled: false, instructions: "" } },
  workflow: { enabled: false, rules: [] },
  version: 0,
  has_unpublished_changes: true,
  responses: 0,
  ...over,
});
let list: Form[] = [make(1, feedback, { status: "published", version: 1, has_unpublished_changes: false, slug: "masukan", url: "https://leads.contoh.id/f/masukan", responses: 3 })];
const versions = new Map<number, FormVersion[]>([[1, [{ version: 1, published_by: "dashboard", published_at: now - 86400 * 3, responses: 3, current: true, definition: feedback }]]]);
const answer = (id: string, value: unknown, text = String(value)): Answer => {
  const f = feedback.sections[0].fields.find((x) => x.id === id)!;
  return { field_id: id, label: f.label, type: f.type, value, text };
};
let responses: FormResponse[] = [
  ["Rina", 5, "o_teman", "Teman", "Pelayanannya cepat."],
  ["Budi", 4, "o_ig", "Instagram", "Tambah jam buka."],
  ["Sari", 5, "o_ig", "Instagram", ""],
].map(([name, n, o, ot, s], i) => ({
  id: i + 1,
  form_id: 1,
  form_title: feedback.title,
  version: 1,
  lead_name: "",
  respondent: name as string,
  review_status: "baru",
  needs_attention: i === 2,
  note: "",
  tags: [],
  proposed_changes: [],
  archived: false,
  edits: 0,
  submitted_at: now - (3 - i) * 20000,
  updated_at: now,
  answers: [answer("f_nama", name), answer("f_puas", n), answer("f_dari", o, ot as string), answer("f_saran", s)],
}));
const links: FormLink[] = [];
let brand: Record<string, string> = { brand_name: "Contoh Usaha" };
const view = (b: Record<string, string>) => ({
  brand_name: b.brand_name || "WAHA Leads",
  app_name: b.app_name || "Admin leads",
  tagline: b.tagline ?? "",
  logo_url: "",
  favicon_url: "",
  primary: b.primary_color || "#0f5c4c",
  primary_hover: b.primary_color || "#0b4a3d",
  primary_soft: b.primary_color ? b.primary_color + "20" : "#e4efeb",
  secondary: b.secondary_color || "#0f5c4c",
  footer_text: b.footer_text ?? "",
  copyright_text: b.copyright_text ?? "",
});
const summary = (f: Form) => ({ ...f, ...f.settings, questions: f.definition.sections.reduce((n, s) => n + s.fields.length, 0), last_response_at: 0, updated_at: now });
function analytics(id: number): Analytics {
  const rs = responses.filter((r) => !id || r.form_id === id);
  const count = (f: string, names: string[]) => names.map((name) => ({ name, count: rs.filter((r) => r.answers.find((a) => a.field_id === f)?.text === name).length }));
  return {
    total_forms: list.length,
    published_forms: list.filter((f) => f.status === "published").length,
    total_responses: rs.length,
    identified_responses: 0,
    unique_identified_respondents: 0,
    views: 9,
    preview_bot_views: 1,
    links_created: links.length,
    links_sent: 0,
    links_opened: 0,
    links_submitted: 0,
    conversion_rate: rs.length / 9,
    link_conversion_rate: null,
    trend: Array.from({ length: 14 }, (_, i) => ({ day: new Date((now - (13 - i) * 86400) * 1000).toISOString().slice(0, 10), responses: i === 13 ? rs.length : i % 3, views: i === 13 ? 9 : (i % 3) + 2 })),
    by_product: [],
    by_campaign: [],
    by_lead_source: [],
    by_channel: [{ name: "link publik", count: rs.length }],
    workflow: [],
    workflow_success_rate: null,
    ai: [],
    fields: id
      ? [
          { field_id: "f_puas", label: "Seberapa puas Anda?", type: "rating", answered: rs.length, kind: "numbers", numbers: { min: 4, max: 5, mean: 4.67, median: 5 }, options: count("f_puas", ["1", "2", "3", "4", "5"]) },
          { field_id: "f_dari", label: "Tahu kami dari mana?", type: "multiple_choice", answered: rs.length, kind: "options", options: count("f_dari", ["Teman", "Instagram", "Google"]) },
        ]
      : undefined,
  };
}

/** Melempar teks kesalahan seperti server; pemanggil menangkapnya sebagai promise. */
function route(method: string, path: string, body: any): unknown {
  const [p, q = ""] = path.split("?");
  const query = new URLSearchParams(q);
  const m = p.match(/^\/api\/forms\/(\d+)(?:\/([a-z-]+))?$/);
  if (p === "/brand.json") return view(brand);
  if (p.startsWith("/api/branding")) {
    const next = { ...brand, ...(body?.changes ?? {}) };
    if (method === "PUT") brand = next;
    return { settings: next, view: view(next), assets: [], public_base: "https://leads.contoh.id", changes: [] };
  }
  if (p === "/api/forms/meta") return meta;
  if (p === "/api/forms/attention") return { count: responses.filter((r) => r.needs_attention).length };
  if (p === "/api/forms/analytics") return analytics(0);
  if (p === "/api/forms/webhook-secret") return { secret: "contoh-rahasia" };
  if (p === "/api/forms" && method === "POST") {
    const f = make(Math.max(0, ...list.map((x) => x.id)) + 1, meta.templates.find((t) => t.id === body.template)?.definition ?? blank);
    list = [f, ...list];
    return f;
  }
  if (p === "/api/forms") {
    const s = query.get("status");
    const found = list.filter((f) => (s ? f.status === s : f.status !== "archived") && f.title.toLowerCase().includes((query.get("q") ?? "").toLowerCase()));
    return { forms: found.map(summary), total: found.length };
  }
  if (m) {
    const id = Number(m[1]);
    const f = list.find((x) => x.id === id);
    if (!f) throw "formulir tidak ditemukan";
    const put = (over: Partial<Form>) => {
      const n = { ...f, ...over, rev: f.rev + 1 };
      list = list.map((x) => (x.id === id ? n : x));
      return n;
    };
    const vs = versions.get(id) ?? [];
    switch (`${method} ${m[2] ?? ""}`.trim()) {
      case "GET":
        return f;
      case "PUT":
        return put({ slug: body.slug ?? f.slug, definition: body.definition ?? f.definition, settings: body.settings ?? f.settings, workflow: body.workflow ?? f.workflow, title: body.definition?.title ?? f.title, has_unpublished_changes: f.has_unpublished_changes || !!body.definition });
      case "DELETE":
        list = list.filter((x) => x.id !== id);
        return undefined;
      case "POST publish":
        versions.set(id, [{ version: f.version + 1, published_by: "dashboard", published_at: now, responses: 0, current: true, definition: f.definition }, ...vs.map((v) => ({ ...v, current: false }))]);
        return put({ status: "published", version: f.version + 1, has_unpublished_changes: false });
      case "POST close":
        return put({ status: "closed" });
      case "POST reopen":
        return put({ status: "published" });
      case "POST archive":
        return put({ status: "archived" });
      case "POST unarchive":
        return put({ status: f.version ? "closed" : "draft" });
      case "POST duplicate": {
        const c = make(Math.max(...list.map((x) => x.id)) + 1, { ...f.definition, title: f.title + " (salinan)" }, { settings: f.settings, workflow: f.workflow });
        list = [c, ...list];
        return c;
      }
      case "POST restore":
        return put({ definition: vs.find((v) => v.version === body.version)!.definition, has_unpublished_changes: true });
      case "POST preview":
        throw "Mode contoh: pratinjau butuh server.";
      case "POST test-workflow":
        return { actions: f.workflow.enabled ? f.workflow.rules.filter((r) => r.enabled).flatMap((r) => r.actions.map((a) => ({ rule: r.name, action: a, label: meta.actions.find((x) => x.ID === a.type)?.Label ?? a.type }))) : [], note: "Simulasi." };
      case "GET versions":
        return vs;
      case "GET analytics":
        return analytics(id);
      case "GET runs":
        return [];
      case "GET links":
        return { links: links.filter((l) => l.form_id === id), total: links.length };
      case "POST links": {
        const l: FormLink = { id: links.length + 1, form_id: id, form_title: f.title, lead_id: body.lead_id, lead_name: `Leads #${body.lead_id}`, status: "created", url: f.url + "/contoh-token", created_at: now, expires_at: now + body.days * 86400, sent_at: 0, opened_at: 0, submitted_at: 0 };
        links.unshift(l);
        return l;
      }
    }
  }
  const lead = p.match(/^\/api\/leads\/(\d+)\/forms$/);
  if (lead) return { links: links.filter((l) => l.lead_id === Number(lead[1])), responses: [], activity: [], extra: { tags: [], fields: {} } };
  const revoke = p.match(/^\/api\/form-links\/(\d+)\/revoke$/);
  if (revoke) return Object.assign(links.find((l) => l.id === Number(revoke[1]))!, { status: "revoked" });
  if (p === "/api/form-responses") {
    const s = (query.get("q") ?? "").toLowerCase();
    const found = responses
      .filter((r) => (!query.get("form_id") || r.form_id === Number(query.get("form_id"))) && (!query.get("review") || r.review_status === query.get("review")) && r.archived === !!query.get("archived") && (!query.get("attention") || r.needs_attention) && r.answers.some((a) => a.text.toLowerCase().includes(s)))
      .sort((a, b) => (query.get("sort") ? a.submitted_at - b.submitted_at : b.submitted_at - a.submitted_at));
    return { responses: found, total: found.length };
  }
  const one = p.match(/^\/api\/form-responses\/(\d+)$/);
  if (one) {
    const id = Number(one[1]);
    if (method === "DELETE") {
      responses = responses.filter((r) => r.id !== id);
      return undefined;
    }
    if (method === "PATCH") responses = responses.map((r) => (r.id === id ? { ...r, ...body, needs_attention: body.review_status ? false : r.needs_attention } : r));
    return { ...responses.find((r) => r.id === id)!, ai_analysis: null, workflow_runs: [], activity: [] };
  }
  throw "Mode contoh: fitur ini butuh server.";
}

export const mockForms = async (method: string, path: string, body?: unknown) => structuredClone(route(method, path, structuredClone(body)));
