import { Plus, Trash2 } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label, Textarea } from "@/components/ui/input";
import { api, renderTemplate, TEMPLATE_VARS, type Template } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { cn } from "@/lib/utils";

const SAMPLE = { name: "Rumah Belajar Nusa", category: "Bimbel", address: "Bandung", phone: "6281271193084" };
const EMPTY: Template = { id: 0, name: "", body: "" };

export function TemplatesPage() {
  const guard = useGuard();
  const [list, setList] = useState<Template[] | null>(null);
  const [edit, setEdit] = useState<Template>(EMPTY);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const body = useRef<HTMLTextAreaElement>(null);

  const load = useCallback(
    (select?: number) =>
      guard(api.Templates())
        .then((l) => {
          const items = l ?? [];
          setList(items);
          const pick = items.find((t) => t.id === select) ?? (select === undefined ? items[0] : undefined);
          setEdit(pick ? { ...pick } : EMPTY);
        })
        .catch((e) => setError(String(e))),
    [guard],
  );
  useEffect(() => {
    load();
  }, [load]);

  function insertVar(v: string) {
    const el = body.current;
    const start = el?.selectionStart ?? edit.body.length;
    const end = el?.selectionEnd ?? edit.body.length;
    setEdit({ ...edit, body: edit.body.slice(0, start) + v + edit.body.slice(end) });
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(start + v.length, start + v.length);
    });
  }

  async function save() {
    setBusy(true);
    setError("");
    setSaved("");
    try {
      const t = await guard(api.SaveTemplate(edit));
      await load(t.id);
      setSaved("Tersimpan.");
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setConfirmDelete(false);
    setBusy(true);
    try {
      await guard(api.DeleteTemplate(edit.id));
      await load();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const original = list?.find((t) => t.id === edit.id);
  const dirty = edit.id === 0 ? !!(edit.name || edit.body) : original?.name !== edit.name || original?.body !== edit.body;

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Template pesan</h1>
        <span className="text-ink-3">Dipakai untuk pesan pertama ke calon leads dan auto kirim</span>
        <Button className="ml-auto" variant="primary" onClick={() => (setEdit(EMPTY), setSaved(""), setError(""))}>
          <Plus />
          Template baru
        </Button>
      </header>
      <div className="flex min-h-0 flex-1">
        <nav className="w-[240px] shrink-0 overflow-y-auto border-r border-line p-2">
          {list?.length === 0 && <p className="px-2 py-1.5 text-ink-3">Belum ada template.</p>}
          {list?.map((t) => (
            <button
              key={t.id}
              onClick={() => (setEdit({ ...t }), setSaved(""), setError(""))}
              className={cn(
                "block w-full rounded-[5px] px-2 py-1.5 text-left",
                t.id === edit.id ? "bg-paper font-medium shadow-[0_0_0_1px_var(--color-line)]" : "hover:bg-black/[0.04]",
              )}
            >
              <div className="truncate">{t.name}</div>
              <div className="truncate text-sm text-ink-3">{t.body}</div>
            </button>
          ))}
        </nav>
        <div className="min-w-0 flex-1 overflow-y-auto p-4">
          <div className="max-w-[640px] space-y-3">
            <div>
              <Label htmlFor="tpl-name">Nama template</Label>
              <Input id="tpl-name" placeholder="Contoh: Sapaan pertama" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
            </div>
            <div>
              <Label htmlFor="tpl-body">Isi pesan</Label>
              <Textarea
                id="tpl-body"
                ref={body}
                rows={7}
                placeholder="Halo Kak {nama}, ..."
                value={edit.body}
                onChange={(e) => setEdit({ ...edit, body: e.target.value })}
              />
              <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-sm text-ink-3">
                Sisipkan:
                {TEMPLATE_VARS.map((v) => (
                  <button key={v} onClick={() => insertVar(v)} className="rounded-[4px] border border-line bg-paper px-1.5 font-mono text-ink-2 hover:text-ink">
                    {v}
                  </button>
                ))}
                <span>· diisi dari data leads; kalau kosong, dihapus.</span>
              </div>
            </div>
            {edit.body.trim() && (
              <div>
                <div className="mb-1 text-sm text-ink-3">Contoh hasil untuk “{SAMPLE.name}”</div>
                <p className="rounded-md bg-accent-soft px-2.5 py-1.5 whitespace-pre-wrap">{renderTemplate(edit.body, SAMPLE)}</p>
              </div>
            )}
            <div className="flex items-center gap-2 pt-1">
              <Button variant="primary" disabled={busy || !dirty || !edit.name.trim() || !edit.body.trim()} onClick={save}>
                {edit.id ? "Simpan perubahan" : "Simpan template"}
              </Button>
              {edit.id > 0 && (
                <Button variant="danger-outline" disabled={busy} onClick={() => setConfirmDelete(true)}>
                  <Trash2 />
                  Hapus
                </Button>
              )}
              {saved && !dirty && <span className="text-sm text-accent">{saved}</span>}
              {error && <span className="text-sm text-danger">{error}</span>}
            </div>
          </div>
        </div>
      </div>
      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent title={`Hapus template “${edit.name}”?`} description="Pesan yang sudah diisi ke leads dari template ini tidak ikut terhapus.">
          <div className="mt-4 flex justify-end gap-2">
            <DialogClose asChild>
              <Button>Batal</Button>
            </DialogClose>
            <Button variant="danger" onClick={remove}>
              Hapus
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
