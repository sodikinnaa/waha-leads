import { Plus, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label, NativeSelect, Textarea } from "@/components/ui/input";
import { api, type Lead, type Persona } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { cn, formatPhone } from "@/lib/utils";

const EMPTY: Persona = { id: 0, name: "", instructions: "", facts: "" };

/** Persona: cara AI berbicara di auto follow up dan auto balas, dengan contoh hasil. */
export function PersonasPage() {
  const guard = useGuard();
  const [list, setList] = useState<Persona[] | null>(null);
  const [edit, setEdit] = useState<Persona>(EMPTY);
  const [leads, setLeads] = useState<Lead[]>([]);
  const [leadID, setLeadID] = useState(0);
  const [sample, setSample] = useState<{ text: string; warning: string } | null>(null);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState<"" | "save" | "try">("");
  const [confirmDelete, setConfirmDelete] = useState(false);

  const pick = (p: Persona) => {
    setEdit({ ...p });
    setSaved(false);
    setError("");
    setSample(null);
  };
  const load = useCallback(
    (select?: number) =>
      guard(api.Personas())
        .then((l) => {
          const items = l ?? [];
          setList(items);
          setEdit({ ...(items.find((p) => p.id === select) ?? items[0] ?? EMPTY) });
        })
        .catch((e) => setError(String(e))),
    [guard],
  );
  useEffect(() => {
    load();
    // Untuk mencoba persona pada obrolan sungguhan.
    guard(api.Leads("", "", "", "", "", "", ""))
      .then((l) => setLeads((l ?? []).filter((x) => x.last_outbound_at > 0).slice(0, 100)))
      .catch(() => {});
  }, [load, guard]);

  async function run(kind: "save" | "try", action: () => Promise<void>) {
    setBusy(kind);
    setError("");
    try {
      await action();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy("");
    }
  }
  const save = () =>
    run("save", async () => {
      const p = await guard(api.SavePersona(edit));
      await load(p.id);
      setSaved(true);
    });
  const tryIt = () => run("try", async () => setSample(await guard(api.TryPersona({ ...edit, lead_id: leadID }))));
  const remove = () => {
    setConfirmDelete(false);
    run("save", async () => {
      await guard(api.DeletePersona(edit.id));
      await load();
    });
  };

  const original = list?.find((p) => p.id === edit.id) ?? EMPTY;
  const dirty = original.name !== edit.name || original.instructions !== edit.instructions || original.facts !== edit.facts;

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Persona</h1>
        <span className="text-ink-3">Cara AI berbicara saat follow up dan auto balas</span>
        <Button className="ml-auto" variant="primary" onClick={() => pick(EMPTY)}>
          <Plus />
          Persona baru
        </Button>
      </header>
      <div className="flex min-h-0 flex-1">
        <nav className="w-[200px] shrink-0 overflow-y-auto border-r border-line p-2">
          {list?.length === 0 && <p className="px-2 py-1.5 text-ink-3">Belum ada persona.</p>}
          {list?.map((p) => (
            <button
              key={p.id}
              onClick={() => pick(p)}
              className={cn("block w-full truncate rounded-[5px] px-2 py-1.5 text-left", p.id === edit.id ? "bg-paper font-medium shadow-[0_0_0_1px_var(--color-line)]" : "hover:bg-black/[0.04]")}
            >
              {p.name}
            </button>
          ))}
        </nav>
        <div className="min-w-0 flex-1 overflow-y-auto p-4">
          <div className="flex max-w-[1000px] flex-wrap items-start gap-6">
            <div className="min-w-[320px] flex-[3] space-y-3">
              <div>
                <Label htmlFor="ps-name">Nama persona</Label>
                <Input id="ps-name" maxLength={60} placeholder="Contoh: Konsultan ramah" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
              </div>
              <div>
                <Label htmlFor="ps-ins">Instruksi</Label>
                <Textarea id="ps-ins" rows={8} maxLength={8000} placeholder="Siapa AI ini, gaya bicaranya, dan tujuannya." value={edit.instructions} onChange={(e) => setEdit({ ...edit, instructions: e.target.value })} />
                <p className="mt-1 text-sm text-ink-3">Tempel instruksi dari ChatGPT, atau katakan di ChatGPT: “simpan persona ini ke waha-leads”.</p>
              </div>
              <div>
                <Label htmlFor="ps-facts">Fakta yang boleh disebut</Label>
                <Textarea id="ps-facts" rows={5} maxLength={8000} placeholder={"Program: ...\nBiaya: ...\nJadwal: ..."} value={edit.facts} onChange={(e) => setEdit({ ...edit, facts: e.target.value })} />
                <p className="mt-1 text-sm text-ink-3">AI diminta tidak menyebut harga, jadwal, atau promo di luar daftar ini.</p>
              </div>
              <div className="flex items-center gap-2 pt-1">
                <Button variant="primary" disabled={!!busy || !dirty || !edit.name.trim() || !edit.instructions.trim()} onClick={save}>
                  Simpan persona
                </Button>
                {edit.id > 0 && (
                  <Button variant="danger-outline" disabled={!!busy} onClick={() => setConfirmDelete(true)}>
                    <Trash2 />
                    Hapus
                  </Button>
                )}
                {saved && !dirty && <span className="text-sm text-accent">Tersimpan.</span>}
              </div>
              {error && <div className="rounded-md bg-danger-soft px-3 py-2 text-danger">{error}</div>}
            </div>
            <section className="min-w-[280px] flex-[2] space-y-3 rounded-[7px] border border-line p-4">
              <h2 className="font-semibold">Coba persona</h2>
              <div>
                <Label htmlFor="ps-lead">Obrolan</Label>
                <NativeSelect id="ps-lead" className="w-full" value={leadID} onChange={(e) => (setLeadID(Number(e.target.value)), setSample(null))}>
                  <option value={0}>Obrolan contoh (Ibu Rina)</option>
                  {leads.map((l) => (
                    <option key={l.id} value={l.id}>
                      {l.name || formatPhone(l.phone)}
                    </option>
                  ))}
                </NativeSelect>
              </div>
              {sample && (
                <div>
                  <p className="selectable rounded-md bg-accent-soft px-2.5 py-1.5 whitespace-pre-wrap">{sample.text}</p>
                  {sample.warning && <p className="mt-1 text-sm text-warn">Perlu dicek: {sample.warning}</p>}
                </div>
              )}
              <Button className="w-full" disabled={!!busy || !edit.instructions.trim()} onClick={tryIt}>
                {busy === "try" ? "AI sedang menulis…" : sample ? "Buat contoh lain" : "Buat contoh"}
              </Button>
              <p className="text-sm text-ink-3">Tidak mengirim apa pun ke WhatsApp. Memakai penyedia AI utama.</p>
            </section>
          </div>
        </div>
      </div>
      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent title={`Hapus persona “${edit.name}”?`} description="Draft yang sudah ditulis dengan persona ini tetap ada.">
          <div className="flex justify-end gap-2">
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
