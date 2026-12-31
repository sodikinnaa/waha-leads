// Logika bersyarat: pertanyaan atau bagian mana yang tampil.
import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/input";
import { CondEditor, newTest } from "@/components/forms/cond";
import { fieldName, isLayout, newID, type Definition, type Rule } from "@/lib/forms";

const ACTIONS: { id: Rule["action"]; label: string }[] = [
  { id: "show", label: "Tampilkan" },
  { id: "hide", label: "Sembunyikan" },
  { id: "skip", label: "Lewati bagian" },
  { id: "goto", label: "Lompat ke bagian" },
  { id: "end", label: "Selesaikan formulir" },
];

export function Logic({ def, readOnly, onChange }: { def: Definition; readOnly: boolean; onChange: (d: Definition) => void }) {
  const rules = def.logic ?? [];
  const section = (id?: string) => def.sections.findIndex((s) => s.id === id);
  const name = (i: number) => def.sections[i]?.title || `Bagian ${i + 1}`;
  const set = (r: Rule) => onChange({ ...def, logic: rules.map((x) => (x.id === r.id ? r : x)) });

  /** Syarat hanya boleh melihat pertanyaan sebelum sasarannya. */
  function before(r: Rule) {
    const flat = def.sections.flatMap((s, si) => s.fields.map((f) => ({ f, si })));
    if (r.action === "goto" || r.action === "end") return flat.filter((x) => x.si <= section(r.from)).map((x) => x.f);
    const si = section(r.target);
    if (si >= 0) return flat.filter((x) => x.si < si).map((x) => x.f);
    return flat.slice(0, flat.findIndex((x) => x.f.id === r.target)).map((x) => x.f);
  }
  const answerable = def.sections.flatMap((s) => s.fields).filter((f) => !isLayout(f.type));
  function pick(action: Rule["action"], r: Rule): Rule {
    const last = def.sections[def.sections.length - 1];
    if (action === "end") return { ...r, action, target: undefined, from: r.from ?? def.sections[0].id };
    if (action === "goto") return { ...r, action, from: def.sections[0].id, target: last.id };
    if (action === "skip") return { ...r, action, from: undefined, target: last.id };
    return { ...r, action, from: undefined, target: section(r.target) >= 0 && r.action !== "skip" ? r.target : answerable[answerable.length - 1]?.id };
  }

  return (
    <fieldset disabled={readOnly} className="mx-auto max-w-[820px] min-w-0">
      <p className="mb-4 text-ink-2">Tanpa aturan, semua pertanyaan tampil berurutan. Pertanyaan wajib yang tersembunyi tidak menghalangi pengiriman.</p>
      <ul className="divide-y divide-line border-y border-line">
        {rules.map((r) => (
          <li key={r.id} className="space-y-2 py-4">
            <CondEditor cond={r.when} fields={before(r)} onChange={(when) => set({ ...r, when })} />
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="w-14 text-ink-2">maka</span>
              <NativeSelect aria-label="Tindakan" className="w-auto" value={r.action} onChange={(e) => set(pick(e.target.value as Rule["action"], r))}>
                {ACTIONS.filter((a) => def.sections.length > 1 || !["skip", "goto"].includes(a.id)).map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.label}
                  </option>
                ))}
              </NativeSelect>
              {(r.action === "show" || r.action === "hide") && (
                <NativeSelect aria-label="Sasaran" className="w-auto max-w-[280px]" value={r.target} onChange={(e) => set({ ...r, target: e.target.value })}>
                  {def.sections.map((s, i) => (
                    <optgroup key={s.id} label={name(i)}>
                      {i > 0 && <option value={s.id}>Seluruh bagian ini</option>}
                      {s.fields.map((f) => (
                        <option key={f.id} value={f.id}>
                          {fieldName(f)}
                        </option>
                      ))}
                    </optgroup>
                  ))}
                </NativeSelect>
              )}
              {(r.action === "skip" || r.action === "goto") && (
                <NativeSelect aria-label="Bagian tujuan" className="w-auto" value={r.target} onChange={(e) => set({ ...r, target: e.target.value })}>
                  {def.sections.map((s, i) => (i > (r.action === "goto" ? section(r.from) : 0) ? <option key={s.id} value={s.id}>{name(i)}</option> : null))}
                </NativeSelect>
              )}
              {(r.action === "goto" || r.action === "end") && (
                <>
                  <span className="text-ink-2">setelah</span>
                  <NativeSelect aria-label="Bagian asal" className="w-auto" value={r.from} onChange={(e) => set({ ...r, from: e.target.value })}>
                    {def.sections.map((s, i) => (i < def.sections.length - 1 || r.action === "end" ? <option key={s.id} value={s.id}>{name(i)}</option> : null))}
                  </NativeSelect>
                </>
              )}
              <Button size="icon" variant="ghost" className="ml-auto" aria-label="Hapus aturan" onClick={() => onChange({ ...def, logic: rules.filter((x) => x.id !== r.id) })}>
                <Trash2 />
              </Button>
            </div>
          </li>
        ))}
        {!rules.length && <li className="py-6 text-ink-3">Belum ada aturan.</li>}
      </ul>
      <Button
        className="mt-4"
        disabled={answerable.length < 2}
        onClick={() => {
          const target = answerable[answerable.length - 1];
          const r: Rule = { id: newID("r"), action: "show", target: target.id, when: { tests: [] } };
          r.when.tests = [newTest(before(r).filter((f) => !isLayout(f.type)))];
          onChange({ ...def, logic: [...rules, r] });
        }}
      >
        <Plus />
        Tambah aturan
      </Button>
      {answerable.length < 2 && <p className="mt-2 text-sm text-ink-3">Butuh paling sedikit dua pertanyaan.</p>}
    </fieldset>
  );
}
