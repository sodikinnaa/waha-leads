import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label } from "@/components/ui/input";
import { api, UNREACHABLE, type AIInput, type AIPreset, type AIProvider } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { cn, relativeTime } from "@/lib/utils";

const plain = (e: unknown) => String(e).replace(UNREACHABLE, "");

/** Penyedia AI: ditambah sekali (key dan model), lalu dipilih. */
export function AIPage() {
  const guard = useGuard();
  const [list, setList] = useState<AIProvider[] | null>(null);
  const [presets, setPresets] = useState<AIPreset[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(0);
  const [editing, setEditing] = useState<AIProvider | "new" | null>(null);
  const [deleting, setDeleting] = useState<AIProvider | null>(null);

  const load = useCallback(
    () =>
      guard(api.AIProviders())
        .then((r) => {
          setList(r.providers ?? []);
          setPresets(r.presets ?? []);
        })
        .catch((e) => setError(plain(e))),
    [guard],
  );
  useEffect(() => {
    load();
  }, [load]);

  async function run(p: AIProvider, action: () => Promise<string>) {
    setBusy(p.id);
    setError("");
    setNotice("");
    try {
      setNotice(await action());
    } catch (e) {
      setError(plain(e));
    } finally {
      setBusy(0);
      load();
    }
  }
  const test = (p: AIProvider) =>
    run(p, async () => {
      const r = await guard(api.TestAI(p.id));
      if (r.status !== "ok") throw `${p.name}: ${r.error}`;
      return `${p.name} tersambung, model ${r.model} menjawab dalam ${(r.latency_ms / 1000).toFixed(1)} detik.`;
    });
  const makeMain = (p: AIProvider) =>
    run(p, async () => {
      await guard(api.SetMainAI(p.id));
      return `AI sekarang memakai ${p.name}.`;
    });

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
        <h1 className="text-xl font-semibold">Penyedia AI</h1>
        <span className="text-ink-3">Dipakai auto follow up, auto balas, dan analisis</span>
        <Button className="ml-auto" variant={list?.length ? "secondary" : "primary"} onClick={() => setEditing("new")}>
          <Plus />
          Tambah penyedia
        </Button>
      </header>
      {notice && <div className="border-b border-line bg-accent-soft px-4 py-2">{notice}</div>}
      {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}
      <div className="min-h-0 flex-1 overflow-y-auto">
        {!list ? (
          <p className="p-4 text-ink-3">Memuat…</p>
        ) : list.length === 0 ? (
          <div className="mx-auto max-w-md px-4 py-16 text-center">
            <p className="text-lg font-medium">Belum ada penyedia AI</p>
            <p className="mt-1 text-ink-2">Tambahkan sekali dengan API key dan modelnya. Setelah itu tinggal dipilih.</p>
          </div>
        ) : (
          <table className="w-full border-collapse text-left">
            <thead className="sticky top-0 bg-paper text-sm text-ink-3">
              <tr className="border-b border-line">
                <th className="px-4 py-1.5 font-medium">Nama</th>
                <th className="px-2 py-1.5 font-medium">Penyedia</th>
                <th className="px-2 py-1.5 font-medium">Model</th>
                <th className="w-24 px-2 py-1.5 font-medium">API key</th>
                <th className="px-2 py-1.5 font-medium">Status</th>
                <th className="w-[300px] px-4 py-1.5" />
              </tr>
            </thead>
            <tbody>
              {list.map((p) => (
                <tr key={p.id} className="border-b border-line/70">
                  <td className="px-4 py-2 font-medium">
                    {p.name}
                    {p.main && <span className="ml-2 rounded-[4px] bg-accent-soft px-1.5 py-0.5 text-sm text-accent">Utama</span>}
                  </td>
                  <td className="px-2 py-2">
                    {p.kind_label}
                    {p.kind === "custom" && <div className="font-mono text-sm break-all text-ink-3">{p.base_url}</div>}
                  </td>
                  <td className="selectable px-2 py-2 font-mono text-sm break-all">{p.model}</td>
                  <td className="px-2 py-2 font-mono text-sm text-ink-2">{p.api_key_hint || "-"}</td>
                  <td className="px-2 py-2">
                    <span className={cn("font-medium", p.status === "ok" ? "text-accent" : p.status === "error" ? "text-danger" : "text-ink-3")}>
                      {p.status === "ok" ? "Tersambung" : p.status === "error" ? "Bermasalah" : "Belum dites"}
                    </span>
                    {p.checked_at > 0 && <span className="text-sm text-ink-3"> · {relativeTime(p.checked_at)}</span>}
                    {p.error && <div className="text-sm text-ink-2">{p.error}</div>}
                  </td>
                  <td className="px-4 py-1.5">
                    <div className="flex justify-end gap-1">
                      {!p.main && (
                        <Button size="sm" disabled={busy > 0} onClick={() => makeMain(p)}>
                          Jadikan utama
                        </Button>
                      )}
                      <Button size="sm" disabled={busy > 0} onClick={() => test(p)}>
                        {busy === p.id ? "Mengetes…" : "Tes"}
                      </Button>
                      <Button size="sm" disabled={busy > 0} onClick={() => setEditing(p)}>
                        Ubah
                      </Button>
                      <Button size="sm" variant="ghost" className="text-danger hover:text-danger" disabled={busy > 0} onClick={() => setDeleting(p)}>
                        Hapus
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <p className="max-w-[720px] px-4 py-3 text-sm text-ink-3">
          Yang dikirim ke penyedia utama: persona, nama dan label leads, serta pesan terakhir di chat. Nomor telepon tidak dikirim, kecuali
          tertulis di dalam chat. Penyedia juga bisa dicek dan dipilih lewat ChatGPT.
        </p>
      </div>
      <Dialog open={!!editing} onOpenChange={(o) => !o && setEditing(null)}>
        {editing && (
          <ProviderForm
            key={editing === "new" ? "new" : editing.id}
            target={editing}
            presets={presets}
            onSaved={(p) => {
              setEditing(null);
              setError("");
              setNotice(`${p.name} tersimpan dengan model ${p.model}.${p.status === "error" ? " Tesnya belum berhasil." : ""}`);
              load();
            }}
          />
        )}
      </Dialog>
      <Dialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)}>
        {deleting && (
          <DialogContent title={`Hapus ${deleting.name}?`} description="API key-nya ikut terhapus dari sistem ini. Draft yang sudah ditulis tetap ada.">
            <div className="flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button
                variant="danger"
                onClick={() => {
                  const p = deleting;
                  setDeleting(null);
                  run(p, async () => {
                    await guard(api.DeleteAI(p.id));
                    return `${p.name} dihapus.`;
                  });
                }}
              >
                Hapus
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}

const STEPS = ["Pilih penyedia", "Masukkan API key", "Pilih model"];

/** Tiga langkah: penyedia, API key (diperiksa), model. Mengubah mulai dari langkah 2. */
function ProviderForm({ target, presets, onSaved }: { target: AIProvider | "new"; presets: AIPreset[]; onSaved: (p: AIProvider) => void }) {
  const guard = useGuard();
  const old = target === "new" ? null : target;
  const [step, setStep] = useState(old ? 1 : 0);
  const [kind, setKind] = useState(old?.kind ?? presets[0]?.kind ?? "custom");
  const [name, setName] = useState(old?.name ?? "");
  const [url, setUrl] = useState(old?.kind === "custom" ? old.base_url : "");
  const [key, setKey] = useState("");
  const [models, setModels] = useState<string[]>([]);
  const [model, setModel] = useState(old?.model ?? "");
  const [q, setQ] = useState("");
  const [priceIn, setPriceIn] = useState(old?.price_in?.toString() ?? "");
  const [priceOut, setPriceOut] = useState(old?.price_out?.toString() ?? "");
  const price = (s: string) => (s.trim() === "" ? null : Number(s));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [canForce, setCanForce] = useState(false);
  const label = presets.find((p) => p.kind === kind)?.label ?? kind;
  const input = (): AIInput => ({
    id: old?.id,
    name: name.trim() || label,
    kind,
    base_url: url.trim(),
    api_key: old && !key.trim() ? null : key.trim(),
    model: model.trim(),
    price_in: price(priceIn),
    price_out: price(priceOut),
  });

  async function fetchModels() {
    setBusy(true);
    setError("");
    try {
      const r = await guard(api.AIModels(input()));
      setModels(r.models ?? []);
      setStep(2);
    } catch (e) {
      setError(plain(e));
    } finally {
      setBusy(false);
    }
  }
  async function save(force: boolean) {
    setBusy(true);
    setError("");
    try {
      onSaved(await guard(api.SaveAI({ ...input(), force })));
    } catch (e) {
      setCanForce(String(e).startsWith(UNREACHABLE));
      setError(plain(e));
      setBusy(false);
    }
  }
  const shown = models.filter((m) => m.toLowerCase().includes(q.trim().toLowerCase())).slice(0, 100);

  return (
    <DialogContent className="w-[500px]" title={old ? `Ubah ${old.name}` : STEPS[step]} description={`Langkah ${step + 1} dari 3${step > 0 ? ` · ${label}` : ""}`}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (step === 0) setStep(1);
          else if (step === 1) fetchModels();
          else save(false);
        }}
      >
        {step === 0 && (
          <div className="grid grid-cols-2 gap-2">
            {presets.map((p) => (
              <label key={p.kind} className={cn("flex cursor-pointer items-center gap-2.5 rounded-md border px-3 py-2.5", kind === p.kind ? "border-accent bg-accent-soft" : "border-line-strong hover:bg-paper")}>
                <input type="radio" name="ai-kind" className="accent-accent" checked={kind === p.kind} onChange={() => setKind(p.kind)} />
                <span>
                  <span className="block font-medium">{p.label}</span>
                  <span className="text-sm text-ink-3">{p.kind === "custom" ? "Isi alamat API sendiri" : p.kind === "openrouter" ? "Banyak model, satu key" : "Alamat terisi otomatis"}</span>
                </span>
              </label>
            ))}
          </div>
        )}
        {step === 1 && (
          <>
            <div>
              <Label htmlFor="ai-name">Nama di dashboard</Label>
              <Input id="ai-name" autoFocus maxLength={60} placeholder={label} value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            {kind === "custom" && (
              <div>
                <Label htmlFor="ai-url">Base URL</Label>
                <Input id="ai-url" className="font-mono text-sm" placeholder="https://api.contoh.com/v1" value={url} onChange={(e) => setUrl(e.target.value)} />
                <p className="mt-1 text-sm text-ink-3">Harus https dan mendukung format OpenAI (/chat/completions).</p>
              </div>
            )}
            <div>
              <Label htmlFor="ai-key">API key</Label>
              <Input
                id="ai-key"
                type="password"
                autoComplete="off"
                placeholder={old ? `Kosongkan untuk tetap memakai ${old.api_key_hint || "key lama"}` : ""}
                value={key}
                onChange={(e) => setKey(e.target.value)}
              />
              <p className="mt-1 text-sm text-ink-3">Disimpan terenkripsi dan tidak ditampilkan lagi. Pemakaiannya ditagih oleh penyedia, terpisah dari langganan ChatGPT.</p>
            </div>
          </>
        )}
        {step === 2 && (
          <>
            {models.length > 0 && (
              <div>
                <Label htmlFor="ai-q">Cari model ({models.length} tersedia)</Label>
                <Input id="ai-q" autoFocus value={q} onChange={(e) => setQ(e.target.value)} />
                <div className="mt-1.5 max-h-[220px] overflow-y-auto rounded-md border border-line">
                  {shown.map((m) => (
                    <label key={m} className={cn("flex cursor-pointer items-center gap-2.5 border-b border-line/70 px-3 py-1.5 font-mono text-sm last:border-0", model === m ? "bg-accent-soft" : "hover:bg-paper")}>
                      <input type="radio" name="ai-model" className="accent-accent" checked={model === m} onChange={() => setModel(m)} />
                      <span className="break-all">{m}</span>
                    </label>
                  ))}
                  {shown.length === 0 && <p className="px-3 py-2 text-ink-3">Tidak ada yang cocok.</p>}
                </div>
              </div>
            )}
            <div>
              <Label htmlFor="ai-model">Model terpilih</Label>
              <Input id="ai-model" className="font-mono text-sm" placeholder="Pilih di atas, atau ketik namanya" value={model} onChange={(e) => setModel(e.target.value)} />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <Label htmlFor="ai-pin">Harga token masuk</Label>
                <Input id="ai-pin" type="number" min={0} step="any" placeholder="Opsional" value={priceIn} onChange={(e) => setPriceIn(e.target.value)} />
              </div>
              <div>
                <Label htmlFor="ai-pout">Harga token keluar</Label>
                <Input id="ai-pout" type="number" min={0} step="any" placeholder="Opsional" value={priceOut} onChange={(e) => setPriceOut(e.target.value)} />
              </div>
              <p className="col-span-2 text-sm text-ink-3">USD per 1 juta token, dari halaman harga penyedianya. Dipakai menghitung biaya.</p>
            </div>
          </>
        )}
        {error && <div className="rounded-md bg-danger-soft px-3 py-2 text-danger">{error}</div>}
        <div className="flex justify-end gap-2 pt-1">
          {step === (old ? 1 : 0) ? (
            <DialogClose asChild>
              <Button type="button">Batal</Button>
            </DialogClose>
          ) : (
            <Button
              type="button"
              disabled={busy}
              onClick={() => {
                setError("");
                setCanForce(false);
                setStep(step - 1);
              }}
            >
              Kembali
            </Button>
          )}
          {step === 1 && error && (
            <Button type="button" disabled={busy} onClick={() => (setError(""), setModels([]), setStep(2))}>
              Ketik model sendiri
            </Button>
          )}
          {step === 2 && canForce && (
            <Button type="button" variant="danger-outline" disabled={busy} onClick={() => save(true)}>
              Simpan tanpa tes
            </Button>
          )}
          <Button
            variant="primary"
            type="submit"
            disabled={busy || (step === 1 && ((!old && kind !== "custom" && !key.trim()) || (kind === "custom" && !url.trim()))) || (step === 2 && !model.trim())}
          >
            {step === 0 ? "Lanjut" : step === 1 ? (busy ? "Mengecek…" : "Cek key dan ambil model") : busy ? "Mengetes…" : "Tes dan simpan"}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
