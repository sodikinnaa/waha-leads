// Penyusun pertanyaan: ubah di tempat, geser untuk mengurutkan.
import { ArrowDown, ArrowUp, Copy, GripVertical, Plus, Trash2, X } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import { Check } from "@/components/forms/parts";
import { ATTRS, changeType, CHOICES, fieldName, GRIDS, isLayout, newField, newID, type Contact, type Definition, type Field, type Meta, type Option, type Section } from "@/lib/forms";
import { cn } from "@/lib/utils";

const TEXTS = ["short_text", "long_text", "email", "phone", "whatsapp", "url"];
const num = (v: string) => (v === "" || isNaN(Number(v)) ? undefined : Number(v));

function TypeSelect({ meta, value, onChange }: { meta: Meta; value: string; onChange: (t: string) => void }) {
  const groups = [...new Set(meta.types.map((t) => t.Group))];
  return (
    <NativeSelect aria-label="Jenis pertanyaan" className="w-[180px]" value={value} onChange={(e) => onChange(e.target.value)}>
      {groups.map((g) => (
        <optgroup key={g} label={g}>
          {meta.types.filter((t) => t.Group === g).map((t) => (
            <option key={t.ID} value={t.ID}>
              {t.Label}
            </option>
          ))}
        </optgroup>
      ))}
    </NativeSelect>
  );
}

function Options({ list, prefix, word, onChange }: { list: Option[]; prefix: string; word: string; onChange: (l: Option[]) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const added = useRef(false);
  // Sebelum layar digambar, supaya ketikan berikutnya langsung masuk ke pilihan baru.
  useLayoutEffect(() => {
    if (!added.current) return;
    added.current = false;
    const inputs = box.current?.querySelectorAll("input");
    inputs?.[inputs.length - 1]?.select();
  }, [list]);
  const add = () => {
    added.current = true;
    onChange([...list, { id: newID(prefix), label: `${word} ${list.length + 1}` }]);
  };
  const move = (i: number, by: number) => {
    const n = [...list];
    [n[i], n[i + by]] = [n[i + by], n[i]];
    onChange(n);
  };
  return (
    <div ref={box} className="space-y-1">
      {list.map((o, i) => (
        <div key={o.id} className="flex items-center gap-1">
          <span className="tabular w-5 text-right text-sm text-ink-3">{i + 1}.</span>
          <Input
            aria-label={`${word} ${i + 1}`}
            value={o.label}
            onChange={(e) => onChange(list.map((x) => (x.id === o.id ? { ...x, label: e.target.value } : x)))}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                add();
              }
            }}
          />
          <Button size="icon" variant="ghost" aria-label="Naikkan" disabled={i === 0} onClick={() => move(i, -1)}>
            <ArrowUp />
          </Button>
          <Button size="icon" variant="ghost" aria-label="Turunkan" disabled={i === list.length - 1} onClick={() => move(i, 1)}>
            <ArrowDown />
          </Button>
          <Button size="icon" variant="ghost" aria-label={`Hapus ${word.toLowerCase()}`} disabled={list.length === 1} onClick={() => onChange(list.filter((x) => x.id !== o.id))}>
            <X />
          </Button>
        </div>
      ))}
      <Button size="sm" variant="ghost" className="ml-5" onClick={add}>
        <Plus />
        Tambah {word.toLowerCase()}
      </Button>
    </div>
  );
}

/** Rupa pertanyaan saat tidak sedang diubah. */
function Sketch({ f }: { f: Field }) {
  const box = "mt-1.5 text-ink-3";
  if (f.options && GRIDS.includes(f.type)) return <div className={box}>{f.rows?.length ?? 0} baris, {f.options.length} pilihan</div>;
  if (f.options)
    return (
      <ul className={box}>
        {f.options.slice(0, 6).map((o) => (
          <li key={o.id} className="flex items-center gap-2 py-0.5">
            <span className={cn("size-3 border border-line-strong", ["checkbox", "multi_select"].includes(f.type) ? "rounded-[3px]" : "rounded-full")} />
            {o.label}
          </li>
        ))}
        {f.options.length > 6 && <li>dan {f.options.length - 6} lagi</li>}
      </ul>
    );
  if (f.type === "rating") return <div className={cn(box, "tracking-widest")}>{"☆".repeat(f.max ?? 5)}</div>;
  if (f.type === "scale") return <div className={box}>{f.min} sampai {f.max}</div>;
  if (f.type === "divider") return <hr className="mt-2 border-line-strong" />;
  return f.description ? <div className={cn(box, "line-clamp-2")}>{f.description}</div> : null;
}

function Editor({ f, meta, contact, onChange }: { f: Field; meta: Meta; contact: Contact; onChange: (f: Field) => void }) {
  const set = (p: Partial<Field>) => onChange({ ...f, ...p });
  const layout = isLayout(f.type);
  const custom = f.map?.startsWith("custom:");
  const numbers = (a: keyof Field, b: keyof Field, la: string, lb: string) => (
    <div className="grid grid-cols-2 gap-3">
      {[[a, la] as const, [b, lb] as const].map(([k, l]) => (
        <div key={k}>
          <Label htmlFor={f.id + k}>{l}</Label>
          <Input id={f.id + k} inputMode="numeric" value={(f[k] as number | undefined) ?? ""} onChange={(e) => set({ [k]: num(e.target.value) })} />
        </div>
      ))}
    </div>
  );
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2">
        {f.type !== "divider" && (
          <Input
            aria-label={layout ? "Teks" : "Pertanyaan"}
            autoFocus
            className="h-9 min-w-[200px] flex-1 text-lg"
            placeholder={layout ? "Teks" : "Tulis pertanyaannya"}
            value={f.label}
            onChange={(e) => set({ label: e.target.value })}
          />
        )}
        <TypeSelect meta={meta} value={f.type} onChange={(t) => onChange(changeType(f, t))} />
      </div>
      {f.type !== "divider" && f.type !== "hidden" && (
        <Textarea aria-label="Keterangan" className="min-h-8" rows={layout ? 3 : 1} placeholder="Keterangan (opsional)" value={f.description ?? ""} onChange={(e) => set({ description: e.target.value })} />
      )}
      {f.type === "image" && <Input aria-label="Alamat gambar" placeholder="https://… alamat gambar" value={f.image_url ?? ""} onChange={(e) => set({ image_url: e.target.value })} />}
      {GRIDS.includes(f.type) && (
        <div>
          <div className="mb-1 text-sm font-medium text-ink-2">Baris</div>
          <Options list={f.rows ?? []} prefix="b" word="Baris" onChange={(rows) => set({ rows })} />
        </div>
      )}
      {CHOICES.includes(f.type) && (
        <div>
          {GRIDS.includes(f.type) && <div className="mb-1 text-sm font-medium text-ink-2">Pilihan</div>}
          <Options list={f.options ?? []} prefix="o" word="Pilihan" onChange={(options) => set({ options })} />
        </div>
      )}
      {f.type === "scale" && (
        <>
          {numbers("min", "max", "Dari", "Sampai")}
          <div className="grid grid-cols-2 gap-3">
            <Input aria-label="Keterangan nilai terendah" placeholder="Keterangan nilai terendah" value={f.min_label ?? ""} onChange={(e) => set({ min_label: e.target.value })} />
            <Input aria-label="Keterangan nilai tertinggi" placeholder="Keterangan nilai tertinggi" value={f.max_label ?? ""} onChange={(e) => set({ max_label: e.target.value })} />
          </div>
        </>
      )}
      {!layout && (
        <details className="text-ink-2">
          <summary className="cursor-pointer text-sm">Aturan dan hubungan ke leads</summary>
          <div className="mt-3 space-y-3">
            {f.type === "hidden" && <p className="text-sm">Diisi dari alamat formulir, mis. ?{f.id}=nilai. Pengisi tidak melihatnya.</p>}
            {(TEXTS.includes(f.type) || f.type === "number") && (
              <div>
                <Label htmlFor={f.id + "ph"}>Contoh isian</Label>
                <Input id={f.id + "ph"} value={f.placeholder ?? ""} onChange={(e) => set({ placeholder: e.target.value })} />
              </div>
            )}
            {["short_text", "long_text", "number", "email", "url", "hidden", "dropdown", "multiple_choice"].includes(f.type) && (
              <div>
                <Label htmlFor={f.id + "df"}>Nilai awal</Label>
                {f.options ? (
                  <NativeSelect id={f.id + "df"} value={(f.default as string) ?? ""} onChange={(e) => set({ default: e.target.value || undefined })}>
                    <option value="">Tidak ada</option>
                    {f.options.map((o) => (
                      <option key={o.id} value={o.id}>
                        {o.label}
                      </option>
                    ))}
                  </NativeSelect>
                ) : (
                  <Input id={f.id + "df"} value={f.default === undefined || f.default === null ? "" : String(f.default)} onChange={(e) => set({ default: e.target.value === "" ? undefined : f.type === "number" ? (num(e.target.value) ?? undefined) : e.target.value })} />
                )}
              </div>
            )}
            {["short_text", "long_text"].includes(f.type) && numbers("min_length", "max_length", "Minimal huruf", "Maksimal huruf")}
            {f.type === "number" && numbers("min", "max", "Nilai terkecil", "Nilai terbesar")}
            {f.type === "rating" && (
              <div>
                <Label htmlFor={f.id + "mx"}>Jumlah bintang</Label>
                <Input id={f.id + "mx"} className="w-24" inputMode="numeric" value={f.max ?? ""} onChange={(e) => set({ max: num(e.target.value) })} />
              </div>
            )}
            {["checkbox", "multi_select"].includes(f.type) && numbers("min_select", "max_select", "Minimal dipilih", "Maksimal dipilih")}
            {["date", "datetime"].includes(f.type) && (
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <Label htmlFor={f.id + "d1"}>Paling awal</Label>
                  <Input id={f.id + "d1"} type="date" value={f.min_date ?? ""} onChange={(e) => set({ min_date: e.target.value })} />
                </div>
                <div>
                  <Label htmlFor={f.id + "d2"}>Paling akhir</Label>
                  <Input id={f.id + "d2"} type="date" value={f.max_date ?? ""} onChange={(e) => set({ max_date: e.target.value })} />
                </div>
              </div>
            )}
            {f.type === "file" && (
              <div className="flex flex-wrap items-center gap-4">
                {["jpg", "png", "pdf"].map((t) => {
                  const on = f.file_types?.length ? f.file_types : ["jpg", "png", "pdf"];
                  return (
                    <Check key={t} checked={on.includes(t)} onChange={(v) => set({ file_types: v ? [...on, t] : on.filter((x) => x !== t) })}>
                      {t.toUpperCase()}
                    </Check>
                  );
                })}
                <label className="flex items-center gap-2">
                  Maksimal
                  <Input className="w-16" inputMode="numeric" value={f.max_file_mb ?? ""} placeholder="5" onChange={(e) => set({ max_file_mb: num(e.target.value) })} />
                  MB
                </label>
              </div>
            )}
            {["short_text", "long_text"].includes(f.type) && (
              <div>
                <Label htmlFor={f.id + "re"}>Pola khusus (regex)</Label>
                <Input id={f.id + "re"} className="font-mono" placeholder="mis. ^[A-Z]{2}[0-9]{4}$" value={f.pattern ?? ""} onChange={(e) => set({ pattern: e.target.value })} />
              </div>
            )}
            {f.type !== "hidden" && (
              <div>
                <Label htmlFor={f.id + "msg"}>Pesan kesalahan sendiri</Label>
                <Input id={f.id + "msg"} placeholder="Kosong = pesan bawaan" value={f.message ?? ""} onChange={(e) => set({ message: e.target.value })} />
              </div>
            )}
            {contact !== "anonymous" && !["file", "consent", ...GRIDS].includes(f.type) && (
              <div className="space-y-2">
                <Label htmlFor={f.id + "map"}>Simpan ke data leads</Label>
                <div className="flex flex-wrap gap-2">
                  <NativeSelect id={f.id + "map"} className="w-[200px]" value={custom ? "custom" : (f.map ?? "")} onChange={(e) => set({ map: e.target.value === "custom" ? "custom:data_" + f.id.slice(-4).toLowerCase() : e.target.value || undefined, prefill: e.target.value ? f.prefill : undefined })}>
                    <option value="">Tidak</option>
                    {ATTRS.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.label}
                      </option>
                    ))}
                    <option value="custom">Data lain…</option>
                  </NativeSelect>
                  {custom && (
                    <Input aria-label="Nama data" className="w-[180px]" placeholder="nama_data" value={f.map!.slice(7)} onChange={(e) => set({ map: "custom:" + e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, "_").slice(0, 40) })} />
                  )}
                </div>
                {f.map && (
                  <Check checked={!!f.prefill} onChange={(prefill) => set({ prefill })} hint="Nomor, email, dan alamat hanya tampil tersamar.">
                    Isi otomatis di link personal
                  </Check>
                )}
              </div>
            )}
          </div>
        </details>
      )}
    </div>
  );
}

export function Questions({ def, meta, contact, readOnly, onChange }: { def: Definition; meta: Meta; contact: Contact; readOnly: boolean; onChange: (d: Definition) => void }) {
  const [active, setActive] = useState("");
  const [drag, setDrag] = useState<{ id: string; section: boolean } | null>(null);
  const [over, setOver] = useState("");
  const [note, setNote] = useState("");
  const list = useRef<HTMLDivElement>(null);
  const scrollTo = useRef("");

  useEffect(() => {
    if (!scrollTo.current) return;
    document.getElementById("q-" + scrollTo.current)?.scrollIntoView({ block: "nearest" });
    scrollTo.current = "";
  });

  const sections = (s: Section[]) => onChange({ ...def, sections: s });
  const setField = (f: Field) => sections(def.sections.map((s) => ({ ...s, fields: s.fields.map((x) => (x.id === f.id ? f : x)) })));
  const setSection = (id: string, p: Partial<Section>) => sections(def.sections.map((s) => (s.id === id ? { ...s, ...p } : s)));

  /** Taruh pertanyaan di posisi index pada bagian ke-si. */
  function place(f: Field, si: number, index: number) {
    const from = def.sections.map((s) => ({ ...s, fields: s.fields.filter((x) => x.id !== f.id) }));
    from[si].fields.splice(index, 0, f);
    sections(from);
  }
  function step(si: number, i: number, by: number) {
    const f = def.sections[si].fields[i];
    const to = i + by;
    if (to >= 0 && to < def.sections[si].fields.length) return place(f, si, to);
    const next = def.sections[si + by];
    if (next) place(f, si + by, by > 0 ? 0 : next.fields.length);
  }
  function add(si: number, after: number) {
    const f = newField("short_text");
    scrollTo.current = f.id;
    place(f, si, after + 1);
    setActive(f.id);
  }
  function dropLogic(ids: string[]) {
    const logic = def.logic ?? [];
    const keep = logic.filter((r) => !ids.includes(r.target ?? "") && !ids.includes(r.from ?? "") && !r.when.tests.some((t) => ids.includes(t.field)));
    setNote(keep.length < logic.length ? `${logic.length - keep.length} aturan logika yang memakainya ikut dihapus.` : "");
    return keep;
  }
  const removeField = (id: string) => onChange({ ...def, logic: dropLogic([id]), sections: def.sections.map((s) => ({ ...s, fields: s.fields.filter((f) => f.id !== id) })) });
  function removeSection(s: Section) {
    if (s.fields.length && !confirm(`Hapus bagian “${s.title || "tanpa judul"}” beserta ${s.fields.length} pertanyaannya?`)) return;
    onChange({ ...def, logic: dropLogic([s.id, ...s.fields.map((f) => f.id)]), sections: def.sections.filter((x) => x.id !== s.id) });
  }
  function drop(si: number, index: number) {
    if (!drag) return;
    if (drag.section) {
      const s = def.sections.find((x) => x.id === drag.id)!;
      const rest = def.sections.filter((x) => x.id !== drag.id);
      const from = def.sections.findIndex((x) => x.id === drag.id);
      rest.splice(from < si ? si : si, 0, s);
      sections(rest);
    } else {
      const src = def.sections.findIndex((s) => s.fields.some((f) => f.id === drag.id));
      const at = def.sections[src].fields.findIndex((f) => f.id === drag.id);
      place(def.sections[src].fields[at], si, src === si && at < index ? index - 1 : index);
    }
    setDrag(null);
    setOver("");
  }
  const target = (key: string, si: number, index: number) => ({
    onDragOver: (e: React.DragEvent) => {
      if (!drag) return;
      e.preventDefault();
      setOver(key);
    },
    onDrop: (e: React.DragEvent) => {
      e.preventDefault();
      drop(si, index);
    },
  });

  return (
    <fieldset disabled={readOnly} className="mx-auto max-w-[720px] min-w-0 space-y-6 pb-24">
      <div className="space-y-2">
        <Input aria-label="Judul formulir" className="h-10 text-xl font-semibold" placeholder="Judul formulir" value={def.title} onChange={(e) => onChange({ ...def, title: e.target.value })} />
        <Textarea aria-label="Deskripsi formulir" rows={2} placeholder="Deskripsi yang dibaca pengisi (opsional)" value={def.description ?? ""} onChange={(e) => onChange({ ...def, description: e.target.value })} />
      </div>
      {note && (
        <p role="status" className="rounded-md bg-warn-soft px-3 py-2 text-warn">
          {note}
        </p>
      )}
      <div ref={list} className="space-y-8">
        {def.sections.map((s, si) => (
          <section key={s.id} aria-label={s.title || `Bagian ${si + 1}`}>
            {(def.sections.length > 1 || s.title) && (
              <div className={cn("mb-2 flex items-start gap-2 border-t-2 pt-2", over === s.id ? "border-accent" : "border-line-strong")} {...(drag?.section ? target(s.id, si, 0) : {})}>
                <span
                  draggable={!readOnly}
                  onDragStart={() => setDrag({ id: s.id, section: true })}
                  onDragEnd={() => (setDrag(null), setOver(""))}
                  className="mt-2 cursor-grab text-ink-3"
                  title="Geser bagian"
                >
                  <GripVertical className="size-4" />
                </span>
                <div className="min-w-0 flex-1 space-y-1.5">
                  <Input aria-label="Judul bagian" className="font-medium" placeholder={`Bagian ${si + 1}`} value={s.title} onChange={(e) => setSection(s.id, { title: e.target.value })} />
                  <Input aria-label="Keterangan bagian" placeholder="Keterangan bagian (opsional)" value={s.description ?? ""} onChange={(e) => setSection(s.id, { description: e.target.value })} />
                </div>
                {def.sections.length > 1 && (
                  <Button size="icon" variant="ghost" aria-label="Hapus bagian" onClick={() => removeSection(s)}>
                    <Trash2 />
                  </Button>
                )}
              </div>
            )}
            <ol className="rounded-md border border-line bg-surface">
              {s.fields.map((f, i) => {
                const open = active === f.id && !readOnly;
                return (
                  <li
                    key={f.id}
                    id={"q-" + f.id}
                    data-question
                    {...(drag && !drag.section ? target(f.id, si, i) : {})}
                    className={cn("flex gap-2 border-t py-3 pr-3 pl-1.5 first:border-t-0", over === f.id && drag ? "border-t-2 border-accent first:border-t-2" : "border-line", drag?.id === f.id && "opacity-40", open && "bg-paper/60")}
                  >
                    <span
                      draggable={!readOnly}
                      onDragStart={(e) => {
                        e.dataTransfer.effectAllowed = "move";
                        e.dataTransfer.setData("text/plain", f.id);
                        setDrag({ id: f.id, section: false });
                      }}
                      onDragEnd={() => (setDrag(null), setOver(""))}
                      className="mt-1 h-fit cursor-grab text-ink-3"
                      title="Geser untuk mengurutkan"
                    >
                      <GripVertical className="size-4" />
                    </span>
                    <div className="min-w-0 flex-1">
                      {open ? (
                        <>
                          <Editor f={f} meta={meta} contact={contact} onChange={setField} />
                          <div className="mt-3 flex flex-wrap items-center gap-1">
                            {!isLayout(f.type) && f.type !== "hidden" && (
                              <span className="mr-auto">
                                <Check checked={!!f.required} onChange={(required) => setField({ ...f, required })}>
                                  Wajib diisi
                                </Check>
                              </span>
                            )}
                            <Button size="icon" variant="ghost" aria-label="Pindah ke atas" disabled={si === 0 && i === 0} onClick={() => step(si, i, -1)}>
                              <ArrowUp />
                            </Button>
                            <Button size="icon" variant="ghost" aria-label="Pindah ke bawah" disabled={si === def.sections.length - 1 && i === s.fields.length - 1} onClick={() => step(si, i, 1)}>
                              <ArrowDown />
                            </Button>
                            <Button
                              size="icon"
                              variant="ghost"
                              aria-label="Salin pertanyaan"
                              onClick={() => {
                                const c = { ...f, id: newID("f"), map: undefined, prefill: undefined };
                                place(c, si, i + 1);
                                setActive(c.id);
                              }}
                            >
                              <Copy />
                            </Button>
                            <Button size="icon" variant="ghost" aria-label="Hapus pertanyaan" onClick={() => removeField(f.id)}>
                              <Trash2 />
                            </Button>
                          </div>
                        </>
                      ) : (
                        <button type="button" className="block w-full text-left" onClick={() => setActive(f.id)}>
                          <span className="flex items-baseline gap-2">
                            <span className={cn("min-w-0 break-words", f.type === "heading" ? "text-lg font-semibold" : "font-medium", !f.label && "text-ink-3")}>
                              {fieldName(f)}
                              {f.required && <span className="text-danger"> *</span>}
                            </span>
                            <span className="ml-auto shrink-0 text-sm text-ink-3">{meta.types.find((t) => t.ID === f.type)?.Label}</span>
                          </span>
                          <Sketch f={f} />
                        </button>
                      )}
                    </div>
                  </li>
                );
              })}
              <li {...(drag && !drag.section ? target(s.id + "-end", si, s.fields.length) : {})} className={cn("border-t border-line p-2 first:border-t-0", over === s.id + "-end" && drag && "border-t-2 border-accent")}>
                <Button variant="ghost" onClick={() => add(si, Math.max(s.fields.findIndex((f) => f.id === active), -1) >= 0 ? s.fields.findIndex((f) => f.id === active) : s.fields.length - 1)}>
                  <Plus />
                  Tambah pertanyaan
                </Button>
              </li>
            </ol>
          </section>
        ))}
      </div>
      <Button
        onClick={() => {
          const s = { id: newID("s"), title: `Bagian ${def.sections.length + 1}`, fields: [] };
          sections([...def.sections, s]);
        }}
      >
        <Plus />
        Tambah bagian
      </Button>
    </fieldset>
  );
}
