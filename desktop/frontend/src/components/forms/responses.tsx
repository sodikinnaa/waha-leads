// Jawaban formulir: daftar, tabel, satu per satu, dan ringkasan.
import { Archive, ArrowLeft, Check as CheckIcon, ChevronLeft, ChevronRight, Download, RotateCw, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import { FormAnalytics } from "@/components/forms/analytics";
import { Failure, TabBar } from "@/components/forms/parts";
import { LeadPicker } from "@/components/forms/share";
import { RunList } from "@/components/forms/workflow";
import { api, errorText } from "@/lib/api";
import { attrLabel, forms, query, REVIEW, type Answer, type FormEvent, type FormResponse, type Meta, type ResponseDetail } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { cn, formatDateTime } from "@/lib/utils";

const PAGE = 50;
const EVENT: Record<string, string> = {
  link_created: "Link dibuat",
  link_revoked: "Link dimatikan",
  link_sent: "Link terkirim",
  link_opened: "Link dibuka",
  opened: "Dibuka",
  submitted: "Jawaban dikirim",
  updated: "Jawaban diubah",
  reviewed: "Ditinjau",
  linked: "Dihubungkan ke leads",
};

export function Activity({ list }: { list: FormEvent[] }) {
  return (
    <ul className="space-y-1">
      {list.map((e, i) => (
        <li key={i} className="flex gap-3 text-sm">
          <span className="tabular w-28 shrink-0 text-ink-3">{formatDateTime(e.ts)}</span>
          <span>
            {EVENT[e.kind] ?? e.kind.replace(/_/g, " ")}
            {e.detail && <span className="text-ink-3"> · {e.detail}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

export function AnswerList({ response, answers }: { response: number; answers: Answer[] }) {
  const guard = useGuard();
  const [error, setError] = useState("");
  return (
    <dl className="space-y-3">
      {answers.map((a) => {
        const file = a.type === "file" && typeof a.value === "string" ? a.value : "";
        return (
          <div key={a.field_id}>
            <dt className="text-sm text-ink-3">{a.label || "Tanpa judul"}</dt>
            <dd className="selectable break-words whitespace-pre-wrap">
              {file ? (
                <button className="text-accent underline" onClick={() => guard(api.Download(`/api/form-responses/${response}/files/${file}`, a.text || "file")).catch((e) => setError(errorText(e)))}>
                  {a.text || "Unduh file"}
                </button>
              ) : a.type === "rating" ? (
                <span title={a.text}>{"★".repeat(Number(a.value) || 0)} {a.text}</span>
              ) : (
                a.text || <span className="text-ink-3">Kosong</span>
              )}
            </dd>
          </div>
        );
      })}
      <Failure>{error}</Failure>
    </dl>
  );
}

export function ResponseView({ id, meta, onChanged, onRemoved }: { id: number; meta?: Meta; onChanged: (r: ResponseDetail) => void; onRemoved: () => void }) {
  const guard = useGuard();
  const [d, setD] = useState<ResponseDetail | null>(null);
  const [note, setNote] = useState("");
  const [tags, setTags] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const show = useCallback((r: ResponseDetail) => {
    setD(r);
    setNote(r.note);
    setTags((r.tags ?? []).join(", "));
  }, []);
  const load = useCallback(() => guard(forms.response(id)).then(show).catch((e) => setError(errorText(e))), [guard, id, show]);
  useEffect(() => {
    setD(null);
    setError("");
    void load();
  }, [load]);
  // Analisis berjalan di belakang: tunggu hasilnya selama halaman ini terbuka.
  const waiting = d?.ai_analysis?.status === "pending" || d?.ai_analysis?.status === "processing";
  useEffect(() => {
    if (!waiting) return;
    const t = setInterval(() => {
      guard(forms.response(id)).then((r) => setD((old) => old && { ...old, ai_analysis: r.ai_analysis, ai_status: r.ai_status })).catch(() => {});
    }, 4000);
    return () => clearInterval(t);
  }, [waiting, guard, id]);

  async function save(input: Record<string, unknown>) {
    setBusy(true);
    setError("");
    try {
      const r = await guard(forms.review(id, input));
      show(r);
      onChanged(r);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  if (!d) return error ? <Failure>{error}</Failure> : <p className="text-ink-3">Memuat…</p>;
  const pending = (d.proposed_changes ?? []).filter((p) => p.state === "pending");
  const ai = d.ai_analysis;
  const label = (f: string) => d.answers.find((a) => a.field_id === f)?.label ?? f;

  return (
    <article className="space-y-6">
      <header className="flex flex-wrap items-start gap-2">
        <div className="min-w-0 flex-1">
          <h2 className="text-lg font-semibold">{d.lead_name || d.respondent || `Jawaban #${d.id}`}</h2>
          <p className="text-sm text-ink-3">
            {formatDateTime(d.submitted_at)} · versi {d.version}
            {d.edits > 0 && ` · diubah ${d.edits} kali`}
            {d.lead_id ? ` · leads #${d.lead_id}` : ""}
          </p>
        </div>
        <NativeSelect aria-label="Status tinjauan" className="w-auto" disabled={busy} value={d.review_status} onChange={(e) => save({ review_status: e.target.value })}>
          {Object.entries(REVIEW).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </NativeSelect>
        <Button size="icon" variant="ghost" title={d.archived ? "Keluarkan dari arsip" : "Arsipkan"} aria-label={d.archived ? "Keluarkan dari arsip" : "Arsipkan"} onClick={() => save({ archived: !d.archived })}>
          <Archive />
        </Button>
        <Button
          size="icon"
          variant="ghost"
          title="Hapus jawaban"
          aria-label="Hapus jawaban"
          onClick={() => confirm("Hapus jawaban ini beserta filenya? Tidak bisa dikembalikan.") && guard(forms.removeResponse(d.id)).then(onRemoved).catch((e) => setError(errorText(e)))}
        >
          <Trash2 />
        </Button>
      </header>
      <Failure>{error}</Failure>
      {pending.length > 0 && (
        <section className="rounded-md bg-warn-soft px-3 py-2">
          <h3 className="font-medium">Data berbeda dari data leads</h3>
          <p className="text-sm text-ink-2">Belum disimpan. Nomor yang diterima dicatat sebagai nomor tambahan; nomor utama tidak berubah.</p>
          <ul className="mt-2 space-y-2">
            {pending.map((p) => (
              <li key={p.attr} className="flex flex-wrap items-center gap-2">
                <span className="min-w-0 flex-1 break-words">
                  {attrLabel(p.attr)}: <s className="text-ink-3">{p.old || "kosong"}</s> → <strong className="font-medium">{p.new}</strong>
                </span>
                <Button size="sm" disabled={busy} onClick={() => save({ accept: [p.attr] })}>
                  <CheckIcon />
                  Pakai
                </Button>
                <Button size="sm" variant="ghost" disabled={busy} onClick={() => save({ reject: [p.attr] })}>
                  <X />
                  Abaikan
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}
      <AnswerList response={d.id} answers={d.answers ?? []} />
      <section className="grid gap-3 border-t border-line pt-4">
        {!d.lead_id && (
          <div>
            <Label>Hubungkan ke leads</Label>
            <LeadPicker label="Cari nama atau nomor leads" onPick={(l) => save({ lead_id: l.id })} />
          </div>
        )}
        <div>
          <Label htmlFor="r-tags">Tag</Label>
          <Input id="r-tags" placeholder="pisahkan dengan koma" value={tags} onChange={(e) => setTags(e.target.value)} />
        </div>
        <div>
          <Label htmlFor="r-note">Catatan internal</Label>
          <Textarea id="r-note" rows={2} value={note} onChange={(e) => setNote(e.target.value)} />
        </div>
        <Button className="justify-self-start" disabled={busy || (note === d.note && tags === (d.tags ?? []).join(", "))} onClick={() => save({ note, tags: tags.split(",").map((t) => t.trim()).filter(Boolean) })}>
          Simpan catatan dan tag
        </Button>
      </section>
      <section className="border-t border-line pt-4">
        <div className="flex items-center gap-2">
          <h3 className="font-medium">Analisis AI</h3>
          <Button size="sm" className="ml-auto" disabled={waiting} onClick={() => guard(forms.analyze(d.id)).then((a) => setD({ ...d, ai_analysis: a })).catch((e) => setError(errorText(e)))}>
            <RotateCw />
            {waiting ? "Sedang dianalisis…" : ai ? "Analisis ulang" : "Analisis"}
          </Button>
        </div>
        {ai?.error && ai.status !== "completed" && (
          <p className="mt-2 text-danger">
            {ai.status === "failed" ? "Gagal" : "Belum berhasil, dicoba lagi sebentar lagi"}: {ai.error}
          </p>
        )}
        {ai?.result?.summary && (
          <div className="mt-2 space-y-3">
            <p>{ai.result.summary}</p>
            {!!ai.result.facts?.length && (
              <div>
                <h4 className="text-sm text-ink-3">Fakta dari jawaban</h4>
                <ul className="list-disc pl-5">
                  {ai.result.facts.map((f, i) => (
                    <li key={i}>
                      {f.text} <span className="text-sm text-ink-3">({label(f.field_id)})</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {!!ai.result.recommendations?.length && (
              <div>
                <h4 className="text-sm text-ink-3">Saran AI{ai.result.priority && `, prioritas ${ai.result.priority}`}</h4>
                <ul className="list-disc pl-5">
                  {ai.result.recommendations.map((f, i) => (
                    <li key={i}>{f}</li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}
        {!ai && <p className="mt-1 text-ink-3">Belum dianalisis.</p>}
      </section>
      {!!d.workflow_runs?.length && (
        <section className="border-t border-line pt-4">
          <h3 className="font-medium">Workflow</h3>
          <RunList runs={d.workflow_runs} meta={meta} onRetry={(r) => guard(forms.retry(r)).then(load).catch((e) => setError(errorText(e)))} />
        </section>
      )}
      {!!d.activity?.length && (
        <section className="border-t border-line pt-4">
          <h3 className="mb-2 font-medium">Riwayat</h3>
          <Activity list={d.activity} />
        </section>
      )}
    </article>
  );
}

type View = "individual" | "table" | "summary" | "analytics";

/** formId 0 = jawaban semua formulir. */
export function Responses({ formId, meta, onCount }: { formId: number; meta?: Meta; onCount?: () => void }) {
  const guard = useGuard();
  const [view, setView] = useState<View>("individual");
  const [list, setList] = useState<FormResponse[] | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [open, setOpen] = useState(0);
  const [error, setError] = useState("");
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState({ review: "", tag: "", from: "", to: "", attention: false, archived: false, sort: "" });
  const [typed, setTyped] = useState("");
  useEffect(() => {
    const t = setTimeout(() => setQ(typed.trim()), 300);
    return () => clearTimeout(t);
  }, [typed]);
  const day = (d: string, add = 0) => (d ? Math.floor(new Date(d + "T00:00:00").getTime() / 1000) + add : 0);
  const params = { form_id: formId, q, review: filter.review, tag: filter.tag.trim(), from: day(filter.from), to: day(filter.to, 86_399), attention: filter.attention, archived: filter.archived, sort: filter.sort };
  const key = JSON.stringify(params);
  const load = useCallback(() => {
    guard(forms.responses({ ...JSON.parse(key), limit: PAGE, offset }))
      .then((r) => {
        setList(r.responses);
        setTotal(r.total);
        setError("");
      })
      .catch((e) => setError(errorText(e)));
  }, [guard, key, offset]);
  useEffect(load, [load]);
  useEffect(() => setOffset(0), [key]);

  const set = (p: Partial<typeof filter>) => setFilter({ ...filter, ...p });
  const at = list?.findIndex((r) => r.id === open) ?? -1;
  // Kolom tabel: pertanyaan dari semua versi yang tampil di halaman ini.
  const cols = new Map<string, string>();
  if (view === "table") for (const r of list ?? []) for (const a of r.answers ?? []) if (!cols.has(a.field_id)) cols.set(a.field_id, a.label);
  const download = (format: string) =>
    guard(api.Download(`/api/forms/${formId}/export` + query({ ...params, form_id: "", format }), `jawaban-${formId}.${format}`)).catch((e) => setError(errorText(e)));
  const changed = () => {
    load();
    onCount?.();
  };
  const name = (r: FormResponse) => r.lead_name || r.respondent || `Jawaban #${r.id}`;

  return (
    <div className="flex h-full min-h-0 flex-col">
      {formId > 0 && (
        <TabBar
          label="Tampilan jawaban"
          value={view}
          onChange={setView}
          tabs={[
            { id: "individual", label: "Satu per satu" },
            { id: "table", label: "Tabel" },
            { id: "summary", label: "Ringkasan per pertanyaan" },
            { id: "analytics", label: "Analitik" },
          ]}
        />
      )}
      {view === "summary" || view === "analytics" ? (
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <div className="mx-auto max-w-[900px]">
            <FormAnalytics key={view} id={formId} part={view === "summary" ? "fields" : "numbers"} />
          </div>
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2">
            <Input aria-label="Cari jawaban" className="w-[190px]" placeholder="Cari isi jawaban" value={typed} onChange={(e) => setTyped(e.target.value)} />
            <NativeSelect aria-label="Status tinjauan" className="w-auto" value={filter.review} onChange={(e) => set({ review: e.target.value })}>
              <option value="">Semua status</option>
              {Object.entries(REVIEW).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </NativeSelect>
            <Input aria-label="Tag" className="w-[110px]" placeholder="Tag" value={filter.tag} onChange={(e) => set({ tag: e.target.value })} />
            <Input aria-label="Dari tanggal" type="date" className="w-auto" value={filter.from} onChange={(e) => set({ from: e.target.value })} />
            <Input aria-label="Sampai tanggal" type="date" className="w-auto" value={filter.to} onChange={(e) => set({ to: e.target.value })} />
            <NativeSelect aria-label="Urutan" className="w-auto" value={filter.sort} onChange={(e) => set({ sort: e.target.value })}>
              <option value="">Terbaru dulu</option>
              <option value="oldest">Terlama dulu</option>
            </NativeSelect>
            <label className="flex items-center gap-1.5">
              <input type="checkbox" className="accent-accent" checked={filter.attention} onChange={(e) => set({ attention: e.target.checked })} />
              Perlu perhatian
            </label>
            <label className="flex items-center gap-1.5">
              <input type="checkbox" className="accent-accent" checked={filter.archived} onChange={(e) => set({ archived: e.target.checked })} />
              Arsip
            </label>
            {formId > 0 && total > 0 && (
              <span className="ml-auto flex gap-1.5">
                <Button size="sm" onClick={() => download("csv")}>
                  <Download />
                  CSV
                </Button>
                <Button size="sm" onClick={() => download("xlsx")}>
                  <Download />
                  Excel
                </Button>
              </span>
            )}
          </div>
          <Failure>{error && <span className="block px-4 py-2">{error}</span>}</Failure>
          {view === "table" ? (
            <div className="min-h-0 flex-1 overflow-auto">
              <table className="w-full text-left">
                <thead className="sticky top-0 bg-surface text-sm text-ink-3">
                  <tr className="border-b border-line">
                    <th className="px-4 py-2 font-normal">Waktu</th>
                    <th className="px-2 py-2 font-normal">Pengisi</th>
                    {[...cols].map(([id, l]) => (
                      <th key={id} className="max-w-[220px] truncate px-2 py-2 font-normal" title={l}>
                        {l}
                      </th>
                    ))}
                    <th className="px-2 py-2 font-normal">Versi</th>
                    <th className="px-4 py-2 font-normal">Tinjauan</th>
                  </tr>
                </thead>
                <tbody>
                  {list?.map((r) => (
                    <tr
                      key={r.id}
                      className="cursor-pointer border-b border-line hover:bg-paper"
                      onClick={() => {
                        setOpen(r.id);
                        setView("individual");
                      }}
                    >
                      <td className="tabular px-4 py-1.5 whitespace-nowrap text-ink-2">{formatDateTime(r.submitted_at)}</td>
                      <td className="max-w-[180px] truncate px-2 py-1.5 font-medium">{name(r)}</td>
                      {[...cols.keys()].map((id) => {
                        const text = r.answers?.find((a) => a.field_id === id)?.text ?? "";
                        return (
                          <td key={id} className="max-w-[220px] truncate px-2 py-1.5" title={text}>
                            {text}
                          </td>
                        );
                      })}
                      <td className="tabular px-2 py-1.5 text-ink-3">{r.version}</td>
                      <td className="px-4 py-1.5">{REVIEW[r.review_status]}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <div className="flex min-h-0 flex-1">
              <ul className={cn("w-full shrink-0 overflow-y-auto border-r border-line md:w-[300px]", open && "hidden md:block")}>
                {list?.map((r) => (
                  <li key={r.id}>
                    <button className={cn("block w-full border-b border-line px-4 py-2 text-left", r.id === open ? "bg-paper" : "hover:bg-paper/60")} onClick={() => setOpen(r.id)}>
                      <span className="flex items-center gap-2">
                        {r.needs_attention && <span className="size-[7px] shrink-0 rounded-full bg-accent" title="Perlu perhatian" />}
                        <span className="truncate font-medium">{name(r)}</span>
                        <span className="ml-auto shrink-0 text-sm text-ink-3">{REVIEW[r.review_status]}</span>
                      </span>
                      <span className="block truncate text-sm text-ink-3">
                        {formatDateTime(r.submitted_at)}
                        {!formId && ` · ${r.form_title}`}
                        {r.tags?.length ? ` · ${r.tags.join(", ")}` : ""}
                      </span>
                    </button>
                  </li>
                ))}
                {list?.length === 0 && <li className="px-4 py-6 text-ink-3">{q || Object.values(filter).some(Boolean) ? "Tidak ada jawaban yang cocok." : "Belum ada jawaban."}</li>}
              </ul>
              <div className={cn("min-w-0 flex-1 overflow-y-auto p-4", !open && "hidden md:block")}>
                {open ? (
                  <div className="mx-auto max-w-[640px]">
                    <div className="mb-3 flex items-center gap-1">
                      <Button size="sm" variant="ghost" className="md:hidden" onClick={() => setOpen(0)}>
                        <ArrowLeft />
                        Daftar
                      </Button>
                      {at >= 0 && list && (
                        <span className="ml-auto flex items-center gap-1 text-sm text-ink-3">
                          <Button size="icon" variant="ghost" aria-label="Jawaban sebelumnya" disabled={at === 0} onClick={() => setOpen(list[at - 1].id)}>
                            <ChevronLeft />
                          </Button>
                          {offset + at + 1} dari {total}
                          <Button size="icon" variant="ghost" aria-label="Jawaban berikutnya" disabled={at === list.length - 1} onClick={() => setOpen(list[at + 1].id)}>
                            <ChevronRight />
                          </Button>
                        </span>
                      )}
                    </div>
                    <ResponseView
                      id={open}
                      meta={meta}
                      onChanged={changed}
                      onRemoved={() => {
                        setOpen(0);
                        changed();
                      }}
                    />
                  </div>
                ) : (
                  <p className="pt-10 text-center text-ink-3">{list?.length ? "Pilih jawaban di kiri." : ""}</p>
                )}
              </div>
            </div>
          )}
          {total > PAGE && (
            <div className="flex items-center justify-end gap-2 border-t border-line px-4 py-2 text-sm text-ink-3">
              {offset + 1}–{Math.min(offset + PAGE, total)} dari {total}
              <Button size="sm" disabled={!offset} onClick={() => setOffset(offset - PAGE)}>
                Sebelumnya
              </Button>
              <Button size="sm" disabled={offset + PAGE >= total} onClick={() => setOffset(offset + PAGE)}>
                Berikutnya
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
