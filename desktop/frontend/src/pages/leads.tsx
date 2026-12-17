import { Search, Upload } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { LeadPanel } from "@/components/lead-panel";
import { LeadsTable } from "@/components/leads-table";
import { Button } from "@/components/ui/button";
import { Input, NativeSelect } from "@/components/ui/input";
import { api, STATUSES, WA_CHECKS, type ImportResult, type Lead } from "@/lib/api";
import { LabelFilterSelect, useLabels } from "@/lib/labels";
import { ALL, AccountFilterSelect, accountLabel, useAccounts } from "@/lib/accounts";
import { useGuard } from "@/lib/session";
import { cn } from "@/lib/utils";

export function LeadsPage() {
  const guard = useGuard();
  const [status, setStatus] = useState("");
  const [waCheck, setWaCheck] = useState("");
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

  const load = useCallback(async () => {
    try {
      const [l, c] = await Promise.all([guard(api.Leads(status, q.trim(), acc.server, acc.session, waCheck, label)), guard(api.Counts())]);
      setLeads(l ?? []);
      setCounts(c ?? {});
      setError("");
    } catch (e) {
      setError(String(e));
    }
  }, [guard, status, q, acc, waCheck, label]);

  useEffect(() => {
    const t = setTimeout(load, q ? 250 : 0);
    return () => clearTimeout(t);
  }, [load, q]);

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
          <span className="tabular text-ink-3">{total} total</span>
          <div className="ml-auto flex items-center gap-2">
            <LabelFilterSelect className="w-40" labels={labels} value={label} onChange={setLabel} />
            <NativeSelect aria-label="Filter status nomor WA" className="w-40" value={waCheck} onChange={(e) => setWaCheck(e.target.value)}>
              {WA_CHECKS.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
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

        <div className="min-h-0 flex-1 overflow-auto">
          <LeadsTable
            leads={leads}
            selectedId={selected}
            onSelect={setSelected}
            numberLabel={(l) => accountLabel(accounts, l.wa_server, l.wa_session)}
            empty={q ? `Tidak ada leads yang cocok dengan "${q}".` : "Belum ada leads di sini."}
          />
        </div>
      </div>

      {selected && (
        <LeadPanel
          id={selected}
          accounts={accounts}
          onClose={() => setSelected(undefined)}
          onChanged={(l) => {
            setLeads((ls) => ls.map((x) => (x.id === l.id ? l : x)));
            reloadLabels();
            guard(api.Counts()).then(setCounts).catch(() => {});
          }}
        />
      )}
    </div>
  );
}
