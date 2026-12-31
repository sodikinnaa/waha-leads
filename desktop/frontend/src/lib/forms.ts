// Tipe dan pemanggilan API untuk formulir dinamis.
import { api, type SendPreview } from "./api";

export interface Option {
  id: string;
  label: string;
}
export interface Field {
  id: string;
  type: string;
  label: string;
  description?: string;
  placeholder?: string;
  required?: boolean;
  default?: unknown;
  options?: Option[];
  rows?: Option[];
  min?: number;
  max?: number;
  min_length?: number;
  max_length?: number;
  min_select?: number;
  max_select?: number;
  min_date?: string;
  max_date?: string;
  pattern?: string;
  file_types?: string[];
  max_file_mb?: number;
  min_label?: string;
  max_label?: string;
  message?: string;
  image_url?: string;
  map?: string;
  prefill?: boolean;
}
export interface Section {
  id: string;
  title: string;
  description?: string;
  fields: Field[];
}
export interface Test {
  field: string;
  op: string;
  value?: unknown;
}
export interface Cond {
  any?: boolean;
  tests: Test[];
}
export interface Rule {
  id: string;
  when: Cond;
  action: "show" | "hide" | "skip" | "goto" | "end";
  target?: string;
  from?: string;
}
export interface Definition {
  title: string;
  description?: string;
  sections: Section[];
  logic?: Rule[];
  success_message?: string;
  show_progress?: boolean;
  show_section_number?: boolean;
}
export type Contact = "anonymous" | "optional" | "required";
export interface FormSettings {
  category: string;
  product: string;
  campaign: string;
  accept_responses: boolean;
  start_at: number;
  end_at: number;
  max_responses: number;
  allow_multiple: boolean;
  allow_edit: boolean;
  contact: Contact;
  redirect_url: string;
  spam_protection: boolean;
  notify: boolean;
  retention_days: number;
  ai: { enabled: boolean; instructions: string };
}
export interface Action {
  type: string;
  tag?: string;
  status?: string;
  minutes?: number;
  url?: string;
}
export interface WorkflowRule {
  id: string;
  name: string;
  enabled: boolean;
  on: string;
  when?: Cond;
  actions: Action[];
}
export interface Workflow {
  enabled: boolean;
  rules: WorkflowRule[];
}
export type FormStatus = "draft" | "published" | "closed" | "archived";
export interface FormSummary {
  id: number;
  title: string;
  slug: string;
  url: string;
  status: FormStatus;
  version: number;
  has_unpublished_changes: boolean;
  category: string;
  product: string;
  campaign: string;
  contact: Contact;
  questions: number;
  responses: number;
  last_response_at: number;
  updated_at: number;
}
export interface Form {
  id: number;
  slug: string;
  url: string;
  title: string;
  status: FormStatus;
  rev: number;
  definition: Definition;
  settings: FormSettings;
  workflow: Workflow;
  version: number;
  has_unpublished_changes: boolean;
  responses: number;
}
export interface FormVersion {
  version: number;
  published_by: string;
  published_at: number;
  responses: number;
  current: boolean;
  definition: Definition;
}
export interface Template {
  id: string;
  name: string;
  description: string;
  category: string;
  definition: Definition;
}
export interface FormLink {
  id: number;
  form_id: number;
  form_title: string;
  lead_id: number;
  lead_name: string;
  status: "created" | "sent" | "opened" | "submitted" | "expired" | "revoked";
  url: string;
  created_at: number;
  expires_at: number;
  sent_at: number;
  opened_at: number;
  submitted_at: number;
}
export interface Answer {
  field_id: string;
  label: string;
  type: string;
  value: unknown;
  text: string;
}
export interface Proposal {
  attr: string;
  old: string;
  new: string;
  state: "pending" | "accepted" | "rejected";
}
export interface FormResponse {
  id: number;
  form_id: number;
  form_title: string;
  version: number;
  link_id?: number;
  lead_id?: number;
  lead_name?: string;
  respondent?: string;
  channel?: string;
  review_status: string;
  needs_attention: boolean;
  note: string;
  tags: string[];
  proposed_changes: Proposal[];
  archived: boolean;
  edits: number;
  submitted_at: number;
  updated_at: number;
  ai_status?: string;
  answers: Answer[];
}
export interface WorkflowRun {
  id: number;
  response_id: number;
  rule: string;
  event: string;
  action: Action;
  status: "pending" | "done" | "skipped" | "failed";
  detail: string;
  attempts: number;
  created_at: number;
}
export interface FormEvent {
  kind: string;
  actor: string;
  detail?: string;
  ts: number;
}
export interface Analysis {
  status: "pending" | "processing" | "completed" | "failed";
  error?: string;
  result?: {
    summary: string;
    facts: { field_id: string; text: string }[] | null;
    recommendations: string[];
    priority: string;
    suggested_tags: string[];
  };
}
export interface ResponseDetail extends FormResponse {
  ai_analysis: Analysis | null;
  workflow_runs: WorkflowRun[];
  activity: FormEvent[];
}
export interface NameCount {
  name: string;
  count: number;
}
export interface FieldStats {
  field_id: string;
  label: string;
  type: string;
  answered: number;
  kind: "options" | "numbers" | "grid" | "text";
  options?: NameCount[];
  rows?: { row: string; options: NameCount[] }[];
  numbers?: { min: number; max: number; mean: number; median: number };
  samples?: string[];
  removed?: boolean;
}
export interface Analytics {
  total_forms: number;
  published_forms: number;
  total_responses: number;
  identified_responses: number;
  unique_identified_respondents: number;
  views: number;
  preview_bot_views: number;
  links_created: number;
  links_sent: number;
  links_opened: number;
  links_submitted: number;
  conversion_rate: number | null;
  link_conversion_rate: number | null;
  trend: { day: string; responses: number; views: number }[];
  by_form?: NameCount[];
  by_product: NameCount[];
  by_campaign: NameCount[];
  by_lead_source: NameCount[];
  by_channel: NameCount[];
  workflow: NameCount[];
  workflow_success_rate: number | null;
  ai: NameCount[];
  fields?: FieldStats[];
}
export interface LeadFormsData {
  links: FormLink[];
  responses: ResponseDetail[];
  activity: FormEvent[];
  extra: { tags: string[]; fields: Record<string, string> };
}
export interface Meta {
  types: { ID: string; Group: string; Label: string }[];
  actions: { ID: string; Label: string }[];
  templates: Template[];
}

const call = <T,>(method: string, path: string, body?: unknown) => api.Call(method, path, body) as Promise<T>;
export const query = (q: Record<string, string | number | boolean | undefined>) =>
  "?" +
  Object.entries(q)
    .filter(([, v]) => v !== undefined && v !== "" && v !== false && v !== 0)
    .map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
    .join("&");

export const forms = {
  meta: () => call<Meta>("GET", "/api/forms/meta"),
  attention: () => call<{ count: number }>("GET", "/api/forms/attention"),
  list: (q: Record<string, string | number | undefined>) => call<{ forms: FormSummary[]; total: number }>("GET", "/api/forms" + query(q)),
  get: (id: number) => call<Form>("GET", `/api/forms/${id}`),
  create: (input: { template?: string; definition?: Definition }) => call<Form>("POST", "/api/forms", input),
  save: (id: number, input: { rev: number; slug?: string; definition?: Definition; settings?: FormSettings; workflow?: Workflow }) => call<Form>("PUT", `/api/forms/${id}`, input),
  remove: (id: number) => call<unknown>("DELETE", `/api/forms/${id}`),
  publish: (id: number, rev: number) => call<Form>("POST", `/api/forms/${id}/publish`, { rev }),
  act: (id: number, action: "close" | "reopen" | "archive" | "unarchive" | "duplicate") => call<Form>("POST", `/api/forms/${id}/${action}`, {}),
  preview: (id: number) => call<{ path: string }>("POST", `/api/forms/${id}/preview`, {}),
  versions: (id: number) => call<FormVersion[]>("GET", `/api/forms/${id}/versions`),
  restore: (id: number, version: number) => call<Form>("POST", `/api/forms/${id}/restore`, { version }),
  analytics: (id: number, days: number) => call<Analytics>("GET", (id ? `/api/forms/${id}/analytics` : "/api/forms/analytics") + `?days=${days}`),
  runs: (id: number, status: string) => call<WorkflowRun[]>("GET", `/api/forms/${id}/runs` + query({ status })),
  retry: (id: number) => call<unknown>("POST", `/api/form-runs/${id}/retry`, {}),
  test: (id: number, input: { event?: string; response_id?: number; answers?: Record<string, unknown> }) => call<{ actions: { rule: string; label: string; action: Action }[]; note: string }>("POST", `/api/forms/${id}/test-workflow`, input),
  hookSecret: () => call<{ secret: string }>("GET", "/api/forms/webhook-secret"),
  links: (id: number, offset = 0) => call<{ links: FormLink[]; total: number }>("GET", `/api/forms/${id}/links` + query({ offset })),
  makeLink: (id: number, lead_id: number, days: number) => call<FormLink>("POST", `/api/forms/${id}/links`, { lead_id, days }),
  revoke: (id: number) => call<FormLink>("POST", `/api/form-links/${id}/revoke`, {}),
  prepareLink: (id: number, input: { server: string; session: string; text: string }) => call<SendPreview>("POST", `/api/form-links/${id}/prepare`, input),
  confirmLink: (confirm_code: string) => call<FormLink>("POST", "/api/form-links/confirm", { confirm_code }),
  lead: (id: number) => call<LeadFormsData>("GET", `/api/leads/${id}/forms`),
  responses: (q: Record<string, string | number | boolean | undefined>) => call<{ responses: FormResponse[]; total: number }>("GET", "/api/form-responses" + query(q)),
  response: (id: number) => call<ResponseDetail>("GET", `/api/form-responses/${id}`),
  review: (id: number, input: Record<string, unknown>) => call<ResponseDetail>("PATCH", `/api/form-responses/${id}`, input),
  removeResponse: (id: number) => call<unknown>("DELETE", `/api/form-responses/${id}`),
  analyze: (id: number) => call<Analysis>("POST", `/api/form-responses/${id}/analyze`, {}),
};

export const FORM_STATUS: Record<FormStatus, { label: string; dot: string }> = {
  draft: { label: "Draft", dot: "bg-ink-3" },
  published: { label: "Terbit", dot: "bg-st-minat" },
  closed: { label: "Ditutup", dot: "bg-warn" },
  archived: { label: "Arsip", dot: "bg-line-strong" },
};
export const LINK_STATUS: Record<FormLink["status"], string> = {
  created: "Belum dikirim",
  sent: "Terkirim",
  opened: "Dibuka",
  submitted: "Sudah diisi",
  expired: "Kedaluwarsa",
  revoked: "Dimatikan",
};
export const REVIEW: Record<string, string> = { baru: "Baru", ditinjau: "Ditinjau", selesai: "Selesai" };
export const ATTRS: { id: string; label: string }[] = [
  { id: "name", label: "Nama" },
  { id: "business", label: "Nama usaha" },
  { id: "phone", label: "Nomor WhatsApp" },
  { id: "email", label: "Email" },
  { id: "address", label: "Alamat" },
  { id: "product", label: "Produk" },
  { id: "campaign", label: "Campaign" },
];
export const attrLabel = (a: string) => ATTRS.find((x) => x.id === a)?.label ?? a.replace(/^custom:/, "");
export const OPS: { id: string; label: string }[] = [
  { id: "equals", label: "sama dengan" },
  { id: "not_equals", label: "tidak sama dengan" },
  { id: "contains", label: "memuat" },
  { id: "not_contains", label: "tidak memuat" },
  { id: "greater_than", label: "lebih dari" },
  { id: "less_than", label: "kurang dari" },
  { id: "is_empty", label: "kosong" },
  { id: "is_not_empty", label: "terisi" },
  { id: "in_list", label: "salah satu dari" },
  { id: "not_in_list", label: "bukan salah satu dari" },
];
export const LAYOUT = ["heading", "description", "divider", "image", "info"];
export const CHOICES = ["multiple_choice", "checkbox", "dropdown", "multi_select", "choice_grid", "checkbox_grid"];
export const GRIDS = ["choice_grid", "checkbox_grid"];
export const isLayout = (t: string) => LAYOUT.includes(t);

/** ID baru; dibuat sekali dan tidak pernah berubah. */
export const newID = (prefix: string) => prefix + "_" + Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => (b % 36).toString(36)).join("");

export const allFields = (d: Definition) => d.sections.flatMap((s) => s.fields);
export const fieldName = (f: Field) => f.label || "Tanpa judul";

export function newField(type: string): Field {
  const f: Field = { id: newID("f"), type, label: "" };
  if (CHOICES.includes(type)) f.options = [{ id: newID("o"), label: "Pilihan 1" }];
  if (GRIDS.includes(type)) f.rows = [{ id: newID("b"), label: "Baris 1" }];
  if (type === "scale") Object.assign(f, { min: 1, max: 5 });
  if (type === "rating") f.max = 5;
  return f;
}

/** Mengganti jenis tanpa membuang yang masih berlaku. */
export function changeType(f: Field, type: string): Field {
  const n = { ...newField(type), id: f.id, label: f.label, description: f.description, required: f.required && !isLayout(type), message: f.message };
  if (CHOICES.includes(type) && f.options?.length) n.options = f.options;
  if (GRIDS.includes(type) && f.rows?.length) n.rows = f.rows;
  if (!isLayout(type)) Object.assign(n, { map: f.map, prefill: f.prefill, placeholder: f.placeholder });
  return n;
}

export const percent = (r: number | null) => (r === null ? "–" : (r * 100).toLocaleString("id-ID", { maximumFractionDigits: 1 }) + "%");
