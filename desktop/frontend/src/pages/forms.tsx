import { Archive, ArrowLeft, Copy, Monitor, Plus, RotateCw, Smartphone, SquareArrowOutUpRight, Trash2 } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, NativeSelect } from "@/components/ui/input";
import { FormAnalytics } from "@/components/forms/analytics";
import { Logic } from "@/components/forms/logic";
import { Failure, FormStatusLabel, TabBar } from "@/components/forms/parts";
import { Questions } from "@/components/forms/questions";
import { Responses } from "@/components/forms/responses";
import { FormSettingsTab } from "@/components/forms/settings";
import { ShareTab } from "@/components/forms/share";
import { WorkflowTab } from "@/components/forms/workflow";
import { api, errorText, isMock, isWeb } from "@/lib/api";
import { useBrand } from "@/lib/brand";
import { FORM_STATUS, forms, type Definition, type Form, type FormSettings, type FormSummary, type Meta, type Workflow } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { cn, relativeTime } from "@/lib/utils";

export type FormsView = "list" | "templates" | "responses" | "analytics";

function useMeta() {
  const guard = useGuard();
  const [meta, setMeta] = useState<Meta | null>(null);
  useEffect(() => {
    guard(forms.meta()).then(setMeta).catch(() => {});
  }, [guard]);
  return meta;
}

export function FormsPage({ view, onView, onAttention }: { view: FormsView; onView: (v: FormsView) => void; onAttention: () => void }) {
  const meta = useMeta();
  const [open, setOpen] = useState(0);
  if (open) return <Editor key={open} id={open} meta={meta} onClose={() => setOpen(0)} onOpen={setOpen} onAttention={onAttention} />;
  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 px-4 pt-4 pb-2">
        <h1 className="text-xl font-semibold">Formulir</h1>
        <Button className="ml-auto" variant="primary" onClick={() => onView("templates")}>
          <Plus />
          Formulir baru
        </Button>
      </header>
      <TabBar
        label="Bagian formulir"
        value={view}
        onChange={onView}
        tabs={[
          { id: "list", label: "Semua formulir" },
          { id: "templates", label: "Template" },
          { id: "responses", label: "Jawaban" },
          { id: "analytics", label: "Analitik" },
        ]}
      />
      <div className="min-h-0 flex-1 overflow-y-auto">
        {view === "list" && <FormList onOpen={setOpen} onNew={() => onView("templates")} />}
        {view === "templates" && <Templates meta={meta} onOpen={setOpen} />}
        {view === "responses" && <Responses formId={0} meta={meta ?? undefined} onCount={onAttention} />}
        {view === "analytics" && (
          <div className="mx-auto max-w-[900px] p-4">
            <FormAnalytics id={0} />
          </div>
        )}
      </div>
    </div>
  );
}

function FormList({ onOpen, onNew }: { onOpen: (id: number) => void; onNew: () => void }) {
  const guard = useGuard();
  const [list, setList] = useState<FormSummary[] | null>(null);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState("");
  const [q, setQ] = useState("");
  const [remove, setRemove] = useState<FormSummary | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(
    (offset = 0) => {
      guard(forms.list({ status, q: q.trim(), offset }))
        .then((r) => {
          setList((old) => (offset && old ? [...old, ...r.forms] : r.forms));
          setTotal(r.total);
        })
        .catch((e) => setError(errorText(e)));
    },
    [guard, status, q],
  );
  useEffect(() => {
    const t = setTimeout(load, q ? 250 : 0);
    return () => clearTimeout(t);
  }, [load, q]);
  const act = (p: Promise<unknown>) => guard(p).then(() => load()).catch((e) => setError(errorText(e)));

  return (
    <div>
      <div className="flex flex-wrap items-center gap-2 px-4 py-3">
        <Input aria-label="Cari formulir" className="w-[220px]" placeholder="Cari judul, produk, campaign" value={q} onChange={(e) => setQ(e.target.value)} />
        <NativeSelect aria-label="Status formulir" className="w-auto" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">Semua kecuali arsip</option>
          {Object.entries(FORM_STATUS).map(([k, v]) => (
            <option key={k} value={k}>
              {v.label}
            </option>
          ))}
        </NativeSelect>
        <Failure>{error}</Failure>
      </div>
      {list?.length === 0 ? (
        <div className="px-4 py-12 text-center">
          <p className="text-ink-2">{q || status ? "Tidak ada formulir yang cocok." : "Belum ada formulir."}</p>
          {!q && !status && (
            <Button className="mt-3" variant="primary" onClick={onNew}>
              <Plus />
              Buat formulir pertama
            </Button>
          )}
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <thead className="text-sm text-ink-3">
              <tr className="border-y border-line">
                <th className="px-4 py-2 font-normal">Judul</th>
                <th className="px-2 py-2 font-normal">Status</th>
                <th className="hidden px-2 py-2 font-normal md:table-cell">Produk</th>
                <th className="px-2 py-2 text-right font-normal">Jawaban</th>
                <th className="hidden px-2 py-2 font-normal lg:table-cell">Diubah</th>
                <th className="px-4 py-2" />
              </tr>
            </thead>
            <tbody>
              {list?.map((f) => (
                <tr key={f.id} className="border-b border-line hover:bg-paper/60">
                  <td className="max-w-[340px] px-4 py-2">
                    <button className="block max-w-full truncate text-left font-medium hover:text-accent" onClick={() => onOpen(f.id)}>
                      {f.title}
                    </button>
                    <span className="block truncate text-sm text-ink-3">
                      {f.questions} pertanyaan{f.campaign && ` · ${f.campaign}`}
                    </span>
                  </td>
                  <td className="px-2 py-2">
                    <FormStatusLabel status={f.status} />
                    {f.has_unpublished_changes && f.version > 0 && <span className="block text-sm text-warn">ada perubahan</span>}
                  </td>
                  <td className="hidden max-w-[160px] truncate px-2 py-2 text-ink-2 md:table-cell">{f.product}</td>
                  <td className="tabular px-2 py-2 text-right">{f.responses}</td>
                  <td className="hidden px-2 py-2 whitespace-nowrap text-ink-3 lg:table-cell">{relativeTime(f.updated_at)}</td>
                  <td className="px-4 py-2 text-right whitespace-nowrap">
                    <Button size="icon" variant="ghost" aria-label={`Salin ${f.title}`} title="Salin" onClick={() => act(forms.act(f.id, "duplicate"))}>
                      <Copy />
                    </Button>
                    <Button size="icon" variant="ghost" aria-label={f.status === "archived" ? `Keluarkan ${f.title} dari arsip` : `Arsipkan ${f.title}`} title={f.status === "archived" ? "Keluarkan dari arsip" : "Arsipkan"} onClick={() => act(forms.act(f.id, f.status === "archived" ? "unarchive" : "archive"))}>
                      <Archive />
                    </Button>
                    <Button size="icon" variant="ghost" aria-label={`Hapus ${f.title}`} title="Hapus" onClick={() => setRemove(f)}>
                      <Trash2 />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {list && total > list.length && (
        <div className="p-4">
          <Button onClick={() => load(list.length)}>Muat lebih banyak</Button>
        </div>
      )}
      <Dialog open={!!remove} onOpenChange={(o) => !o && setRemove(null)}>
        <DialogContent
          title={`Hapus “${remove?.title}”?`}
          description={remove?.responses ? `Formulir dan ${remove.responses} jawabannya tidak bisa dibuka lagi. Kalau hanya ingin berhenti menerima jawaban, arsipkan saja.` : "Link formulirnya tidak bisa dibuka lagi."}
        >
          <div className="flex justify-end gap-2">
            <DialogClose asChild>
              <Button>Batal</Button>
            </DialogClose>
            <Button
              variant="danger"
              onClick={() => {
                void act(forms.remove(remove!.id));
                setRemove(null);
              }}
            >
              Hapus formulir
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Templates({ meta, onOpen }: { meta: Meta | null; onOpen: (id: number) => void }) {
  const guard = useGuard();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  return (
    <div className="mx-auto max-w-[820px] p-4">
      <p className="mb-3 text-ink-2">Titik awal saja: semua pertanyaannya bisa diubah.</p>
      <Failure>{error}</Failure>
      <ul className="divide-y divide-line border-y border-line">
        {meta?.templates.map((t) => (
          <li key={t.id} className="flex flex-wrap items-center gap-3 py-3">
            <div className="min-w-0 flex-1">
              <div className="font-medium">{t.name}</div>
              <div className="text-ink-2">{t.description}</div>
            </div>
            <span className="tabular text-sm text-ink-3">{t.definition.sections.reduce((n, s) => n + s.fields.length, 0)} isian</span>
            <Button
              disabled={!!busy}
              onClick={async () => {
                setBusy(t.id);
                setError("");
                try {
                  onOpen((await guard(forms.create({ template: t.id }))).id);
                } catch (e) {
                  setError(errorText(e));
                  setBusy("");
                }
              }}
            >
              {busy === t.id ? "Membuat…" : "Pakai"}
            </Button>
          </li>
        ))}
      </ul>
    </div>
  );
}

type Tab = "questions" | "responses" | "settings" | "logic" | "workflow" | "share" | "preview";
interface Draft {
  slug?: string;
  definition?: Definition;
  settings?: FormSettings;
  workflow?: Workflow;
}

function Editor({ id, meta, onClose, onOpen, onAttention }: { id: number; meta: Meta | null; onClose: () => void; onOpen: (id: number) => void; onAttention: () => void }) {
  const guard = useGuard();
  const [form, setForm] = useState<Form | null>(null);
  const [tab, setTab] = useState<Tab>("questions");
  const [error, setError] = useState("");
  const [state, setState] = useState<"saved" | "dirty" | "saving" | "failed">("saved");
  const [busy, setBusy] = useState(false);
  // Perubahan yang belum terkirim. Disimpan di ref supaya simpan otomatis selalu
  // mengirim isi terbaru dan tidak menimpa ketikan selama menunggu balasan.
  const pending = useRef<Draft>({});
  const rev = useRef(0);
  const saving = useRef<Promise<boolean> | null>(null);
  const timer = useRef(0);

  const take = useCallback((f: Form) => {
    rev.current = f.rev;
    pending.current = {};
    setForm(f);
    setState("saved");
  }, []);
  useEffect(() => {
    guard(forms.get(id)).then(take).catch((e) => setError(errorText(e)));
  }, [guard, id, take]);

  const flush = useCallback(async (): Promise<boolean> => {
    clearTimeout(timer.current);
    if (saving.current) await saving.current;
    const draft = pending.current;
    if (!Object.keys(draft).length) return true;
    pending.current = {};
    setState("saving");
    const job = guard(forms.save(id, { rev: rev.current, ...draft }))
      .then((f) => {
        rev.current = f.rev;
        // Isi yang sedang diketik tetap dari layar; status dan alamat dari server.
        setForm((old) => old && { ...f, slug: pending.current.slug ?? f.slug, definition: old.definition, settings: old.settings, workflow: old.workflow });
        setError("");
        setState(Object.keys(pending.current).length ? "dirty" : "saved");
        return true;
      })
      .catch((e) => {
        pending.current = { ...draft, ...pending.current };
        setError(errorText(e));
        setState("failed");
        return false;
      });
    saving.current = job;
    const ok = await job;
    saving.current = null;
    return ok;
  }, [guard, id]);

  const change = (d: Draft) => {
    pending.current = { ...pending.current, ...d };
    setForm((f) => f && { ...f, ...d });
    setState("dirty");
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => void flush(), 900);
  };
  // Keluar dari editor: kirim sisanya. Menutup tab: peringatkan.
  useEffect(() => {
    const warn = (e: BeforeUnloadEvent) => {
      if (Object.keys(pending.current).length) e.preventDefault();
    };
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("beforeunload", warn);
      void flush();
    };
  }, [flush]);

  async function run(job: () => Promise<Form>) {
    setBusy(true);
    try {
      if (!(await flush())) return;
      take(await guard(job()));
      setError("");
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!form || !meta)
    return (
      <div className="p-4">
        <Button variant="ghost" onClick={onClose}>
          <ArrowLeft />
          Semua formulir
        </Button>
        <Failure>{error}</Failure>
      </div>
    );
  const readOnly = form.status === "archived";
  const changed = form.has_unpublished_changes || !form.version;
  const base = form.url.replace(/\/f\/[^/]*$/, "");
  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 pt-3 pb-1">
        <Button size="icon" variant="ghost" aria-label="Kembali ke semua formulir" onClick={() => void flush().then((ok) => (ok || confirm("Perubahan terakhir belum tersimpan. Tetap keluar?")) && onClose())}>
          <ArrowLeft />
        </Button>
        <h1 className="min-w-0 truncate text-lg font-semibold">{form.definition.title || "Tanpa judul"}</h1>
        <FormStatusLabel status={form.status} />
        <span role="status" className={cn("text-sm", state === "failed" ? "text-danger" : "text-ink-3")}>
          {{ saved: "Tersimpan", dirty: "Belum tersimpan", saving: "Menyimpan…", failed: "Gagal menyimpan" }[state]}
        </span>
        <span className="ml-auto flex gap-2">
          <Button
            size="icon"
            variant="ghost"
            title="Salin formulir"
            aria-label="Salin formulir"
            disabled={busy}
            onClick={async () => {
              if (await flush()) guard(forms.act(id, "duplicate")).then((f) => onOpen(f.id)).catch((e) => setError(errorText(e)));
            }}
          >
            <Copy />
          </Button>
          {form.status === "published" && (
            <Button disabled={busy} onClick={() => run(() => forms.act(id, "close"))}>
              Tutup formulir
            </Button>
          )}
          {form.status === "closed" && (
            <Button disabled={busy} onClick={() => run(() => forms.act(id, "reopen"))}>
              Buka lagi
            </Button>
          )}
          {readOnly ? (
            <Button disabled={busy} onClick={() => run(() => forms.act(id, "unarchive"))}>
              Keluarkan dari arsip
            </Button>
          ) : (
            <Button variant="primary" disabled={busy || !changed} onClick={() => run(() => forms.publish(id, rev.current))}>
              {form.version ? (changed ? "Terbitkan perubahan" : "Sudah terbit") : "Terbitkan"}
            </Button>
          )}
        </span>
      </header>
      {error && (
        <div role="alert" className="mx-4 my-1 flex items-center gap-2 rounded-md bg-danger-soft px-3 py-2 text-danger">
          <span className="min-w-0 flex-1">{error}</span>
          {state === "failed" && (
            <Button size="sm" onClick={() => void flush()}>
              Coba simpan lagi
            </Button>
          )}
        </div>
      )}
      <TabBar
        label="Bagian editor"
        value={tab}
        onChange={(t) => {
          void flush();
          setTab(t);
        }}
        tabs={[
          { id: "questions", label: "Pertanyaan" },
          { id: "responses", label: "Jawaban", count: form.responses },
          { id: "settings", label: "Pengaturan" },
          { id: "logic", label: "Logika", count: form.definition.logic?.length },
          { id: "workflow", label: "Workflow", count: form.workflow.enabled ? form.workflow.rules.length : 0 },
          { id: "share", label: "Bagikan" },
          { id: "preview", label: "Pratinjau" },
        ]}
      />
      {tab === "responses" ? (
        <div className="min-h-0 flex-1">
          <Responses formId={id} meta={meta} onCount={onAttention} />
        </div>
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          {tab === "questions" && <Questions def={form.definition} meta={meta} contact={form.settings.contact} readOnly={readOnly} onChange={(definition) => change({ definition })} />}
          {tab === "logic" && <Logic def={form.definition} readOnly={readOnly} onChange={(definition) => change({ definition })} />}
          {tab === "settings" && (
            <FormSettingsTab settings={form.settings} def={form.definition} slug={form.slug} base={base} readOnly={readOnly} onSettings={(settings) => change({ settings })} onDef={(definition) => change({ definition })} onSlug={(slug) => change({ slug })} />
          )}
          {tab === "workflow" && <WorkflowTab id={id} workflow={form.workflow} def={form.definition} settings={form.settings} meta={meta} readOnly={readOnly} flush={flush} onChange={(workflow) => change({ workflow })} />}
          {tab === "share" && <ShareTab form={form} onRestored={take} />}
          {tab === "preview" && <Preview id={id} flush={flush} />}
        </div>
      )}
    </div>
  );
}

/** Halaman publik yang sebenarnya, memakai draft terbaru. Tidak menyimpan jawaban. */
function Preview({ id, flush }: { id: number; flush: () => Promise<boolean> }) {
  const guard = useGuard();
  const { asset } = useBrand();
  const [path, setPath] = useState("");
  const [phone, setPhone] = useState(false);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    setError("");
    try {
      if (!(await flush())) return;
      setPath((await guard(forms.preview(id))).path);
    } catch (e) {
      setError(errorText(e));
    }
  }, [flush, guard, id]);
  useEffect(() => {
    void load();
  }, [load]);
  const url = path && (path.startsWith("/") ? (isWeb ? location.origin + path : asset(path)) : path);
  return (
    <div className="flex h-full flex-col">
      <div className="mb-3 flex items-center gap-2">
        <Button size="sm" aria-pressed={!phone} className={cn(!phone && "bg-paper")} onClick={() => setPhone(false)}>
          <Monitor />
          Komputer
        </Button>
        <Button size="sm" aria-pressed={phone} className={cn(phone && "bg-paper")} onClick={() => setPhone(true)}>
          <Smartphone />
          HP
        </Button>
        <span className="text-sm text-ink-3">Isian di sini tidak disimpan.</span>
        <Button size="sm" className="ml-auto" onClick={load}>
          <RotateCw />
          Muat ulang
        </Button>
        <Button size="sm" disabled={!url} onClick={() => api.Open(url)}>
          <SquareArrowOutUpRight />
          Tab baru
        </Button>
      </div>
      <Failure>{error}</Failure>
      {url && !isWeb && !isMock && <p className="text-ink-2">Di aplikasi desktop, pratinjau dibuka di browser lewat tombol Tab baru.</p>}
      {url && isWeb && (
        <div className="min-h-[480px] flex-1 overflow-hidden rounded-md border border-line bg-paper">
          <iframe key={url} title="Pratinjau formulir" src={url} className={cn("mx-auto block h-full border-line bg-white", phone ? "w-[375px] border-x" : "w-full")} />
        </div>
      )}
    </div>
  );
}
