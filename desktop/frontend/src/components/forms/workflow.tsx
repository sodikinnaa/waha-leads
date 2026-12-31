// Workflow: apa yang terjadi setelah jawaban masuk, dan catatan jalannya.
import { Play, Plus, RotateCw, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, NativeSelect } from "@/components/ui/input";
import { CondEditor, newTest } from "@/components/forms/cond";
import { Check, Failure } from "@/components/forms/parts";
import { errorText, STATUSES } from "@/lib/api";
import { allFields, forms, isLayout, newID, type Action, type Definition, type FormSettings, type Meta, type Workflow, type WorkflowRule, type WorkflowRun } from "@/lib/forms";
import { useGuard } from "@/lib/session";
import { cn, relativeTime } from "@/lib/utils";

const EVENTS = [
  { id: "submitted", label: "Jawaban dikirim" },
  { id: "updated", label: "Jawaban diubah" },
  { id: "answer_matched", label: "Jawaban tertentu cocok" },
  { id: "reviewed", label: "Jawaban ditinjau" },
];
const RUN: Record<WorkflowRun["status"], string> = { pending: "Menunggu", done: "Berhasil", skipped: "Dilewati", failed: "Gagal" };
const NO_LEAD = ["notify", "ai_analysis", "webhook"];

function ActionRow({ a, meta, onChange, onRemove }: { a: Action; meta: Meta; onChange: (a: Action) => void; onRemove?: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <NativeSelect
        aria-label="Tindakan"
        className="w-auto"
        value={a.type}
        onChange={(e) => onChange({ type: e.target.value, ...(e.target.value === "set_lead_status" ? { status: "minat" } : {}), ...(e.target.value === "pause_auto_reply" ? { minutes: 60 } : {}) })}
      >
        {meta.actions.map((x) => (
          <option key={x.ID} value={x.ID}>
            {x.Label}
          </option>
        ))}
      </NativeSelect>
      {(a.type === "add_tag" || a.type === "remove_tag") && <Input aria-label="Tag" className="w-[160px]" placeholder="nama tag" value={a.tag ?? ""} onChange={(e) => onChange({ ...a, tag: e.target.value })} />}
      {a.type === "set_lead_status" && (
        <NativeSelect aria-label="Status leads" className="w-auto" value={a.status} onChange={(e) => onChange({ ...a, status: e.target.value })}>
          {STATUSES.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </NativeSelect>
      )}
      {a.type === "pause_auto_reply" && (
        <NativeSelect aria-label="Lama jeda" className="w-auto" value={a.minutes ?? 0} onChange={(e) => onChange({ ...a, minutes: Number(e.target.value) })}>
          {[...new Set([60, 240, 1440, 0, a.minutes ?? 0])].map((m) => (
            <option key={m} value={m}>
              {m ? (m % 60 ? `${m} menit` : `${m / 60} jam`) : "Sampai dilanjutkan"}
            </option>
          ))}
        </NativeSelect>
      )}
      {a.type === "webhook" && <Input aria-label="Alamat webhook" className="min-w-[220px] flex-1" placeholder="https://…" value={a.url ?? ""} onChange={(e) => onChange({ ...a, url: e.target.value })} />}
      {onRemove && (
        <Button size="icon" variant="ghost" aria-label="Hapus tindakan" onClick={onRemove}>
          <X />
        </Button>
      )}
    </div>
  );
}

export function WorkflowTab({
  id,
  workflow: w,
  def,
  settings,
  meta,
  readOnly,
  flush,
  onChange,
}: {
  id: number;
  workflow: Workflow;
  def: Definition;
  settings: FormSettings;
  meta: Meta;
  readOnly: boolean;
  /** Simpan perubahan yang belum terkirim sebelum menguji. */
  flush: () => Promise<boolean>;
  onChange: (w: Workflow) => void;
}) {
  const guard = useGuard();
  const [error, setError] = useState("");
  const [result, setResult] = useState<{ lines: string[]; note: string } | null>(null);
  const [secret, setSecret] = useState("");
  const set = (r: WorkflowRule) => onChange({ ...w, rules: w.rules.map((x) => (x.id === r.id ? r : x)) });
  const fields = allFields(def);
  const anonymous = settings.contact === "anonymous";
  const usable = anonymous ? { ...meta, actions: meta.actions.filter((a) => NO_LEAD.includes(a.ID)) } : meta;
  const hooks = w.rules.some((r) => r.actions.some((a) => a.type === "webhook"));

  async function test() {
    setError("");
    setResult(null);
    try {
      if (!(await flush())) return;
      const last = (await guard(forms.responses({ form_id: id, limit: 1 }))).responses[0];
      const r = await guard(forms.test(id, { event: "submitted", response_id: last?.id }));
      setResult({ lines: (r.actions ?? []).map((a) => `${a.rule}: ${a.label}`), note: (last ? `Memakai jawaban terakhir (#${last.id}). ` : "Belum ada jawaban, jadi diuji dengan jawaban kosong. ") + r.note });
    } catch (e) {
      setError(errorText(e));
    }
  }

  return (
    <div className="mx-auto max-w-[820px]">
      <fieldset disabled={readOnly} className="min-w-0">
        <div className="flex flex-wrap items-center gap-3">
          <Check checked={w.enabled} onChange={(enabled) => onChange({ ...w, enabled })}>
            Jalankan workflow
          </Check>
          <Button size="sm" className="ml-auto" disabled={!w.rules.length} onClick={test}>
            <Play />
            Uji tanpa menjalankan
          </Button>
        </div>
        <p className="mt-2 text-ink-2">Jawaban selalu disimpan, meski workflow mati atau gagal. Workflow tidak bisa mengirim WhatsApp.</p>
        {anonymous && <p className="mt-2 rounded-md bg-warn-soft px-3 py-2 text-warn">Formulir anonim: tindakan yang menyentuh data leads tidak tersedia.</p>}
        <Failure>{error}</Failure>
        {result && (
          <div role="status" className="mt-3 rounded-md border border-line bg-paper p-3">
            <div className="font-medium">{result.lines.length ? "Yang akan dijalankan" : "Tidak ada tindakan yang dijalankan"}</div>
            <ul className="mt-1 list-disc pl-5 text-ink-2">
              {result.lines.map((l, i) => (
                <li key={i}>{l}</li>
              ))}
            </ul>
            {result.note && <p className="mt-1 text-sm text-ink-3">{result.note}</p>}
          </div>
        )}
        <ul className="mt-4 divide-y divide-line border-y border-line">
          {w.rules.map((r) => (
            <li key={r.id} className={cn("space-y-3 py-4", !r.enabled && "opacity-70")}>
              <div className="flex flex-wrap items-center gap-2">
                <Input aria-label="Nama aturan" className="min-w-[160px] flex-1 font-medium" value={r.name} onChange={(e) => set({ ...r, name: e.target.value })} />
                <NativeSelect
                  aria-label="Pemicu"
                  className="w-auto"
                  value={r.on}
                  onChange={(e) => set({ ...r, on: e.target.value, when: e.target.value === "answer_matched" && !r.when ? { tests: [newTest(fields.filter((f) => !isLayout(f.type)))] } : r.when })}
                >
                  {EVENTS.map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.label}
                    </option>
                  ))}
                </NativeSelect>
                <Check checked={r.enabled} onChange={(enabled) => set({ ...r, enabled })}>
                  Aktif
                </Check>
                <Button size="icon" variant="ghost" aria-label="Hapus aturan" onClick={() => onChange({ ...w, rules: w.rules.filter((x) => x.id !== r.id) })}>
                  <Trash2 />
                </Button>
              </div>
              {r.when ? (
                <div>
                  <CondEditor cond={r.when} fields={fields} onChange={(when) => set({ ...r, when })} />
                  {r.on !== "answer_matched" && (
                    <Button size="sm" variant="ghost" onClick={() => set({ ...r, when: undefined })}>
                      Jalankan tanpa syarat
                    </Button>
                  )}
                </div>
              ) : (
                <Button size="sm" variant="ghost" disabled={!fields.length} onClick={() => set({ ...r, when: { tests: [newTest(fields.filter((f) => !isLayout(f.type)))] } })}>
                  <Plus />
                  Tambah syarat
                </Button>
              )}
              <div className="space-y-1.5 border-l-2 border-line pl-3">
                {r.actions.map((a, i) => (
                  <ActionRow key={i} a={a} meta={usable} onChange={(n) => set({ ...r, actions: r.actions.map((x, j) => (j === i ? n : x)) })} onRemove={r.actions.length > 1 ? () => set({ ...r, actions: r.actions.filter((_, j) => j !== i) }) : undefined} />
                ))}
                <Button size="sm" variant="ghost" onClick={() => set({ ...r, actions: [...r.actions, { type: "notify" }] })}>
                  <Plus />
                  Tambah tindakan
                </Button>
              </div>
            </li>
          ))}
          {!w.rules.length && <li className="py-6 text-ink-3">Belum ada aturan. Jawaban hanya disimpan.</li>}
        </ul>
        <Button className="mt-4" onClick={() => onChange({ ...w, rules: [...w.rules, { id: newID("w"), name: `Aturan ${w.rules.length + 1}`, enabled: true, on: "submitted", actions: [{ type: "notify" }] }] })}>
          <Plus />
          Tambah aturan
        </Button>
      </fieldset>
      {hooks && (
        <p className="mt-4 text-sm text-ink-2">
          Webhook ditandatangani di header X-Form-Signature.{" "}
          {secret ? (
            <span className="selectable font-mono break-all">{secret}</span>
          ) : (
            <button className="text-accent underline" onClick={() => guard(forms.hookSecret()).then((r) => setSecret(r.secret)).catch((e) => setError(errorText(e)))}>
              Tampilkan rahasianya
            </button>
          )}
        </p>
      )}
      <Runs id={id} meta={meta} />
    </div>
  );
}

export function RunList({ runs, meta, onRetry }: { runs: WorkflowRun[]; meta?: Meta; onRetry: (id: number) => void }) {
  return (
    <ul className="divide-y divide-line">
      {runs.map((r) => (
        <li key={r.id} className="flex flex-wrap items-baseline gap-x-3 py-2">
          <span className={cn("w-16 text-sm", r.status === "failed" ? "text-danger" : r.status === "done" ? "text-st-minat" : "text-ink-3")}>{RUN[r.status]}</span>
          <span className="min-w-0 flex-1">
            {meta?.actions.find((a) => a.ID === r.action.type)?.Label ?? r.action.type}
            <span className="text-ink-3"> · {r.rule}</span>
            {r.detail && <span className="block text-sm text-ink-3">{r.detail}</span>}
          </span>
          <span className="text-sm text-ink-3">
            Jawaban #{r.response_id} · {relativeTime(r.created_at)}
          </span>
          {r.status === "failed" && (
            <Button size="sm" onClick={() => onRetry(r.id)}>
              <RotateCw />
              Ulangi
            </Button>
          )}
        </li>
      ))}
    </ul>
  );
}

function Runs({ id, meta }: { id: number; meta: Meta }) {
  const guard = useGuard();
  const [runs, setRuns] = useState<WorkflowRun[] | null>(null);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const load = useCallback(() => {
    guard(forms.runs(id, status))
      .then((r) => setRuns(r ?? []))
      .catch((e) => setError(errorText(e)));
  }, [guard, id, status]);
  useEffect(load, [load]);
  return (
    <section className="mt-10 pb-16">
      <div className="flex items-center gap-3 border-b border-line pb-2">
        <h2 className="font-medium">Catatan jalannya</h2>
        <NativeSelect aria-label="Saring hasil" className="ml-auto w-auto" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">Semua hasil</option>
          {Object.entries(RUN).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </NativeSelect>
        <Button size="sm" onClick={load}>
          <RotateCw />
          Muat ulang
        </Button>
      </div>
      <Failure>{error}</Failure>
      {runs && <RunList runs={runs} meta={meta} onRetry={(r) => guard(forms.retry(r)).then(load).catch((e) => setError(errorText(e)))} />}
      {runs?.length === 0 && <p className="py-4 text-ink-3">Belum ada yang dijalankan.</p>}
    </section>
  );
}
