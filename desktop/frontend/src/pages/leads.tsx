import { Bot, Headset, Search, Trash2, Upload, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { DELETE_LEADS_INFO, DeleteDialog } from "@/components/delete-dialog";
import { useAssign, useHandlers } from "@/components/handler";
import { DeleteByFilter } from "@/components/delete-filter";
import { LeadPanel } from "@/components/lead-panel";
import { LeadsTable } from "@/components/leads-table";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent } from "@/components/ui/dialog";
import { Input, Label as FieldLabel, NativeSelect } from "@/components/ui/input";
import { api, DRAFT_FILTERS, STATUSES, WA_CHECKS, queueable, renderTemplate, type Account, type HandlerRef, type ImportResult, type Lead, type Template } from "@/lib/api";
import { LabelFilterSelect, useLabels } from "@/lib/labels";
import { ALL, AccountFilterSelect, accountLabel, useAccounts } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { cn } from "@/lib/utils";

const handlerRef = (l: Lead): HandlerRef => ({ server: l.wa_server, session: l.wa_session, lead_id: l.id });

export function LeadsPage() {
  const guard = useGuard();
  const [status, setStatus] = useState("");
  const [waCheck, setWaCheck] = useState("");
  const [hasDraft, setHasDraft] = useState("");
  const [label, setLabel] = useState("");
  const { labels, reload: reloadLabels } = useLabels();
  const [q, setQ] = useState("");
  const [acc, setAcc] = useState(ALL);
  const accounts = useAccounts();
  const [leads, setLeads] = useState<Lead[]>([]);
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [selected, setSelected] = useState<number>();
  const [error, setError] = useState("");
  const [imported, setImported] = useState<ImportResult | null>(null);
  const [importing, setImporting] = useState(false);
  // Pilihan massal untuk isi pesan dari template.
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [notice, setNotice] = useState("");
  const [deleting, setDeleting] = useState(false);

  const load = useCallback(async () => {
    try {
      const [l, c] = await Promise.all([
        guard(api.Leads(status, q.trim(), acc.server, acc.session, waCheck, label, hasDraft)),
        guard(api.Counts()),
      ]);
      setLeads(l ?? []);
      setCounts(c ?? {});
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard, status, q, acc, waCheck, label, hasDraft]);

  useEffect(() => {
    const t = setTimeout(load, q ? 250 : 0);
    return () => clearTimeout(t);
  }, [load, q]);

  // Filter berubah: pilihan lama tidak lagi terlihat, jadi dibuang supaya
  // tidak ada leads yang terisi pesan tanpa sengaja.
  useEffect(() => {
    setPicked(new Set());
  }, [status, q, acc, waCheck, label, hasDraft]);

  const pickedLeads = useMemo(() => leads.filter((l) => picked.has(l.id)), [leads, picked]);

  const done = useCallback(
    (n: string) => {
      setPicked(new Set());
      setNotice(n);
      load();
    },
    [load],
  );

  // Yang belum dipegang nomor belum punya percakapan.
  const handled = useMemo(() => leads.filter((l) => l.wa_session).map(handlerRef), [leads]);
  const handlerOf = useHandlers(handled);
  const assign = useAssign();
  const [assigning, setAssigning] = useState(false);

  async function assignPicked(to: "ai" | "cs") {
    setAssigning(true);
    try {
      const r = await assign(pickedLeads.map(handlerRef), to);
      setPicked(new Set());
      setNotice(
        `${r.updated} percakapan dipegang ${to === "ai" ? "AI, mulai pesan pelanggan berikutnya" : "CS sampai diserahkan lagi ke AI"}.` +
          (r.skipped > 0 ? ` ${r.skipped} dilewati karena auto balas tidak berlaku untuk kontaknya.` : ""),
      );
      setError("");
    } catch (e) {
      setError(String(e));
    } finally {
      setAssigning(false);
    }
  }

  const filterSummary = [
    STATUSES.find((s) => s.value === status)?.label,
    waCheck && WA_CHECKS.find((c) => c.value === waCheck)?.label,
    label && (label === "-" ? "belum berlabel" : `label ${label}`),
    hasDraft && DRAFT_FILTERS.find((d) => d.value === hasDraft)?.label,
    acc.session && (acc.session === "-" ? "belum dipegang nomor" : accountLabel(accounts, acc.server, acc.session)),
    q.trim() && `"${q.trim()}"`,
  ]
    .filter(Boolean)
    .join(", ");
  const total = Object.values(counts).reduce((a, b) => a + b, 0);

  async function importCSV() {
    setImporting(true);
    try {
      const r = await guard(api.ImportCSVFile("google_maps"));
      if (r) {
        setImported(r);
        load();
        reloadLabels();
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setImporting(false);
    }
  }

  return (
    <div className="flex h-full min-w-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center gap-3 border-b border-line px-4 pt-4 pb-3">
          <h1 className="text-xl font-semibold">Leads</h1>
          <span className="tabular whitespace-nowrap text-ink-3">{total} total</span>
          <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
            <LabelFilterSelect className="w-40" labels={labels} value={label} onChange={setLabel} />
            <NativeSelect aria-label="Filter status nomor WA" className="w-40" value={waCheck} onChange={(e) => setWaCheck(e.target.value)}>
              {WA_CHECKS.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </NativeSelect>
            <NativeSelect aria-label="Filter pesan auto kirim" className="w-44" value={hasDraft} onChange={(e) => setHasDraft(e.target.value)}>
              {DRAFT_FILTERS.map((d) => (
                <option key={d.value} value={d.value}>
                  {d.label}
                </option>
              ))}
            </NativeSelect>
            <AccountFilterSelect className="w-52" accounts={accounts} value={acc} onChange={setAcc} />
            <div className="relative w-56">
              <Search className="pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-ink-3" />
              <Input className="pl-7" placeholder="Cari nama atau nomor" value={q} onChange={(e) => setQ(e.target.value)} />
            </div>
            <Button
              onClick={importCSV}
              disabled={importing}
              title="Kolom CSV: nama, nomor (wajib), label, alamat, sumber, pesan (boleh {nama}, {kategori}), template (nama template tersimpan)"
            >
              <Upload />
              {importing ? "Mengimpor…" : "Impor CSV"}
            </Button>
          </div>
        </header>

        <nav className="flex gap-0.5 border-b border-line px-3">
          {[{ value: "", label: "Semua" }, ...STATUSES].map((s) => {
            const n = s.value ? counts[s.value] ?? 0 : total;
            return (
              <button
                key={s.value}
                onClick={() => setStatus(s.value)}
                className={cn(
                  "-mb-px border-b-2 px-2.5 py-2 text-base",
                  status === s.value ? "border-accent font-medium text-ink" : "border-transparent text-ink-2 hover:text-ink",
                )}
              >
                {s.label}
                <span className="tabular ml-1.5 text-sm text-ink-3">{n}</span>
              </button>
            );
          })}
          <div className="my-auto ml-auto">
            <DeleteByFilter
              filter={{ status, wa_check: waCheck, label, q: q.trim(), server: acc.server, session: acc.session, has_draft: hasDraft ? hasDraft === "true" : undefined }}
              summary={filterSummary}
              disabled={!filterSummary}
              onDone={(r) => {
                if (selected && r.lead_ids.includes(selected)) setSelected(undefined);
                done(`${r.jumlah} leads dihapus.` + (r.dilewati?.length ? ` ${r.dilewati.length} dilewati karena berubah sejak ditampilkan.` : ""));
                reloadLabels();
              }}
            />
          </div>
        </nav>

        {imported && (
          <div className="flex items-start gap-3 border-b border-line bg-accent-soft px-4 py-2">
            <div className="flex-1">
              <span className="font-medium">{imported.fileName}:</span> {imported.inserted} leads baru masuk,{" "}
              {imported.duplicates} nomor sudah ada{imported.updated ? ` (${imported.updated} di antaranya diisi label/pesan yang kosong)` : ""}.
              {imported.invalid?.length > 0 && (
                <span className="text-warn">
                  {" "}
                  {imported.invalid.length} baris dilewati ({imported.invalid.slice(0, 3).join("; ")}
                  {imported.invalid.length > 3 ? "; …" : ""}).
                </span>
              )}
            </div>
            <Button size="sm" variant="ghost" onClick={() => setImported(null)}>
              Tutup
            </Button>
          </div>
        )}
        {error && <div className="border-b border-line bg-danger-soft px-4 py-2 text-danger">{error}</div>}

        {picked.size > 0 && (
          <div className="flex items-center gap-3 border-b border-line bg-accent-soft px-4 py-2">
            <span>
              <span className="tabular font-medium">{picked.size}</span> leads dipilih
            </span>
            <DraftsDialog leads={pickedLeads} onDone={done} />
            <AssignDialog leads={pickedLeads} accounts={accounts} onDone={done} />
            <Button size="sm" disabled={assigning} onClick={() => void assignPicked("ai")}>
              <Bot />
              Serahkan ke AI
            </Button>
            <Button size="sm" disabled={assigning} onClick={() => void assignPicked("cs")}>
              <Headset />
              Pegang CS
            </Button>
            <Button size="sm" variant="danger-outline" onClick={() => setDeleting(true)}>
              <Trash2 />
              Hapus
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setPicked(new Set())}>
              <X />
              Batalkan pilihan
            </Button>
            {leads.length >= 500 && <span className="text-sm text-ink-3">Tabel menampilkan maksimal 500 leads; persempit filter untuk sisanya.</span>}
          </div>
        )}
        {notice && (
          <div className="flex items-start gap-3 border-b border-line bg-accent-soft px-4 py-2">
            <div className="flex-1">{notice}</div>
            <Button size="sm" variant="ghost" onClick={() => setNotice("")}>
              Tutup
            </Button>
          </div>
        )}

        <div className="min-h-0 flex-1 overflow-auto">
          <LeadsTable
            leads={leads}
            selectedId={selected}
            onSelect={setSelected}
            handlerOf={(l) => handlerOf(handlerRef(l))}
            numberLabel={(l) => accountLabel(accounts, l.wa_server, l.wa_session)}
            empty={q ? `Tidak ada leads yang cocok dengan "${q}".` : "Belum ada leads di sini."}
            picked={picked}
            onPick={(id) =>
              setPicked((p) => {
                const next = new Set(p);
                if (!next.delete(id)) next.add(id);
                return next;
              })
            }
            onPickAll={() => setPicked((p) => (leads.every((l) => p.has(l.id)) ? new Set() : new Set(leads.map((l) => l.id))))}
          />
        </div>
      </div>

      {selected && (
        <LeadPanel
          id={selected}
          accounts={accounts}
          onClose={() => setSelected(undefined)}
          onDeleted={(id) => {
            setSelected(undefined);
            setPicked((p) => new Set([...p].filter((x) => x !== id)));
            setNotice("Leads dihapus.");
            void load();
            reloadLabels();
          }}
          onChanged={(l) => {
            setLeads((ls) => ls.map((x) => (x.id === l.id ? l : x)));
            reloadLabels();
            guard(api.Counts()).then(setCounts).catch(() => {});
          }}
        />
      )}

      <DeleteDialog
        open={deleting}
        title={`Hapus ${pickedLeads.length} leads?`}
        description={DELETE_LEADS_INFO}
        confirmLabel={`Hapus ${pickedLeads.length} leads`}
        onClose={() => setDeleting(false)}
        onConfirm={async () => {
          const ids = pickedLeads.map((l) => l.id);
          const r = await guard(api.DeleteLeads(ids));
          if (selected && ids.includes(selected)) setSelected(undefined);
          done(`${r.deleted} leads dihapus.`);
          reloadLabels();
        }}
      />
    </div>
  );
}

/** Isi pesan auto kirim dari template ke leads yang dicentang di tabel. */
function DraftsDialog({ leads, onDone }: { leads: Lead[]; onDone: (notice: string) => void }) {
  const guard = useGuard();
  const [open, setOpen] = useState(false);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [tid, setTid] = useState(0);
  const [onlyEmpty, setOnlyEmpty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    guard(api.Templates())
      .then((l) => {
        setTemplates(l ?? []);
        if (l?.length) setTid((t) => t || l[0].id);
      })
      .catch((e) => setError(String(e)));
  }, [guard, open]);

  // Pesan hanya bisa diisi ke calon leads; sisanya dilewati server.
  const calon = leads.filter(queueable);
  const dilewati = leads.length - calon.length;
  const sudahPunya = calon.filter((l) => l.draft).length;
  const body = templates.find((t) => t.id === tid)?.body ?? "";
  const sasaran = onlyEmpty ? calon.length - sudahPunya : calon.length;

  async function apply() {
    setBusy(true);
    setError("");
    try {
      const r = await guard(api.ApplyDrafts({ template_id: tid, lead_ids: calon.map((l) => l.id), only_empty: onlyEmpty }));
      setOpen(false);
      onDone(
        `Pesan diisi ke ${r.updated} leads.` +
          (dilewati > 0 ? ` ${dilewati} dilewati karena bukan calon leads (sudah dichat atau sudah ada percakapan).` : ""),
      );
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Button size="sm" variant="primary" disabled={calon.length === 0} onClick={() => setOpen(true)}>
        Isi pesan dari template
      </Button>
      <DialogContent title="Isi pesan auto kirim" description={`${calon.length} dari ${leads.length} leads terpilih adalah calon leads yang bisa diisi pesan.`}>
        {templates.length === 0 ? (
          <p className="mt-3 text-ink-3">Buat template dulu di menu Template pesan.</p>
        ) : (
          <>
            <div className="mt-3">
              <FieldLabel htmlFor="ld-tpl">Template</FieldLabel>
              <NativeSelect id="ld-tpl" value={tid} onChange={(e) => setTid(Number(e.target.value))}>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </NativeSelect>
            </div>
            {calon[0] && body && (
              <div className="mt-3">
                <FieldLabel>Contoh hasil untuk {calon[0].name || calon[0].phone}</FieldLabel>
                <p className="mt-1 rounded-[5px] border border-line bg-paper px-2.5 py-2 whitespace-pre-wrap text-ink-2">{renderTemplate(body, calon[0])}</p>
              </div>
            )}
            <label className="mt-3 flex items-center gap-2">
              <input type="checkbox" checked={onlyEmpty} onChange={(e) => setOnlyEmpty(e.target.checked)} />
              Jangan timpa leads yang sudah punya pesan
              {sudahPunya > 0 && <span className="text-ink-3">({sudahPunya} sudah punya)</span>}
            </label>
            {dilewati > 0 && (
              <p className="mt-2 text-ink-3">
                {dilewati} leads terpilih dilewati karena sudah dichat atau sudah ada percakapan.
              </p>
            )}
            {error && <p className="mt-2 text-danger">{error}</p>}
            <div className="mt-4 flex justify-end gap-2">
              <DialogClose asChild>
                <Button>Batal</Button>
              </DialogClose>
              <Button variant="primary" disabled={busy || !tid || sasaran === 0} onClick={apply}>
                {busy ? "Mengisi…" : `Isi pesan ke ${sasaran} leads`}
              </Button>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/** Pindahkan leads yang dicentang ke satu nomor WA sekaligus. */
function AssignDialog({ leads, accounts, onDone }: { leads: Lead[]; accounts: Account[]; onDone: (notice: string) => void }) {
  const guard = useGuard();
  const [open, setOpen] = useState(false);
  const [target, setTarget] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Leads yang sudah ada percakapannya tidak bisa dipindah: nomor pemegangnya
  // adalah catatan siapa yang benar-benar mengirim, bukan pilihan.
  const bisa = leads.filter((l) => !l.last_inbound_at && !l.last_outbound_at);
  const terkunci = leads.length - bisa.length;
  const i = target.indexOf("/");
  const server = i > 0 ? target.slice(0, i) : "";
  const session = i > 0 ? target.slice(i + 1) : "";

  async function apply() {
    setBusy(true);
    setError("");
    try {
      const r = await guard(api.AssignLeads({ lead_ids: bisa.map((l) => l.id), server, session }));
      setOpen(false);
      onDone(
        (session ? `${r.updated} leads dipindah ke ${accountLabel(accounts, server, session)}.` : `${r.updated} leads dilepas dari nomornya.`) +
          (terkunci > 0 ? ` ${terkunci} dilewati karena sudah ada percakapan.` : ""),
      );
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Button size="sm" disabled={bisa.length === 0} onClick={() => setOpen(true)}>
        Pindahkan ke nomor
      </Button>
      <DialogContent title="Pindahkan ke nomor WA" description={`${bisa.length} dari ${leads.length} leads terpilih bisa dipindah.`}>
        <div className="mt-3">
          <FieldLabel htmlFor="ld-acc">Nomor pemegang</FieldLabel>
          <NativeSelect id="ld-acc" value={target} onChange={(e) => setTarget(e.target.value)}>
            <option value="">Lepaskan dari nomor (rotator bebas memilih)</option>
            {accounts.map((a) => (
              <option key={a.server + "/" + a.session} value={`${a.server}/${a.session}`}>
                {accountLabel(accounts, a.server, a.session)}
              </option>
            ))}
          </NativeSelect>
        </div>
        {terkunci > 0 && (
          <p className="mt-2 text-ink-3">{terkunci} leads terpilih dilewati karena sudah ada percakapan; nomornya mengikuti siapa yang benar-benar mengirim.</p>
        )}
        {error && <p className="mt-2 text-danger">{error}</p>}
        <div className="mt-4 flex justify-end gap-2">
          <DialogClose asChild>
            <Button>Batal</Button>
          </DialogClose>
          <Button variant="primary" disabled={busy} onClick={apply}>
            {busy ? "Memindahkan…" : session ? `Pindahkan ${bisa.length} leads` : `Lepaskan ${bisa.length} leads`}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
