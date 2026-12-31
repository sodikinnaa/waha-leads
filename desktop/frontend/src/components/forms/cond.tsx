// Penyusun syarat: "Kalau [pertanyaan] [operator] [nilai]", dengan DAN/ATAU.
import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input, NativeSelect } from "@/components/ui/input";
import { CHOICES, fieldName, GRIDS, isLayout, OPS, type Cond, type Field, type Test } from "@/lib/forms";

const EMPTY_OPS = ["is_empty", "is_not_empty"];
const LIST_OPS = ["in_list", "not_in_list"];

function opsFor(f?: Field) {
  if (!f) return OPS;
  if (GRIDS.includes(f.type) || f.type === "file") return OPS.filter((o) => EMPTY_OPS.includes(o.id));
  if (CHOICES.includes(f.type)) return OPS.filter((o) => !["greater_than", "less_than"].includes(o.id));
  return OPS;
}

export const newTest = (fields: Field[]): Test => ({ field: fields[0]?.id ?? "", op: opsFor(fields[0])[0].id, value: "" });

export function CondEditor({ cond, fields, onChange }: { cond: Cond; fields: Field[]; onChange: (c: Cond) => void }) {
  const usable = fields.filter((f) => !isLayout(f.type));
  const set = (i: number, t: Test) => onChange({ ...cond, tests: cond.tests.map((x, j) => (i === j ? t : x)) });
  return (
    <div className="space-y-1.5">
      {cond.tests.map((t, i) => {
        const f = usable.find((x) => x.id === t.field);
        const list = LIST_OPS.includes(t.op);
        const value = Array.isArray(t.value) ? (t.value as string[]) : t.value === undefined || t.value === null ? "" : String(t.value);
        return (
          <div key={i} className="flex flex-wrap items-center gap-1.5">
            {i === 0 ? (
              <span className="w-14 text-ink-2">Kalau</span>
            ) : (
              <NativeSelect aria-label="Gabungan syarat" className="w-14 px-1 pr-0" value={cond.any ? "any" : "all"} onChange={(e) => onChange({ ...cond, any: e.target.value === "any" })}>
                <option value="all">dan</option>
                <option value="any">atau</option>
              </NativeSelect>
            )}
            <NativeSelect
              aria-label="Pertanyaan"
              className="w-auto max-w-[240px] min-w-[140px] flex-1"
              value={t.field}
              onChange={(e) => set(i, { field: e.target.value, op: opsFor(usable.find((x) => x.id === e.target.value))[0].id, value: "" })}
            >
              {!f && <option value={t.field}>Pertanyaan terhapus</option>}
              {usable.map((x) => (
                <option key={x.id} value={x.id}>
                  {fieldName(x)}
                </option>
              ))}
            </NativeSelect>
            <NativeSelect aria-label="Operator" className="w-auto" value={t.op} onChange={(e) => set(i, { ...t, op: e.target.value, value: LIST_OPS.includes(e.target.value) === list ? t.value : LIST_OPS.includes(e.target.value) ? [] : "" })}>
              {opsFor(f).map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </NativeSelect>
            {!EMPTY_OPS.includes(t.op) &&
              (f?.options?.length ? (
                list ? (
                  <span className="flex flex-wrap gap-x-3 gap-y-1">
                    {f.options.map((o) => (
                      <label key={o.id} className="flex items-center gap-1.5">
                        <input
                          type="checkbox"
                          className="accent-accent"
                          checked={value.includes(o.id)}
                          onChange={(e) => {
                            const now = (Array.isArray(value) ? value : []).filter((x) => x !== o.id);
                            set(i, { ...t, value: e.target.checked ? [...now, o.id] : now });
                          }}
                        />
                        {o.label}
                      </label>
                    ))}
                  </span>
                ) : (
                  <NativeSelect aria-label="Nilai" className="w-auto max-w-[220px] min-w-[120px]" value={String(value)} onChange={(e) => set(i, { ...t, value: e.target.value })}>
                    <option value="">Pilih</option>
                    {f.options.map((o) => (
                      <option key={o.id} value={o.id}>
                        {o.label}
                      </option>
                    ))}
                  </NativeSelect>
                )
              ) : f?.type === "consent" ? (
                <NativeSelect aria-label="Nilai" className="w-auto" value={String(value)} onChange={(e) => set(i, { ...t, value: e.target.value })}>
                  <option value="">Pilih</option>
                  <option value="true">dicentang</option>
                </NativeSelect>
              ) : (
                <Input
                  aria-label="Nilai"
                  className="w-[160px]"
                  placeholder={list ? "nilai, nilai" : "nilai"}
                  type={f?.type === "date" ? "date" : "text"}
                  value={Array.isArray(value) ? value.join(", ") : value}
                  onChange={(e) => set(i, { ...t, value: list ? e.target.value.split(",").map((x) => x.trimStart()) : e.target.value })}
                />
              ))}
            {cond.tests.length > 1 && (
              <Button size="icon" variant="ghost" aria-label="Hapus syarat" onClick={() => onChange({ ...cond, tests: cond.tests.filter((_, j) => j !== i) })}>
                <X />
              </Button>
            )}
          </div>
        );
      })}
      <Button size="sm" variant="ghost" disabled={!usable.length} onClick={() => onChange({ ...cond, tests: [...cond.tests, newTest(usable)] })}>
        <Plus />
        Tambah syarat
      </Button>
    </div>
  );
}
